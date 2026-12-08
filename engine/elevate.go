// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Esecuzione con privilegi elevati: un nodo Comando, Script, Per ogni o
// Ripeti indica, per ciascun sistema operativo, il metodo con cui ottenere
// i privilegi (e le opzioni del metodo). Linux e BSD: pkexec (richiesta
// grafica di polkit), sudo, doas, run0; macOS: osascript (richiesta grafica
// dell'amministratore), sudo; Windows: gsudo, sudo (Windows 11).
// I nodi elevati non girano nell'anteprima live né sul cluster.
package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Elevate descrive l'esecuzione con privilegi elevati di un nodo.
type Elevate struct {
	Linux   ElevateOS `yaml:"linux,omitempty" json:"linux,omitempty"` // anche BSD
	MacOS   ElevateOS `yaml:"macos,omitempty" json:"macos,omitempty"`
	Windows ElevateOS `yaml:"windows,omitempty" json:"windows,omitempty"`
	// User: utente con cui eseguire (vuoto = root / amministratore).
	User string `yaml:"user,omitempty" json:"user,omitempty"`
}

// ElevateOS è il metodo di un sistema, con le opzioni da passargli.
type ElevateOS struct {
	Method string   `yaml:"method,omitempty" json:"method,omitempty"`
	Flags  []string `yaml:"flags,omitempty,flow" json:"flags,omitempty"`
}

// Sistemi e metodi di elevazione (il primo è quello proposto).
const (
	OSLinux   = "linux"
	OSMacOS   = "macos"
	OSWindows = "windows"
)

var ElevateSystems = []string{OSLinux, OSMacOS, OSWindows}

var ElevateMethods = map[string][]string{
	OSLinux:   {"pkexec", "sudo", "doas", "run0"},
	OSMacOS:   {"osascript", "sudo"},
	OSWindows: {"gsudo", "sudo"},
}

// DefaultElevate è l'elevazione proposta attivando l'opzione.
func DefaultElevate() *Elevate {
	return &Elevate{Linux: ElevateOS{Method: "pkexec"}, MacOS: ElevateOS{Method: "osascript"}, Windows: ElevateOS{Method: "gsudo"}}
}

// HostOS è il sistema su cui gira PipeNode Studio, nei termini di Elevate.
func HostOS() string { return systemOf(runtime.GOOS) }

func systemOf(goos string) string {
	switch goos {
	case "darwin":
		return OSMacOS
	case "windows":
		return OSWindows
	}
	return OSLinux
}

// For restituisce il metodo del sistema os.
func (e *Elevate) For(os string) ElevateOS {
	switch os {
	case OSMacOS:
		return e.MacOS
	case OSWindows:
		return e.Windows
	}
	return e.Linux
}

// Set imposta il metodo del sistema os.
func (e *Elevate) Set(os string, m ElevateOS) {
	switch os {
	case OSMacOS:
		e.MacOS = m
	case OSWindows:
		e.Windows = m
	default:
		e.Linux = m
	}
}

// ElevateProgram è il programma del metodo (per la verifica e il trust).
func ElevateProgram(method string) string {
	if method == "osascript" {
		return "osascript"
	}
	return method
}

func validMethod(os, method string) bool {
	for _, m := range ElevateMethods[os] {
		if m == method {
			return true
		}
	}
	return false
}

// ElevateCheck controlla l'elevazione di n per il sistema os ("" se va bene).
func ElevateCheck(n *Node, os string) error {
	e := n.Elevate
	if e == nil {
		return nil
	}
	if n.Host != "" || n.Container != "" {
		return errors.New(i18n.T("eng.elevate.remote"))
	}
	m := e.For(os)
	if m.Method == "" {
		return fmt.Errorf(i18n.T("eng.elevate.no_method"), i18n.T("eng.elevate.os."+os))
	}
	if !validMethod(os, m.Method) {
		return fmt.Errorf(i18n.T("eng.elevate.bad_method"), m.Method, i18n.T("eng.elevate.os."+os))
	}
	if e.User != "" && os == OSWindows && m.Method == "sudo" {
		return errors.New(i18n.T("eng.elevate.no_user"))
	}
	return nil
}

