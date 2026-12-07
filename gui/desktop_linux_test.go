//go:build !nogui && (linux || freebsd || openbsd || netbsd)

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopEntry(t *testing.T) {
	home, sys := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_DATA_DIRS", sys)
	t.Setenv("PNS_NO_DESKTOP_ENTRY", "")
	bin := t.TempDir()
	exe := filepath.Join(bin, "my apps", "data$pipe")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("x"), 0o755)
	entry := filepath.Join(home, "applications", desktopID)

	files, err := installDesktopEntry(exe)
	if err != nil || len(files) != len(iconSizes)+2 {
		t.Fatal(files, err)
	}
	b, _ := os.ReadFile(entry)
	if !strings.Contains(string(b), "Icon=pipenode\n") || !strings.Contains(string(b), "StartupWMClass=PipeNode Studio") {
		t.Fatal(string(b))
	}
	if got, gen := generatedExec(b); !gen || got != exe {
		t.Fatalf("Exec letto %q (%v), scritto %q\n%s", got, gen, exe, b)
	}
	for _, s := range []string{"48x48/apps/pipenode.png", "scalable/apps/pipenode.svg"} {
		if _, err := os.Stat(filepath.Join(home, "icons", "hicolor", s)); err != nil {
			t.Error(err)
		}
	}
	// Già a posto: niente da fare.
	if files, _ := installDesktopEntry(exe); len(files) != 0 {
		t.Fatal(files)
	}
	// Un'altra copia, mentre la prima esiste: la voce resta alla prima.
	other := filepath.Join(bin, "pipenode2")
	os.WriteFile(other, []byte("x"), 0o755)
	if files, _ := installDesktopEntry(other); len(files) != 0 {
		t.Fatal(files)
	}
	// La prima copia sparisce: la voce passa alla nuova.
	os.Remove(exe)
	if files, _ := installDesktopEntry(other); len(files) == 0 {
		t.Fatal("voce non aggiornata")
	}
	b, _ = os.ReadFile(entry)
	if got, _ := generatedExec(b); got != other {
		t.Fatal(got)
	}
	// Installato il pacchetto: la voce generata si toglie.
	os.MkdirAll(filepath.Join(sys, "applications"), 0o755)
	os.WriteFile(filepath.Join(sys, "applications", desktopID), []byte("[Desktop Entry]\n"), 0o644)
	installDesktopEntry(other)
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Fatal("voce generata non rimossa")
	}
	if _, err := os.Stat(filepath.Join(home, "icons", "hicolor", "48x48", "apps", "pipenode.png")); !os.IsNotExist(err) {
		t.Fatal("icona generata non rimossa")
	}
	// Una voce scritta dall'utente non si tocca mai.
	os.Remove(filepath.Join(sys, "applications", desktopID))
	os.MkdirAll(filepath.Dir(entry), 0o755)
	os.WriteFile(entry, []byte("[Desktop Entry]\nExec=/opt/pipenode\n"), 0o644)
	if files, _ := installDesktopEntry(other); len(files) != 0 {
		t.Fatal(files)
	}
	// Disattivabile.
	os.Remove(entry)
	t.Setenv("PNS_NO_DESKTOP_ENTRY", "1")
	if files, _ := installDesktopEntry(other); len(files) != 0 {
		t.Fatal(files)
	}
}
