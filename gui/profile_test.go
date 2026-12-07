//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/datapipe/engine"
)

// Ripresa dalla GUI: dopo un run completo fallito compare "Riprendi"; la
// ripresa non riesegue i nodi già riusciti e, finita bene, il pulsante sparisce.
func TestGUIResumeAndProfile(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.bg.Wait)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte("a\nb\n"), 0o644)
	src := `datapipe: 1
name: resume
vars:
  - {name: fail, value: "1"}
nodes:
  - {id: in, type: input, pos: [0, 0], path: data.txt}
  - id: slow
    type: script
    pos: [300, 0]
    lang: sh
    code: |
      echo x >> counter
      cat
  - id: bad
    type: script
    pos: [600, 0]
    lang: sh
    args: ["{var:fail}"]
    mem_limit: 512
    code: |
      [ "$1" = 1 ] && exit 3
      cat
edges:
  - [in.out, slow.in]
  - [slow.out, bad.in]
`
	path := filepath.Join(dir, "r.pipe.yaml")
	os.WriteFile(path, []byte(src), 0o644)
	p, err := engine.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	a.load(p, path)
	if a.resumeBtn.Visible() {
		t.Fatal("Riprendi visibile senza checkpoint")
	}
	a.run(engine.ModeFull)
	waitRun(t, a)
	if !a.resumeBtn.Visible() {
		t.Fatal("Riprendi non visibile dopo un run fallito")
	}
	a.p.Vars[0].Value = "0"
	a.resume = true
	a.run(engine.ModeFull)
	waitRun(t, a)
	if !a.results["slow"].Resumed || a.results["bad"].Status != engine.StOK {
		t.Fatalf("ripresa: slow %+v, bad %s", a.results["slow"], a.results["bad"].Status)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "counter")); string(b) != "x\n" {
		t.Errorf("slow rieseguito: %q", b)
	}
	if a.resumeBtn.Visible() {
		t.Error("Riprendi ancora visibile dopo un run riuscito")
	}
	if rows := a.currentProfile(); len(rows) != 3 {
		t.Errorf("profilo: %d righe", len(rows))
	}
	a.profileDialog()
	if len(a.win.Canvas().Overlays().List()) == 0 {
		t.Error("finestra del profilo non aperta")
	}
}
