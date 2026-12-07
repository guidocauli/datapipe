// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Variabili segrete (portachiavi di sistema) e sandbox dell'anteprima (bubblewrap).
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/zalando/go-keyring"
)

const keyringService = "pipenode"

// keyringGet legge dal portachiavi; se manca, prova la voce di DataPipe.
func keyringGet(name string) (string, error) {
	v, err := keyring.Get(keyringService, name)
	if err != nil {
		if old, err2 := keyring.Get(legacyName, name); err2 == nil {
			return old, nil
		}
	}
	return v, err
}

func secretEnv(name string) string { return "PNS_SECRET_" + strings.ToUpper(name) }

// LookupSecret legge un segreto dall'ambiente o dal portachiavi di sistema.
func LookupSecret(name string) (string, error) {
	if v, ok := os.LookupEnv(secretEnv(name)); ok {
		return v, nil
	}
	v, err := keyringGet(name)
	if err != nil {
		return "", fmt.Errorf(i18n.T("eng.secret.not_set"), name, secretEnv(name))
	}
	return v, nil
}

// SetSecret salva un segreto nel portachiavi di sistema.
func SetSecret(name, value string) error {
	if err := keyring.Set(keyringService, name, value); err != nil {
		return fmt.Errorf(i18n.T("eng.secret.no_keyring"), err, secretEnv(name))
	}
	return nil
}

func DeleteSecret(name string) error { return keyring.Delete(keyringService, name) }

// HasSecret dice se il segreto è disponibile.
func HasSecret(name string) bool {
	_, err := LookupSecret(name)
	return err == nil
}

func (r *Runner) mask(oc *Outcome) {
	if len(r.secrets) == 0 || oc == nil {
		return
	}
	hide := func(s string) string {
		for _, sec := range r.secrets {
			s = strings.ReplaceAll(s, sec, "••••••")
		}
		return s
	}
	res := &oc.Result
	res.Message = hide(res.Message)
	for _, pv := range []*Preview{res.Out, res.Err} {
		if pv != nil {
			pv.Text = hide(pv.Text)
		}
	}
}

// ------------------------------------------------------------------ sandbox

func (r *Runner) sandboxed(n *Node) bool {
	if r.p.Settings == nil || n.Host != "" || n.Container != "" {
		return false
	}
	switch r.p.Settings.Sandbox {
	case "always":
		return true
	case "preview":
		return r.opt.Mode == ModeSample
	}
	return false
}

// SandboxAvailable dice se la sandbox si può usare su questa macchina.
func SandboxAvailable() error {
	if runtime.GOOS != "linux" {
		return errors.New(i18n.T("eng.sandbox.linux_only"))
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		return errors.New(i18n.T("eng.sandbox.no_bwrap"))
	}
	return nil
}

// sandboxArgv avvolge il comando in bubblewrap: filesystem in sola lettura,
// niente rete, /tmp privata; scrivibile solo la cartella temporanea del nodo.
func sandboxArgv(argv []string, dir string) ([]string, error) {
	if err := SandboxAvailable(); err != nil {
		return nil, err
	}
	bw, _ := exec.LookPath("bwrap")
	out := []string{bw, "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--tmpfs", "/tmp", "--unshare-net", "--unshare-pid", "--unshare-ipc", "--die-with-parent", "--new-session"}
	// I file temporanei del nodo (script, {in}, {out}) stanno sotto la tmp di sistema.
	if dir != "" {
		out = append(out, "--ro-bind", dir, dir)
	}
	tmp := os.TempDir()
	for _, a := range argv {
		if strings.HasPrefix(a, tmp+string(os.PathSeparator)) {
			d := a[:len(tmp)+1+strings.IndexByte(a[len(tmp)+1:]+string(os.PathSeparator), os.PathSeparator)]
			out = append(out, "--bind", d, d)
		}
	}
	if dir != "" {
		out = append(out, "--chdir", dir)
	}
	return append(append(out, "--"), argv...), nil
}