// ElevateArgv restituisce argv eseguito con privilegi elevati sul sistema
// os. env sono le variabili del nodo (NOME=valore), che sudo, doas, pkexec
// e run0 non trasmettono: passano con env. dir è la cartella di lavoro; tmp
// la cartella temporanea del nodo (osascript vi scambia dati e risultati).
func ElevateArgv(os string, e *Elevate, argv, env []string, dir, tmp string) ([]string, error) {
	m := e.For(os)
	withEnv := argv
	if os != OSWindows && len(env) > 0 {
		withEnv = append(append([]string{"/usr/bin/env"}, env...), argv...)
	}
	var out []string
	switch {
	case os == OSWindows && m.Method == "gsudo":
		out = []string{"gsudo"}
		if e.User != "" {
			out = append(out, "-u", e.User)
		}
		out = append(append(out, m.Flags...), argv...)
	case os == OSWindows && m.Method == "sudo":
		out = append(append([]string{"sudo"}, m.Flags...), argv...)
	case os == OSMacOS && m.Method == "osascript":
		return osascriptArgv(e, withEnv, dir, tmp)
	case m.Method == "sudo":
		out = []string{"sudo"}
		if e.User != "" {
			out = append(out, "-u", e.User)
		}
		out = append(append(append(out, m.Flags...), "--"), withEnv...)
	case os == OSLinux && m.Method == "doas":
		out = []string{"doas"}
		if e.User != "" {
			out = append(out, "-u", e.User)
		}
		out = append(append(append(out, m.Flags...), "--"), withEnv...)
	case os == OSLinux && m.Method == "run0":
		out = []string{"run0"}
		if e.User != "" {
			out = append(out, "--user="+e.User)
		}
		out = append(out, "--chdir="+dir)
		out = append(append(out, m.Flags...), withEnv...)
	case os == OSLinux && m.Method == "pkexec":
		// pkexec non conserva la cartella di lavoro: la ripristina sh
		out = []string{"pkexec"}
		if e.User != "" {
			out = append(out, "--user", e.User)
		}
		out = append(out, m.Flags...)
		out = append(append(out, "/bin/sh", "-c", `cd -- "$1" && shift && exec "$@"`, "pns-elevate", dir), withEnv...)
	default:
		return nil, fmt.Errorf(i18n.T("eng.elevate.bad_method"), m.Method, i18n.T("eng.elevate.os."+os))
	}
	return out, nil
}

// osascriptArgv: macOS chiede la password dell'amministratore in una
// finestra (do shell script … with administrator privileges). AppleScript
// non collega stdin, stdout e codice di uscita: il comando li scambia con
// file in una cartella temporanea, che un piccolo script sh rilegge.
func osascriptArgv(e *Elevate, argv []string, dir, tmp string) ([]string, error) {
	d, err := os.MkdirTemp(tmp, "elevate")
	if err != nil {
		return nil, err
	}
	in, out, errF, code := filepath.Join(d, "in"), filepath.Join(d, "out"), filepath.Join(d, "err"), filepath.Join(d, "code")
	words := make([]string, 0, len(argv)+3)
	if e.User != "" {
		words = append(words, "/usr/bin/sudo", "-u", shq(e.User), "--")
	}
	for _, a := range argv {
		words = append(words, shq(a))
	}
	inner := fmt.Sprintf("cd %s && %s < %s > %s 2> %s; echo $? > %s",
		shq(dir), strings.Join(words, " "), shq(in), shq(out), shq(errF), shq(code))
	// le opzioni del metodo non si applicano ad AppleScript
	script := `do shell script "` + appleString(inner) + `" with prompt "PipeNode Studio" with administrator privileges`
	wrap := `cat > "$1" && /usr/bin/osascript -e "$5" > /dev/null || exit 126
cat "$2"; cat "$3" >&2; exit "$(cat "$4")"`
	return []string{"/bin/sh", "-c", wrap, "pns-elevate", in, out, errF, code, script}, nil
}

