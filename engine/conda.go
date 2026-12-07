// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ambienti conda per nodo. Un nodo con "conda: envs/allineamento.yml" gira in un
// ambiente creato da quel file (micromamba, mamba o conda), in una cartella
// propria della cache utente. Alla prima creazione PipeNode Studio scrive accanto al
// file il lockfile della piattaforma (envs/allineamento.linux-64.lock, elenco
// esplicito dei pacchetti con hash): da lì in poi l'ambiente si ricrea sempre
// dal lockfile, con le stesse versioni esatte, su ogni macchina della stessa
// piattaforma. "pipenode lock" rigenera i lockfile dai file .yml.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// CondaFrontend trova micromamba, mamba o conda (PNS_CONDA per sceglierlo).
func CondaFrontend() (string, error) {
	if c := os.Getenv("PNS_CONDA"); c != "" {
		return exec.LookPath(c)
	}
	for _, c := range []string{"micromamba", "mamba", "conda"} {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New(i18n.T("eng.conda.no_frontend"))
}

func isMicromamba(front string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(front)), "micromamba")
}

// CondaPlatform è la piattaforma conda di questa macchina (linux-64, osx-arm64…).
func CondaPlatform() string {
	arch := map[string]string{"amd64": "64", "arm64": "aarch64", "ppc64le": "ppc64le", "386": "32"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	switch runtime.GOOS {
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "osx-arm64"
		}
		return "osx-" + arch
	case "windows":
		return "win-" + arch
	}
	return runtime.GOOS + "-" + arch
}

// CondaLockPath è il lockfile di un file di ambiente per questa piattaforma.
func CondaLockPath(envFile string) string {
	base := strings.TrimSuffix(envFile, filepath.Ext(envFile))
	return base + "." + CondaPlatform() + ".lock"
}

