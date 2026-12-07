//go:build !nogui

package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/guidocauli/pipenode-studio/engine"
)

type desktopMouse = desktop.MouseEvent

func newMouse(p fyne.Position) *desktop.MouseEvent {
	return &desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: p}, Button: desktop.MouseButtonPrimary}
}

// I test usano una cache su disco temporanea, non quella dell'utente.
func TestMain(m *testing.M) {
	i18n.SetLang(i18n.Italian) // i test confrontano i messaggi in italiano
	dir, _ := os.MkdirTemp("", "pipenode-guitest-")
	os.Setenv("XDG_CACHE_HOME", dir)
	// Configurazione e libreria dei moduli temporanee, con un modulo di prova.
	os.Setenv("XDG_CONFIG_HOME", dir+"/config")
	os.Setenv("PNS_MODULES", dir+"/modules")
	seedModules(dir)
	// Galaxy: nessuna richiesta di rete, elenco dei server temporaneo.
	os.Setenv("PNS_GALAXY_OFFLINE", "1")
	os.Setenv("PNS_GALAXY_SERVERS", dir+"/galaxy-servers.json")
	os.Setenv("PNS_EXAMPLES", dir+"/examples")
	// I lavori in background che aggiornano l'interfaccia girano in modo sincrono:
	// il driver di test esegue fyne.Do sul goroutine chiamante.
	syncUI = true
	code := m.Run()
	engine.CleanupSpool()
	os.RemoveAll(dir)
	os.Exit(code)
}

// testModule è una pipeline con parametri tipizzati, pubblicata in due
// versioni nella libreria dei moduli dei test.
const testModule = `pipenode: 1
name: grep + head
description: grep {var:pattern} | head -n {var:n}
vars:
  - name: pattern
    value: "a"
    desc: testo da cercare
    required: true
  - name: n
    type: int
    value: "2"
    min: 1
    max: 50
  - name: upper
    type: bool
    value: "false"
  - name: mode
    type: choice
    choices: [fast, full]
    value: fast
nodes:
  - id: in
    type: input
    source: text
    text: "alfa\nbeta\ngamma\n"
  - id: g
    type: command
    program: grep
    args: ["{var:pattern}"]
  - id: h
    type: command
    program: head
    args: ["-n", "{var:n}"]
edges:
  - {from: in.out, to: g.in}
  - {from: g.out, to: h.in}
`

func seedModules(dir string) {
	src := filepath.Join(dir, "src")
	os.MkdirAll(src, 0o755)
	f := filepath.Join(src, "filtro.pipe.yaml")
	os.WriteFile(f, []byte(testModule), 0o644)
	engine.PublishModule(f, dir+"/modules", "filtro", "1.0.0")
	engine.PublishModule(f, dir+"/modules", "filtro", "1.1.0")
}