// appleString quota s per una stringa AppleScript.
func appleString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// elevate applica l'elevazione del nodo ad argv (esecuzione locale).
func (r *Runner) elevate(n *Node, argv []string, tmp string, extra map[string]string) ([]string, error) {
	if n.Elevate == nil {
		return argv, nil
	}
	os := HostOS()
	if err := ElevateCheck(n, os); err != nil {
		return nil, err
	}
	if r.p.Settings != nil && r.p.Settings.Sandbox == "always" {
		return nil, errors.New(i18n.T("eng.elevate.sandbox"))
	}
	env := cpusEnv(maxInt(n.CPUs, 1))
	for _, k := range sortedKeys(n.Env) {
		env = append(env, k+"="+r.subst(n.Env[k], extra))
	}
	return ElevateArgv(os, n.Elevate, argv, env, r.p.Dir, tmp)
}

// exportElevate è il metodo usato negli export per la shell (bash, make,
// Snakemake, DAGMan, Nextflow): quello di Linux e BSD; in sua assenza sudo.
func exportElevate(e *Elevate) ElevateOS {
	if e.Linux.Method != "" {
		return e.Linux
	}
	if e.MacOS.Method == "sudo" {
		return e.MacOS
	}
	return ElevateOS{Method: "sudo"}
}

// elevateExportCheck: casi che gli export per la shell non sanno esprimere.
func elevateExportCheck(n *Node) error {
	if n.Elevate == nil {
		return nil
	}
	if n.Host != "" || n.Container != "" {
		return errors.New(i18n.T("eng.elevate.remote"))
	}
	if n.Conda != "" {
		return errors.New(i18n.T("eng.elevate.export_conda"))
	}
	if m := exportElevate(n.Elevate); !validMethod(OSLinux, m.Method) {
		return fmt.Errorf(i18n.T("eng.elevate.bad_method"), m.Method, i18n.T("eng.elevate.os."+OSLinux))
	}
	return nil
}

// elevateWords sono le parole di shell che precedono il comando elevato
// (già quotate); envWords sono le variabili NOME=valore del nodo.
func elevateWords(n *Node, envWords []string) []string {
	e := n.Elevate
	m := exportElevate(e)
	var w []string
	switch m.Method {
	case "pkexec":
		w = []string{"pkexec"}
		if e.User != "" {
			w = append(w, "--user", shWord(e.User))
		}
		for _, f := range m.Flags {
			w = append(w, shWord(f))
		}
		w = append(w, "/bin/sh", "-c", shq(`cd -- "$1" && shift && exec "$@"`), "pns-elevate", `"$PWD"`)
	case "run0":
		w = []string{"run0"}
		if e.User != "" {
			w = append(w, shWord("--user="+e.User))
		}
		w = append(w, `--chdir="$PWD"`)
		for _, f := range m.Flags {
			w = append(w, shWord(f))
		}
	default: // sudo, doas
		w = []string{m.Method}
		if e.User != "" {
			w = append(w, "-u", shWord(e.User))
		}
		for _, f := range m.Flags {
			w = append(w, shWord(f))
		}
		w = append(w, "--")
	}
	w = append(w, "/usr/bin/env", `PNS_CPUS="$PNS_CPUS"`, `DATAPIPE_CPUS="$DATAPIPE_CPUS"`)
	return append(w, envWords...)
}

// noElevated: CWL e Galaxy eseguono i passi in ambienti che non prevedono
// privilegi elevati.
func noElevated(p *Pipeline) error {
	for _, n := range p.Nodes {
		if n.Elevate != nil {
			return fmt.Errorf("%s: %s", n.Name(), i18n.T("eng.elevate.no_export"))
		}
	}
	return nil
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)

// shWord quota s per la shell solo se serve.
func shWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return shq(s)
}

// ElevatePrompts: il metodo del sistema attuale chiede l'autenticazione a
// ogni esecuzione (pkexec, run0, osascript): elementi e parti del nodo
// vanno eseguiti uno alla volta, non in parallelo.
func (n *Node) ElevatePrompts() bool {
	if n.Elevate == nil {
		return false
	}
	switch n.Elevate.For(HostOS()).Method {
	case "pkexec", "run0", "osascript":
		return true
	}
	return false
}