// CondaDir è la cartella degli ambienti (PNS_CONDA_DIR o la cache utente).
func CondaDir() (string, error) {
	if d := os.Getenv("PNS_CONDA_DIR"); d != "" {
		return d, nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(AppDir(d), "conda"), nil
}

// condaSpec è il file da cui si crea l'ambiente: il lockfile se c'è.
func condaSpec(envFile string) (spec string, locked bool, err error) {
	if _, err := os.Stat(envFile); err != nil {
		return "", false, err
	}
	if lock := CondaLockPath(envFile); fileExists(lock) {
		return lock, true, nil
	}
	return envFile, false, nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// condaPrefix è la cartella dell'ambiente: dipende dal contenuto del file da
// cui si crea, così un file cambiato dà un ambiente nuovo.
func condaPrefix(spec string) (string, error) {
	b, err := os.ReadFile(spec)
	if err != nil {
		return "", err
	}
	root, err := CondaDir()
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return filepath.Join(root, hex.EncodeToString(h[:])[:16]), nil
}

var (
	condaMu   sync.Mutex
	condaJobs = map[string]*condaJob{} // prefix -> creazione in corso
)

type condaJob struct {
	done chan struct{}
	err  error
}

const condaReady = ".pipenode-ready"

// condaIsReady dice se l'ambiente è completo (anche se creato da DataPipe).
func condaIsReady(prefix string) bool {
	return fileExists(filepath.Join(prefix, condaReady)) || fileExists(filepath.Join(prefix, ".datapipe-ready"))
}

// EnsureCondaEnv crea (se manca) l'ambiente di un file .yml e ne restituisce
// la cartella. La creazione continua anche se ctx viene annullato: chi chiama
// smette solo di aspettare, e il run successivo trova l'ambiente pronto.
func EnsureCondaEnv(ctx context.Context, envFile string, progress func(string)) (string, error) {
	spec, locked, err := condaSpec(envFile)
	if err != nil {
		return "", err
	}
	prefix, err := condaPrefix(spec)
	if err != nil {
		return "", err
	}
	if condaIsReady(prefix) {
		return prefix, nil
	}
	condaMu.Lock()
	job := condaJobs[prefix]
	if job == nil {
		job = &condaJob{done: make(chan struct{})}
		condaJobs[prefix] = job
		go func() {
			job.err = createCondaEnv(envFile, spec, prefix, locked)
			condaMu.Lock()
			delete(condaJobs, prefix)
			condaMu.Unlock()
			close(job.done)
		}()
	}
	condaMu.Unlock()
	if progress != nil {
		progress(fmt.Sprintf(i18n.T("eng.conda.creating"), filepath.Base(envFile)))
	}
	select {
	case <-job.done:
		return prefix, job.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func createCondaEnv(envFile, spec, prefix string, locked bool) error {
	front, err := CondaFrontend()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(prefix), 0o755); err != nil {
		return err
	}
	// un altro processo può creare lo stesso ambiente: lo si aspetta
	lockDir := prefix + ".creating"
	for i := 0; ; i++ {
		if err := os.Mkdir(lockDir, 0o755); err == nil {
			break
		}
		if condaIsReady(prefix) {
			return nil
		}
		if st, err := os.Stat(lockDir); err == nil && time.Since(st.ModTime()) > 2*time.Hour {
			os.RemoveAll(lockDir) // avanzo di una creazione interrotta
			continue
		}
		time.Sleep(2 * time.Second)
	}
	defer os.RemoveAll(lockDir)
	if condaIsReady(prefix) {
		return nil
	}
	os.RemoveAll(prefix) // ambiente a metà di un tentativo precedente
	var args []string
	switch {
	case isMicromamba(front):
		args = []string{"create", "-y", "-q", "-p", prefix, "-f", spec}
	case locked:
		args = []string{"create", "-y", "-q", "-p", prefix, "--file", spec}
	default:
		args = []string{"env", "create", "-q", "-p", prefix, "-f", spec}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	out, err := exec.CommandContext(ctx, front, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf(i18n.T("eng.conda.create_failed"), filepath.Base(envFile), lastLines(string(out), 6))
	}
	if err := os.WriteFile(filepath.Join(prefix, condaReady), []byte(spec+"\n"), 0o644); err != nil {
		return err
	}
	if !locked {
		// lockfile per le esecuzioni successive (best effort: la cartella
		// può non essere scrivibile)
		lock := CondaLockPath(envFile)
		if writeCondaLock(front, prefix, lock) == nil {
			aliasCondaEnv(lock, prefix)
		}
	}
	return nil
}

// aliasCondaEnv: l'ambiente appena creato dal .yml è anche quello del suo
// lockfile (che d'ora in poi decide la cartella): un collegamento evita di
// ricrearlo. Dove i collegamenti non si possono fare, si ricrea una volta.
func aliasCondaEnv(lock, prefix string) {
	lp, err := condaPrefix(lock)
	if err != nil || lp == prefix || fileExists(lp) {
		return
	}
	os.Symlink(prefix, lp)
}

// writeCondaLock scrive l'elenco esplicito dei pacchetti di un ambiente.
func writeCondaLock(front, prefix, lock string) error {
	var args []string
	if isMicromamba(front) {
		args = []string{"env", "export", "-p", prefix, "--explicit", "--md5"}
	} else {
		args = []string{"list", "-p", prefix, "--explicit", "--md5"}
	}
	out, err := exec.Command(front, args...).Output()
	if err != nil {
		return err
	}
	if !strings.Contains(string(out), "@EXPLICIT") {
		return errors.New("lock: " + strings.TrimSpace(string(out)))
	}
	header := fmt.Sprintf(i18n.T("eng.conda.lock_header"), CondaPlatform())
	return os.WriteFile(lock, append([]byte(header), out...), 0o644)
}

// LockCondaEnv rigenera il lockfile di un file .yml: crea l'ambiente dal .yml
// (ignorando il lockfile vecchio) e scrive quello nuovo.
func LockCondaEnv(ctx context.Context, envFile string) (string, error) {
	front, err := CondaFrontend()
	if err != nil {
		return "", err
	}
	prefix, err := condaPrefix(envFile)
	if err != nil {
		return "", err
	}
	if !condaIsReady(prefix) {
		if err := createCondaEnv(envFile, envFile, prefix, false); err != nil {
			return "", err
		}
	}
	lock := CondaLockPath(envFile)
	if err := writeCondaLock(front, prefix, lock); err != nil {
		return "", err
	}
	aliasCondaEnv(lock, prefix)
	return lock, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// condaArgv avvolge argv nell'ambiente del nodo.
func (r *Runner) condaArgv(n *Node, argv []string) ([]string, error) {
	envFile := r.resolvePath(r.subst(n.Conda, nil))
	ctx := r.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	prefix, err := EnsureCondaEnv(ctx, envFile, func(msg string) {
		if r.send != nil {
			r.send(Result{Node: n.ID, Mode: r.opt.Mode, Status: StRunning, Message: msg})
		}
	})
	if err != nil {
		return nil, err
	}
	front, err := CondaFrontend()
	if err != nil {
		return nil, err
	}
	if isMicromamba(front) {
		return append([]string{front, "run", "-p", prefix}, argv...), nil
	}
	return append([]string{front, "run", "--no-capture-output", "-p", prefix}, argv...), nil
}

// condaKey è l'impronta dell'ambiente del nodo, per cache e ripresa.
func (r *Runner) condaKey(n *Node) string {
	if n.Conda == "" {
		return ""
	}
	spec, _, err := condaSpec(r.resolvePath(r.subst(n.Conda, nil)))
	if err != nil {
		return "missing"
	}
	b, _ := os.ReadFile(spec)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

// condaNodeArgv: riga di comando di un nodo con ambiente conda. Programma e
// interprete si cercano nell'ambiente, non nel PATH di questa macchina.
func (r *Runner) condaNodeArgv(n *Node, script bool, tmp string, extra map[string]string) ([]string, error) {
	var argv []string
	if script {
		interp := n.Interpreter
		if interp == "" {
			c, ok := interpreters[n.Lang]
			if !ok {
				return nil, fmt.Errorf(i18n.T("eng.err.unknown_lang"), n.Lang)
			}
			interp = c[0]
		}
		sp := filepath.Join(tmp, "script"+scriptExt[n.Lang])
		if err := os.WriteFile(sp, []byte(n.Code), 0o700); err != nil {
			return nil, err
		}
		argv = []string{interp}
		if n.Lang == "pwsh" {
			argv = append(argv, "-NoProfile", "-File")
		}
		argv = append(argv, sp)
	} else {
		prog := strings.TrimSpace(r.subst(n.Program, extra))
		if prog == "" {
			return nil, errors.New(i18n.T("eng.err.no_program"))
		}
		argv = []string{prog}
	}
	for _, a := range n.Args {
		argv = append(argv, r.subst(a, extra))
	}
	return r.condaArgv(n, argv)
}
