//go:build !nogui

package gui

import (
	"github.com/guidocauli/datapipe/i18n"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/guidocauli/datapipe/engine"
)

type desktopMouse = desktop.MouseEvent

func newMouse(p fyne.Position) *desktop.MouseEvent {
	return &desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: p}, Button: desktop.MouseButtonPrimary}
}

// I test usano una cache su disco temporanea, non quella dell'utente.
func TestMain(m *testing.M) {
	i18n.SetLang(i18n.Italian) // i test confrontano i messaggi in italiano
	dir, _ := os.MkdirTemp("", "datapipe-guitest-")
	os.Setenv("XDG_CACHE_HOME", dir)
	// Galaxy: nessuna richiesta di rete, elenco dei server temporaneo.
	os.Setenv("DATAPIPE_GALAXY_OFFLINE", "1")
	os.Setenv("DATAPIPE_GALAXY_SERVERS", dir+"/galaxy-servers.json")
	// I lavori in background che aggiornano l'interfaccia girano in modo sincrono:
	// il driver di test esegue fyne.Do sul goroutine chiamante.
	syncUI = true
	code := m.Run()
	engine.CleanupSpool()
	os.RemoveAll(dir)
	os.Exit(code)
}
