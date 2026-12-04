// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Nodi SSH con file: {in}, {in2}…, {out} e {tmp} puntano a una cartella
// temporanea sull'host remoto. Input e script partono in un archivio tar sullo
// stdin di ssh; stdout, {out} e il codice d'uscita tornano in un tar sullo
// stdout. Basta una connessione e sull'host servono solo sh e tar.
package engine

import (
	"github.com/guidocauli/datapipe/i18n"

	"archive/tar"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// sshNeedsFiles dice se un nodo remoto usa file invece di soli stdin/stdout.
func sshNeedsFiles(n *Node) bool {
	if n.Input == "file" || n.Output == "file" {
		return true
	}
	for _, a := range n.Args {
		for _, ph := range filePlaceholder {
			if strings.Contains(a, ph) {
				return true
			}
		}
	}
	for _, v := range n.Env {
		for _, ph := range filePlaceholder {
			if strings.Contains(v, ph) {
				return true
			}
		}
	}
	return false
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// remoteEnv restituisce le parole "env K=V …" per il lato remoto.
func (r *Runner) remoteEnv(n *Node, extra map[string]string) (string, error) {
	words := []string{"DATAPIPE_CPUS=" + strconv.Itoa(maxInt(n.CPUs, 1))}
	keys := make([]string, 0, len(n.Env))
	for k := range n.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !envName.MatchString(k) {
			return "", fmt.Errorf(i18n.T("eng.err.bad_env"), k)
		}
		words = append(words, shq(k+"="+r.subst(n.Env[k], extra)))
	}
	return "env " + strings.Join(words, " ") + " ", nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// sshFilesScript è lo script remoto: crea la cartella, estrae, esegue, rimanda.
func sshFilesScript(dir, cmd string, useStdin bool) string {
	in := "/dev/null"
	if useStdin {
		in = `"$d/stdin"`
	}
	return strings.Join([]string{
		"d=" + shq(dir),
		`umask 077`,
		`mkdir "$d" || exit 255`,
		`trap 'rm -rf "$d"' EXIT`,
		i18n.T("eng.ssh.untar"),
		cmd + " <" + in + ` >"$d/stdout"`,
		`echo $? >"$d/rc"`,
		`set -- rc; [ -f "$d/out" ] && set -- "$@" out`,
		`tar -cf - -C "$d" "$@" stdout`,
	}, "\n")
}

// runSSHFiles esegue un nodo remoto con file e restituisce lo stdout come un
// processo locale; il file {out} remoto viene scritto in outFile.
func (r *Runner) runSSHFiles(ctx context.Context, n *Node, ins []inPkt, primary *Packet, useStdin bool, tmp, outFile string) procResult {
	bad := func(err error) procResult { return procResult{err: err, code: -1, out: &Packet{}} }
	ssh := SSHArgs(n)
	if _, err := exec.LookPath(ssh[0]); err != nil {
		return bad(fmt.Errorf(i18n.T("eng.err.no_ssh_client"), ssh[0]))
	}
	dir := "/tmp/datapipe-" + randomHex(8)
	rextra := map[string]string{"tmp": dir, "out": dir + "/out", "cpus": strconv.Itoa(maxInt(n.CPUs, 1))}

	// Archivio da spedire.
	tarPath := filepath.Join(tmp, "invio.tar")
	f, err := os.Create(tarPath)
	if err != nil {
		return bad(err)
	}
	tw := tar.NewWriter(f)
	add := func(name string, mode int64, p *Packet) error {
		if p == nil {
			p = &Packet{}
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: p.Len(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		rc, err := p.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		_, err = io.Copy(tw, rc)
		return err
	}
	if useStdin {
		err = add("stdin", 0o600, primary)
	}
	for _, ip := range ins {
		rextra[ip.port] = dir + "/" + ip.port
		if err == nil && (r.usesPlaceholder(n, ip.port) || (ip.port == "in" && n.Input == "file")) {
			err = add(ip.port, 0o600, ip.pkt)
		}
	}
	var cmd string
	if err == nil {
		env, e := r.remoteEnv(n, rextra)
		err = e
		if n.Type == TypeScript {
			interp, e := remoteInterp(n)
			if err == nil {
				err = e
			}
			name := "script" + scriptExt[n.Lang]
			if err == nil {
				err = add(name, 0o700, &Packet{Data: []byte(n.Code)})
			}
			cmd = env + shq(interp) + " " + shq(dir+"/"+name)
		} else {
			prog := strings.TrimSpace(r.subst(n.Program, rextra))
			if prog == "" && err == nil {
				err = errors.New(i18n.T("eng.err.no_program"))
			}
			cmd = env + shq(prog)
		}
		for _, a := range n.Args {
			cmd += " " + shq(r.subst(a, rextra))
		}
	}
	if e := tw.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return bad(err)
	}
	st, err := os.Stat(tarPath)
	if err != nil {
		return bad(err)
	}

	script := sshFilesScript(dir, cmd, useStdin)
	argv := append(append(ssh, r.subst(n.Host, nil), "--"), "sh -c "+shq(script))
	pr := r.runProcMax(ctx, n, argv, &Packet{File: tarPath, Size: st.Size()}, true, 0)
	os.Remove(tarPath)
	back := pr.out
	defer func() {
		if back.File != "" {
			os.Remove(back.File)
		}
	}()
	pr.out, pr.stdout = &Packet{}, nil
	if pr.err != nil || pr.timedOut {
		return pr
	}

	// Archivio di ritorno.
	so := &spoolWriter{max: r.outLimit()}
	gotRC := false
	rc, err := back.Open()
	if err != nil {
		return bad(err)
	}
	defer rc.Close()
	tr := tar.NewReader(rc)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if !gotRC {
				break // risposta non valida: la si segnala sotto con lo stderr di ssh
			}
			return bad(fmt.Errorf(i18n.T("eng.ssh.bad_reply"), err))
		}
		switch h.Name {
		case "rc", "./rc":
			b, _ := io.ReadAll(io.LimitReader(tr, 64))
			c, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				return bad(fmt.Errorf(i18n.T("eng.ssh.bad_rc"), b))
			}
			pr.code, gotRC = c, true
		case "out", "./out":
			of, err := os.Create(outFile)
			if err != nil {
				return bad(err)
			}
			_, err = io.Copy(of, tr)
			if e := of.Close(); err == nil {
				err = e
			}
			if err != nil {
				return bad(err)
			}
		case "stdout", "./stdout":
			io.Copy(so, tr)
		}
	}
	if !gotRC {
		msg := fmt.Sprintf(i18n.T("eng.ssh.failed"), pr.code)
		if pr.code == 255 {
			msg = i18n.T("eng.ssh.conn_failed")
		}
		pr.err = errors.New(msg)
		return pr
	}
	out, err := so.packet(pr.code, false)
	if err != nil {
		return bad(err)
	}
	pr.out, pr.stdout, pr.outTrunc = out, out.Data, so.trunc
	return pr
}
