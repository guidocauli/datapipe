// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Esegui come: i programmi di una pipeline girano con l'utente che ha avviato
// PipeNode Studio, oppure con l'utente di default del progetto (impostazioni,
// run_as) o con quello di un singolo nodo; "root" indica i privilegi elevati
// (amministratore su Windows). Per cambiare utente si usa, per ciascun
// sistema operativo, un metodo del sistema: Linux e BSD pkexec, sudo, doas,
// run0; macOS osascript, sudo; Windows gsudo, sudo. PipeNode Studio non
// chiede né conserva password: le chiede il metodo (polkit, sudo, UAC, la
// finestra di macOS). Un nodo con un altro utente gira nell'anteprima live
// solo se il metodo non chiede password (sudo -n, doas -n), mai sul cluster.
package engine

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// RunAs è l'utente con cui eseguire i programmi e i metodi per ottenerlo.
type RunAs struct {
	// User: nome dell'utente; "root" = privilegi elevati. Nelle impostazioni
	// vuoto = l'utente che ha avviato PipeNode Studio; in un nodo vuoto =
	// quello del progetto.
	User    string    `yaml:"user,omitempty" json:"user,omitempty"`
	Linux   ElevateOS `yaml:"linux,omitempty" json:"linux,omitempty"` // anche BSD
	MacOS   ElevateOS `yaml:"macos,omitempty" json:"macos,omitempty"`
	Windows ElevateOS `yaml:"windows,omitempty" json:"windows,omitempty"`
}

// ElevateOS è il metodo di un sistema, con le opzioni da passargli.
type ElevateOS struct {
	Method string   `yaml:"method,omitempty" json:"method,omitempty"`
	Flags  []string `yaml:"flags,omitempty,flow" json:"flags,omitempty"`
}

// Sistemi e metodi (il primo è quello predefinito).
const (
	OSLinux   = "linux"
	OSMacOS   = "macos"
	OSWindows = "windows"
	RootUser  = "root"
)

var RunAsSystems = []string{OSLinux, OSMacOS, OSWindows}

var RunAsMethods = map[string][]string{
	OSLinux:   {"pkexec", "sudo", "doas", "run0"},
	OSMacOS:   {"osascript", "sudo"},
	OSWindows: {"gsudo", "sudo"},
}

// DefaultMethod è il metodo usato quando né il nodo né il progetto lo indicano.
func DefaultMethod(sys string) string { return RunAsMethods[sys][0] }

// HostOS è il sistema su cui gira PipeNode Studio, nei termini di RunAs.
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

// For restituisce il metodo indicato per il sistema sys.
func (e *RunAs) For(sys string) ElevateOS {
	switch sys {
	case OSMacOS:
		return e.MacOS
	case OSWindows:
		return e.Windows
	}
	return e.Linux
}

// Set imposta il metodo del sistema sys.
func (e *RunAs) Set(sys string, m ElevateOS) {
	switch sys {
	case OSMacOS:
		e.MacOS = m
	case OSWindows:
		e.Windows = m
	default:
		e.Linux = m
	}
}

// IsRoot: l'utente indicato chiede i privilegi elevati.
func (e *RunAs) IsRoot() bool { return e.User == RootUser }

var (
	curUserOnce sync.Once
	curUser     string
)

