// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Esecuzione di un nodo su un host remoto (SSH) o in un container (podman/docker).
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// remoteInterp è l'interprete da usare dove non si può cercarlo localmente.
func remoteInterp(n *Node) (string, error) {
	if n.Interpreter != "" {
		return n.Interpreter, nil
	}
	c, ok := interpreters[n.Lang]
	if !ok {
		return "", fmt.Errorf(i18n.T("eng.err.unknown_lang"), n.Lang)
	}
	if n.Lang == "python" {
		return "python3", nil
	}
	return c[0], nil
}

// SSHArgs restituisce il comando ssh di un nodo (programma e opzioni).
func SSHArgs(n *Node) []string {
	cmd := strings.TrimSpace(n.SSHCommand)
	if cmd == "" {
		cmd = "ssh"
	}
	args := SplitArgs(cmd)
	return append(args, "-o", "BatchMode=yes")
}

var filePlaceholder = []string{"{in}", "{in2}", "{in3}", "{in4}", "{in5}", "{in6}", "{out}", "{tmp}"}

func (r *Runner) sshArgv(n *Node, script bool, extra map[string]string) ([]string, error) {
	if sshNeedsFiles(n) {
		return nil, errors.New(i18n.T("eng.err.remote_files"))
	}
	ssh := SSHArgs(n)
	if _, err := exec.LookPath(ssh[0]); err != nil {
		return nil, fmt.Errorf(i18n.T("eng.err.no_ssh_client"), ssh[0])
	}
	host := r.subst(n.Host, extra)
	var words []string
	for _, a := range n.Args {
		words = append(words, shq(r.subst(a, extra)))
	}
	env, err := r.remoteEnv(n, extra)
	if err != nil {
		return nil, err
	}
	var remote string
	if script {
		interp, err := remoteInterp(n)
		if err != nil {
			return nil, err
		}
		b64 := base64.StdEncoding.EncodeToString([]byte(n.Code))
		remote = fmt.Sprintf(`t=$(mktemp) && printf %%s %s | base64 -d > "$t" && %s%s "$t"%s; rc=$?; rm -f "$t"; exit $rc`,
			shq(b64), env, shq(interp), joinPrefixed(words))
	} else {
		prog := strings.TrimSpace(r.subst(n.Program, extra))
		if prog == "" {
			return nil, errors.New(i18n.T("eng.err.no_program"))
		}
		remote = env + shq(prog) + joinPrefixed(words)
	}
	return append(append(ssh, host, "--"), remote), nil
}

func joinPrefixed(words []string) string {
	if len(words) == 0 {
		return ""
	}
	return " " + strings.Join(words, " ")
}

// ContainerRuntime sceglie podman o docker.
func ContainerRuntime(n *Node) (string, error) {
	if n.Runtime != "" {
		return exec.LookPath(n.Runtime)
	}
	for _, c := range []string{"podman", "docker"} {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New(i18n.T("eng.err.no_runtime"))
}

func (r *Runner) containerArgv(n *Node, script bool, tmp string, extra map[string]string) ([]string, error) {
	rt, err := ContainerRuntime(n)
	if err != nil {
		return nil, err
	}
	// I file del nodo stanno in tmp, montata in /pd; la cartella della pipeline in /work.
	inner := map[string]string{}
	for k, v := range extra {
		if strings.HasPrefix(v, tmp) {
			inner[k] = "/pd" + filepath.ToSlash(strings.TrimPrefix(v, tmp))
		} else {
			inner[k] = v
		}
	}
	inner["dir"] = "/work"
	var cmd []string
	if script {
		interp, err := remoteInterp(n)
		if err != nil {
			return nil, err
		}
		name := "script" + scriptExt[n.Lang]
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(n.Code), 0o755); err != nil {
			return nil, err
		}
		cmd = []string{interp, "/pd/" + name}
	} else {
		prog := strings.TrimSpace(r.subst(n.Program, inner))
		if prog == "" {
			return nil, errors.New(i18n.T("eng.err.no_program"))
		}
		cmd = []string{prog}
	}
	for _, a := range n.Args {
		cmd = append(cmd, r.subst(a, inner))
	}
	argv := []string{rt, "run", "--rm", "-i"}
	if !n.ContainerNet {
		argv = append(argv, "--network=none")
	}
	label := ""
	isPodman := strings.Contains(filepath.Base(rt), "podman")
	if isPodman && runtime.GOOS == "linux" {
		label = ":Z"
	}
	if !isPodman && runtime.GOOS != "windows" {
		argv = append(argv, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()))
	}
	os.Chmod(tmp, 0o777)
	argv = append(argv, "-v", tmp+":/pd"+label)
	if r.p.Dir != "" {
		ro := ":ro"
		if label != "" {
			ro = ":ro,Z"
		}
		argv = append(argv, "-v", r.p.Dir+":/work"+ro)
	}
	argv = append(argv, "-w", "/work")
	for k, v := range n.Env {
		argv = append(argv, "-e", k+"="+r.subst(v, inner))
	}
	argv = append(argv, r.subst(n.Container, inner))
	return append(argv, cmd...), nil
}
