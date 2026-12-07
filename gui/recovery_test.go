//go:build !nogui

package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/engine"
)

func TestGUIRecoveryList(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	disk := filepath.Join(dir, "disco.pipe.yaml")
	os.WriteFile(disk, []byte("pipenode: 1\nname: su disco\nnodes: []\n"), 0o644)
	os.MkdirAll(recoveryDir(), 0o700)
	write := func(name, path string, saved time.Time, title string) {
		os.WriteFile(filepath.Join(recoveryDir(), name+".pipe.yaml"), []byte("pipenode: 1\nname: "+title+"\nnodes: []\n"), 0o600)
		m, _ := yaml.Marshal(recoveryMeta{Path: path, Dir: dir, Saved: saved})
		os.WriteFile(filepath.Join(recoveryDir(), name+".meta"), m, 0o600)
	}
	write("aaaa", disk, time.Now().Add(-time.Hour), "recuperata") // il file su disco è più recente
	write("bbbb", "", time.Now().Add(-2*time.Hour), "mai salvata")
	t.Cleanup(func() {
		for _, r := range recoverables() {
			r.discard()
		}
	})
	rs := recoverables()
	if len(rs) != 2 || rs[0].meta.Path != disk || !rs[0].newerDisk || rs[1].newerDisk {
		t.Fatalf("copie: %+v", rs)
	}
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	if !a.offerRecovery() {
		t.Fatal("recupero non proposto")
	}
	snap(t, a, "gui-recovery.png")
	var cmp *widget.Button
	for _, ov := range a.win.Canvas().Overlays().List() {
		walk(ov, func(o fyne.CanvasObject) {
			if b, ok := o.(*widget.Button); ok && b.Text == "Recupera e confronta" {
				cmp = b
			}
		})
	}
	if cmp == nil {
		t.Fatal("pulsante di confronto mancante")
	}
	test.Tap(cmp)
	if a.p.Name != "recuperata" || a.path != disk || !a.dirty || a.trusted {
		t.Fatalf("pipeline recuperata: %q %q dirty %v trusted %v", a.p.Name, a.path, a.dirty, a.trusted)
	}
	// il confronto con il file su disco è aperto e l'altra copia resta
	if len(a.win.Canvas().Overlays().List()) == 0 {
		t.Error("confronto non mostrato")
	}
	if rs := recoverables(); len(rs) != 1 || rs[0].meta.Path != "" {
		t.Errorf("copie rimaste: %+v", rs)
	}
	_ = engine.StOK
}
