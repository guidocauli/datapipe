//go:build !nogui

package gui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/pipenode-studio/engine"
)

func TestGUITutorial(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.startTutorial()
	if !a.tutorialActive() || len(a.p.Nodes) != 0 || a.tut.next.Disabled() {
		t.Fatal("inizio del tutorial")
	}
	expect := func(key string, done bool) {
		t.Helper()
		if s := tutSteps()[a.tut.step]; s.key != key {
			t.Fatalf("passo %q, atteso %q", s.key, key)
		}
		a.tutorialCheck()
		if a.tut.next.Disabled() == done {
			t.Fatalf("%s: completato %v", key, !a.tut.next.Disabled())
		}
	}
	next := func() { t.Helper(); test.Tap(a.tut.next) }
	next()
	expect("input", false)
	if !a.frames[zPalette].Visible() || a.frames[zInspector].Visible() {
		t.Error("cornice della palette")
	}
	snap(t, a, "gui-tutorial.png")
	a.addNode(engine.TypeInput)
	expect("input", true)
	next()
	in := firstNode(a, engine.TypeInput)
	in.Source, in.Text = engine.SourceText, "ERROR disco\nINFO avvio\nERROR rete\n"
	a.onEdit(true)
	expect("text", true)
	next()
	a.selectNode(in.ID)
	a.addNode(engine.TypeCommand)
	expect("command", true)
	next()
	c := firstNode(a, engine.TypeCommand)
	c.Program, c.Args = "grep", []string{"ERROR"}
	a.onEdit(true)
	expect("grep", true)
	next()
	a.run(engine.ModeSample)
	waitRun(t, a)
	expect("preview", true)
	next()
	expect("variable", false)
	a.p.Vars = append(a.p.Vars, engine.Var{Name: "pattern", Value: "ERROR"})
	c.Args = []string{"{var:pattern}"}
	expect("variable", true)
	next()
	a.run(engine.ModeFull)
	waitRun(t, a)
	expect("run", true)
	next()
	a.saveTo(filepath.Join(t.TempDir(), "tutorial.pipe.yaml"))
	expect("save", true)
	next()
	expect("end", true)
	next()
	if a.tutorialActive() || a.frames[zSave].Visible() {
		t.Error("tutorial non chiuso")
	}
}