// CurrentUser è il nome dell'utente che ha avviato PipeNode Studio.
func CurrentUser() string {
	curUserOnce.Do(func() {
		if u, err := user.Current(); err == nil {
			curUser = u.Username
		}
		if i := strings.LastIndexAny(curUser, `\`); i >= 0 { // DOMINIO\nome su Windows
			curUser = curUser[i+1:]
		}
	})
	return curUser
}

// IsCurrentUser: name è l'utente che ha avviato PipeNode Studio.
func IsCurrentUser(name string) bool {
	if name == "" {
		return true
	}
	if i := strings.LastIndexAny(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	cur := CurrentUser()
	if runtime.GOOS == "windows" {
		return strings.EqualFold(name, cur)
	}
	return name == cur
}

// RunsProgram: il nodo esegue un programma (gli si applica Esegui come).
func (n *Node) RunsProgram() bool {
	switch n.Type {
	case TypeCommand, TypeScript:
		return true
	case TypeForEach, TypeRepeat:
		return n.Body != "pipeline"
	case TypeInput:
		return n.Source == SourceCommand
	}
	return false
}

// EffectiveRunAs unisce Esegui come del nodo e del progetto: utente e, per
// ciascun sistema, il metodo del nodo, altrimenti quello del progetto,
// altrimenti il predefinito. nil: il programma gira con l'utente che ha
// avviato PipeNode Studio (o il nodo non esegue programmi).
func (p *Pipeline) EffectiveRunAs(n *Node) *RunAs {
	if !n.RunsProgram() {
		return nil
	}
	var proj RunAs
	if p.Settings != nil && p.Settings.RunAs != nil {
		proj = *p.Settings.RunAs
	}
	var node RunAs
	if n.RunAs != nil {
		node = *n.RunAs
	}
	out := &RunAs{User: node.User}
	if out.User == "" {
		out.User = proj.User
	}
	if out.User == "" {
		return nil
	}
	for _, sys := range RunAsSystems {
		m := node.For(sys)
		if m.Method == "" {
			m = proj.For(sys)
		}
		if m.Method == "" {
			m = ElevateOS{Method: DefaultMethod(sys)}
		}
		out.Set(sys, m)
	}
	return out
}

// SwitchesUser: il nodo gira, su questa macchina, con un utente diverso da
// quello che ha avviato PipeNode Studio.
func (p *Pipeline) SwitchesUser(n *Node) *RunAs {
	e := p.EffectiveRunAs(n)
	if e == nil || IsCurrentUser(e.User) {
		return nil
	}
	return e
}

// NonInteractive: il metodo non chiede mai una password (sudo o doas con -n):
// il nodo può girare anche nell'anteprima live.
func (m ElevateOS) NonInteractive() bool {
	if m.Method != "sudo" && m.Method != "doas" {
		return false
	}
	for _, f := range m.Flags {
		if f == "-n" || f == "--non-interactive" {
			return true
		}
	}
	return false
}

// Prompts: il metodo chiede l'autenticazione a ogni esecuzione (pkexec,
// run0, osascript): elementi e parti del nodo girano uno alla volta.
func (m ElevateOS) Prompts() bool {
	switch m.Method {
	case "pkexec", "run0", "osascript":
		return true
	}
	return false
}

func validMethod(sys, method string) bool {
	for _, m := range RunAsMethods[sys] {
		if m == method {
			return true
		}
	}
	return false
}

// RunAsCheck controlla Esegui come effettivo di n per il sistema sys.
func RunAsCheck(n *Node, e *RunAs, sys string) error {
	if e == nil {
		return nil
	}
	if n.Host != "" || n.Container != "" {
		return errors.New(i18n.T("eng.runas.remote"))
	}
	m := e.For(sys)
	if !validMethod(sys, m.Method) {
		return fmt.Errorf(i18n.T("eng.runas.bad_method"), m.Method, i18n.T("eng.runas.os."+sys))
	}
	if !e.IsRoot() && sys == OSWindows && m.Method == "sudo" {
		return errors.New(i18n.T("eng.runas.no_user"))
	}
	return nil
}

// RunAsArgv restituisce argv eseguito come l'utente di e sul sistema sys.
// env sono le variabili del nodo (NOME=valore), che sudo, doas, pkexec e
// run0 non trasmettono: passano con env. dir è la cartella di lavoro; tmp
// la cartella temporanea del nodo (osascript vi scambia dati e risultati).
func RunAsArgv(sys string, e *RunAs, argv, env []string, dir, tmp string) ([]string, error) {
	m := e.For(sys)
	user := e.User
	if e.IsRoot() {
		user = "" // root è l'utente predefinito di ogni metodo
	}
	withEnv := argv
	if sys != OSWindows && len(env) > 0 {
		withEnv = append(append([]string{"/usr/bin/env"}, env...), argv...)
	}
	var out []string
	switch {
	case sys == OSWindows && m.Method == "gsudo":
		out = []string{"gsudo"}
		if user != "" {
			out = append(out, "-u", user)
		}
		out = append(append(out, m.Flags...), argv...)
	case sys == OSWindows && m.Method == "sudo":
		if user != "" {
			return nil, errors.New(i18n.T("eng.runas.no_user"))
		}
		out = append(append([]string{"sudo"}, m.Flags...), argv...)
	case sys == OSMacOS && m.Method == "osascript":
		return osascriptArgv(user, withEnv, dir, tmp)
	case sys != OSWindows && m.Method == "sudo":
		out = []string{"sudo"}
		if user != "" {
			out = append(out, "-u", user)
		}
		out = append(append(append(out, m.Flags...), "--"), withEnv...)
	case sys == OSLinux && m.Method == "doas":
		out = []string{"doas"}
		if user != "" {
			out = append(out, "-u", user)
		}
		out = append(append(append(out, m.Flags...), "--"), withEnv...)
	case sys == OSLinux && m.Method == "run0":
		out = []string{"run0"}
		if user != "" {
			out = append(out, "--user="+user)
		}
		out = append(out, "--chdir="+dir)
		out = append(append(out, m.Flags...), withEnv...)
	case sys == OSLinux && m.Method == "pkexec":
		// pkexec non conserva la cartella di lavoro: la ripristina sh
		out = []string{"pkexec"}
		if user != "" {
			out = append(out, "--user", user)
		}
		out = append(out, m.Flags...)
		out = append(append(out, "/bin/sh", "-c", `cd -- "$1" && shift && exec "$@"`, "pns-runas", dir), withEnv...)
	default:
		return nil, fmt.Errorf(i18n.T("eng.runas.bad_method"), m.Method, i18n.T("eng.runas.os."+sys))
	}
	return out, nil
}

// osascriptArgv: macOS chiede la password dell'amministratore in una
// finestra (do shell script … with administrator privileges); per un utente
// diverso da root il comando passa poi per sudo -u, già come root.
// AppleScript non collega stdin, stdout e codice di uscita: il comando li
// scambia con file in una cartella temporanea, che un piccolo script sh rilegge.
func osascriptArgv(user string, argv []string, dir, tmp string) ([]string, error) {
	d, err := os.MkdirTemp(tmp, "runas")
	if err != nil {
		return nil, err
	}
	in, out, errF, code := filepath.Join(d, "in"), filepath.Join(d, "out"), filepath.Join(d, "err"), filepath.Join(d, "code")
	words := make([]string, 0, len(argv)+4)
	if user != "" {
		words = append(words, "/usr/bin/sudo", "-u", shq(user), "--")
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
	return []string{"/bin/sh", "-c", wrap, "pns-runas", in, out, errF, code, script}, nil
}

// appleString quota s per una stringa AppleScript.
func appleString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// --- motore ----------------------------------------------------------------

// runAs è Esegui come del nodo su questa macchina (nil: utente attuale).
func (r *Runner) runAs(n *Node) *RunAs { return r.p.SwitchesUser(n) }

// previewBlocked: il nodo cambia utente con un metodo che chiede la password
// (o con la sandbox dell'anteprima): non gira nell'anteprima live.
func (r *Runner) previewBlocked(n *Node) bool {
	e := r.runAs(n)
	if e == nil {
		return false
	}
	return !e.For(HostOS()).NonInteractive() || r.sandboxSetting() != ""
}

// runAsPrompts: elementi e parti del nodo girano uno alla volta.
func (r *Runner) runAsPrompts(n *Node) bool {
	e := r.runAs(n)
	return e != nil && e.For(HostOS()).Prompts()
}

func (r *Runner) sandboxSetting() string {
	if r.p.Settings == nil {
		return ""
	}
	return r.p.Settings.Sandbox
}

// applyRunAs esegue argv con l'utente del nodo (esecuzione locale).
func (r *Runner) applyRunAs(n *Node, argv []string, tmp string, extra map[string]string) ([]string, error) {
	e := r.runAs(n)
	if e == nil {
		return argv, nil
	}
	sys := HostOS()
	if err := RunAsCheck(n, e, sys); err != nil {
		return nil, err
	}
	if r.sandboxSetting() == "always" {
		return nil, errors.New(i18n.T("eng.runas.sandbox"))
	}
	env := cpusEnv(maxInt(n.CPUs, 1))
	for _, k := range sortedKeys(n.Env) {
		env = append(env, k+"="+r.subst(n.Env[k], extra))
	}
	return RunAsArgv(sys, e, argv, env, r.p.Dir, tmp)
}

// --- export ----------------------------------------------------------------

// exportMethod è il metodo usato negli export per la shell (bash, make,
// Snakemake, DAGMan, Nextflow): quello di Linux e BSD.
func exportMethod(e *RunAs) ElevateOS { return e.Linux }

// runAsExportCheck: casi che gli export per la shell non sanno esprimere.
func runAsExportCheck(p *Pipeline, n *Node) error {
	e := p.EffectiveRunAs(n)
	if e == nil {
		return nil
	}
	if n.Host != "" || n.Container != "" {
		return errors.New(i18n.T("eng.runas.remote"))
	}
	if n.Conda != "" {
		return errors.New(i18n.T("eng.runas.export_conda"))
	}
	if m := exportMethod(e); !validMethod(OSLinux, m.Method) {
		return fmt.Errorf(i18n.T("eng.runas.bad_method"), m.Method, i18n.T("eng.runas.os."+OSLinux))
	}
	return nil
}

// runAsWords sono le parole di shell che precedono il comando (già
// quotate): un array bash AS_<id>, vuoto se lo script gira già con
// l'utente indicato. envWords sono le variabili NOME=valore del nodo.
func runAsWords(w func(string, ...interface{}), p *Pipeline, n *Node, indent, id string, envWords []string) []string {
	e := p.EffectiveRunAs(n)
	if e == nil {
		return nil
	}
	m := exportMethod(e)
	user := e.User
	if e.IsRoot() {
		user = ""
	}
	var ws []string
	switch m.Method {
	case "pkexec":
		ws = []string{"pkexec"}
		if user != "" {
			ws = append(ws, "--user", shWord(user))
		}
		for _, f := range m.Flags {
			ws = append(ws, shWord(f))
		}
		ws = append(ws, "/bin/sh", "-c", shq(`cd -- "$1" && shift && exec "$@"`), "pns-runas", `"$PWD"`)
	case "run0":
		ws = []string{"run0"}
		if user != "" {
			ws = append(ws, shWord("--user="+user))
		}
		ws = append(ws, `--chdir="$PWD"`)
		for _, f := range m.Flags {
			ws = append(ws, shWord(f))
		}
	default: // sudo, doas
		ws = []string{m.Method}
		if user != "" {
			ws = append(ws, "-u", shWord(user))
		}
		for _, f := range m.Flags {
			ws = append(ws, shWord(f))
		}
		ws = append(ws, "--")
	}
	ws = append(ws, "/usr/bin/env", `PNS_CPUS="$PNS_CPUS"`, `DATAPIPE_CPUS="$DATAPIPE_CPUS"`)
	ws = append(ws, envWords...)
	arr := "AS_" + id
	w("%sif [ \"$(id -un)\" = %s ]; then %s=(); else %s=(%s); fi\n", indent, shWord(e.User), arr, arr, strings.Join(ws, " "))
	return []string{`"${` + arr + `[@]}"`}
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)

// shWord quota s per la shell solo se serve.
func shWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return shq(s)
}

// noRunAs: CWL e Galaxy eseguono i passi in ambienti che non prevedono un
// cambio di utente.
func noRunAs(p *Pipeline) error {
	for _, n := range p.Nodes {
		if p.EffectiveRunAs(n) != nil {
			return fmt.Errorf("%s: %s", n.Name(), i18n.T("eng.runas.no_export"))
		}
	}
	return nil
}

// RunAsLabel descrive l'utente del nodo per la richiesta di fiducia e il
// riepilogo ("" se il nodo gira con l'utente attuale).
func (p *Pipeline) RunAsLabel(n *Node) string {
	e := p.SwitchesUser(n)
	if e == nil {
		return ""
	}
	return e.User + " (" + e.For(HostOS()).Method + ")"
}
