//go:build !nogui && (linux || freebsd || openbsd || netbsd)

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Integrazione con il desktop Linux: se PipeNode Studio non è installato (nessun
// it.guidocauli.pns.desktop nei percorsi XDG), all'avvio della GUI
// registra per l'utente la voce del menu e le icone in ~/.local/share, così
// l'icona compare anche avviando il binario del pacchetto portabile.
// Le voci create qui sono marcate (X-PNS-Generated) e si aggiornano se il
// programma viene spostato; si tolgono se nel sistema compare quella del
// pacchetto. PNS_NO_DESKTOP_ENTRY=1 disattiva tutto.
package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const desktopID = "it.guidocauli.pns.desktop"

func xdgDataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

func xdgDataDirs() []string {
	d := os.Getenv("XDG_DATA_DIRS")
	if d == "" {
		d = "/usr/local/share:/usr/share"
	}
	return filepath.SplitList(d)
}

// desktopExec quota il percorso per la chiave Exec (specifica Desktop Entry).
func desktopExec(path string) string {
	if !strings.ContainsAny(path, " \t\"'\\`$;&|<>()") {
		return path
	}
	// regola di quotatura delle Exec, poi quella delle stringhe: \ diventa \\\\
	r := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`)
	return `"` + r.Replace(path) + `"`
}

func desktopEntry(exe string) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Version=1.5
Name=PipeNode Studio
GenericName=Pipeline editor
GenericName[it]=Editor di pipeline
Comment=Graphical editor of node pipelines with live preview
Comment[it]=Editor grafico di pipeline a nodi con anteprima live
Exec=%s %%f
Icon=pipenode
Terminal=false
Categories=Development;IDE;
Keywords=pipeline;shell;grep;awk;sed;jq;data;workflow;
Keywords[it]=pipeline;shell;grep;awk;sed;jq;dati;flusso;
StartupNotify=true
StartupWMClass=PipeNode Studio
X-PNS-Generated=true
`, desktopExec(exe))
}

// generatedExec restituisce il percorso del programma di una voce creata da
// PipeNode Studio ("" se la voce non è stata creata da PipeNode Studio).
func generatedExec(b []byte) (string, bool) {
	s := string(b)
	if !strings.Contains(s, "\nX-PNS-Generated=true") {
		return "", false
	}
	for _, l := range strings.Split(s, "\n") {
		if rest, ok := strings.CutPrefix(l, "Exec="); ok {
			rest = strings.TrimSuffix(strings.TrimSpace(rest), " %f")
			if strings.HasPrefix(rest, `"`) && strings.HasSuffix(rest, `"`) {
				rest = strings.NewReplacer(`\\\\`, `\`, `\\"`, `"`, "\\\\`", "`", `\\$`, "$").Replace(rest[1 : len(rest)-1])
			}
			return rest, true
		}
	}
	return "", true
}

// removeLegacyEntry toglie la voce del menu e le icone che DataPipe (il nome
// precedente) aveva scritto per l'utente; quelle installate a mano restano.
func removeLegacyEntry(home string) []string {
	entry := filepath.Join(home, "applications", "it.guidocauli.datapipe.desktop")
	b, err := os.ReadFile(entry)
	if err != nil || !strings.Contains(string(b), "\nX-DataPipe-Generated=true") {
		return nil
	}
	removed := []string{entry}
	os.Remove(entry)
	for _, s := range iconSizes {
		p := filepath.Join(home, "icons", "hicolor", fmt.Sprintf("%dx%d", s, s), "apps", "datapipe.png")
		if os.Remove(p) == nil {
			removed = append(removed, p)
		}
	}
	if p := filepath.Join(home, "icons", "hicolor", "scalable", "apps", "datapipe.svg"); os.Remove(p) == nil {
		removed = append(removed, p)
	}
	return removed
}

// installDesktopEntry registra voce del menu e icone per l'utente, se serve.
// Restituisce i file scritti o rimossi (per i test).
func installDesktopEntry(exe string) ([]string, error) {
	if os.Getenv("PNS_NO_DESKTOP_ENTRY") != "" || exe == "" {
		return nil, nil
	}
	home := xdgDataHome()
	if home == "" {
		return nil, nil
	}
	if len(removeLegacyEntry(home)) > 0 {
		refreshDesktop(home)
	}
	userEntry := filepath.Join(home, "applications", desktopID)
	system := false
	for _, d := range xdgDataDirs() {
		if filepath.Clean(d) == filepath.Clean(home) {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "applications", desktopID)); err == nil {
			system = true
		}
	}
	old, err := os.ReadFile(userEntry)
	exists := err == nil
	oldExec, generated := generatedExec(old)
	var touched []string
	switch {
	case exists && !generated:
		return nil, nil // installata dall'utente (install.sh --user): non si tocca
	case system && generated:
		// installato il pacchetto: la voce di sistema basta
		os.Remove(userEntry)
		touched = append(touched, userEntry)
		for _, s := range iconSizes {
			p := filepath.Join(home, "icons", "hicolor", fmt.Sprintf("%dx%d", s, s), "apps", "pipenode.png")
			os.Remove(p)
		}
		os.Remove(filepath.Join(home, "icons", "hicolor", "scalable", "apps", "pipenode.svg"))
		refreshDesktop(home)
		return touched, nil
	case system:
		return nil, nil
	case exists && generated && oldExec == exe:
		return nil, nil // già a posto
	case exists && generated:
		if _, err := os.Stat(oldExec); err == nil {
			return nil, nil // punta a un'altra copia ancora presente
		}
	}
	write := func(path string, b []byte) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			return err
		}
		touched = append(touched, path)
		return nil
	}
	for _, s := range iconSizes {
		p := filepath.Join(home, "icons", "hicolor", fmt.Sprintf("%dx%d", s, s), "apps", "pipenode.png")
		if err := write(p, iconFile(fmt.Sprintf("pipenode-%d.png", s))); err != nil {
			return touched, err
		}
	}
	if err := write(filepath.Join(home, "icons", "hicolor", "scalable", "apps", "pipenode.svg"), iconFile("pipenode.svg")); err != nil {
		return touched, err
	}
	if err := write(userEntry, []byte(desktopEntry(exe))); err != nil {
		return touched, err
	}
	refreshDesktop(home)
	return touched, nil
}

func refreshDesktop(home string) {
	run := func(name string, args ...string) {
		if p, err := exec.LookPath(name); err == nil {
			exec.Command(p, args...).Run()
		}
	}
	run("update-desktop-database", "-q", filepath.Join(home, "applications"))
	run("gtk-update-icon-cache", "-q", "-t", filepath.Join(home, "icons", "hicolor"))
}

// setupDesktop è chiamata all'avvio della GUI.
func setupDesktop() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	// I binari temporanei di "go run" e dei test non si registrano.
	if strings.Contains(exe, string(filepath.Separator)+"go-build") || strings.HasSuffix(exe, ".test") {
		return
	}
	installDesktopEntry(exe)
}
