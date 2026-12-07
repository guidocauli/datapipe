//go:build !nogui

package gui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

const modMain = `pipenode: 1
name: Principale
nodes:
  - id: in
    type: input
    source: text
    text: "pasta\nbanana\nkiwi\nalga\nmango\n"
    pos: [0, 0]
  - id: s
    type: subpipeline
    pipeline: "module:filtro@^1.0"
    set_vars: {pattern: "a", n: "3"}
    pos: [300, 0]
edges:
  - {from: in.out, to: s.in}
`

func TestGUIModulesDiffGit(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "main.pipe.yaml")
	os.WriteFile(path, []byte(modMain), 0o644)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	p, err := engine.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	a.load(p, path)
	a.trusted = true

	// il modulo risolto è l'ultima versione compatibile
	n := a.p.NodeByID("s")
	sp, sub, desc, err := a.subTarget(n)
	if err != nil || sub == nil || !strings.Contains(sp, filepath.Join("filtro", "1.1.0")) || !strings.Contains(desc, "1.1.0") {
		t.Fatalf("subTarget: %q %q %v", sp, desc, err)
	}
	// i moduli compaiono tra i modelli
	var labels []string
	texts(a.tplBox, &labels)
	if !strings.Contains(strings.Join(labels, "|"), "filtro 1.1.0") {
		t.Fatalf("modulo non tra i modelli: %v", labels)
	}
	// ispettore del nodo: un campo per ogni parametro, con il default come segnaposto
	a.selectNode("s")
	a.renderInspector()
	snap(t, a, "gui-module-inspector.png")
	var ph []string
	collectEntries(a.inspector.Content, &ph)
	joined := strings.Join(ph, "|")
	if !strings.Contains(joined, "3") {
		t.Fatalf("parametri non mostrati: %v", ph)
	}
	// run completo con il modulo
	a.run(engine.ModeFull)
	waitRun(t, a)
	if got := string(a.outcomes["s"].Outputs["out"].Data); got != "pasta\nbanana\nalga\n" {
		t.Fatalf("uscita del modulo: %q (%s)", got, a.results["s"].Message)
	}
	// un valore del tipo sbagliato ferma il nodo
	n.SetVars["n"] = "tre"
	a.run(engine.ModeFull)
	waitRun(t, a)
	if a.results["s"].Status != engine.StError || !strings.Contains(a.results["s"].Message, "tre") {
		t.Fatalf("tipo non controllato: %+v", a.results["s"])
	}
	n.SetVars["n"] = "3"

	// variabile tipizzata della pipeline: scelta nel pannello
	a.p.Vars = append(a.p.Vars, engine.Var{Name: "modo", Type: engine.VarChoice, Choices: []string{"a", "b"}, Value: "a"})
	a.renderVars()
	found := false
	walk(a.varsBox, func(o fyne.CanvasObject) {
		if s, ok := o.(*widget.Select); ok && len(s.Options) == 2 && s.Selected == "a" {
			found = true
			s.SetSelected("b")
		}
	})
	if !found || a.p.Vars[0].Value != "b" {
		t.Fatalf("variabile choice: %+v", a.p.Vars)
	}
	a.selectNone()
	a.renderInspector()
	snap(t, a, "gui-pipeline-inspector.png")

	// confronto con la versione salvata: nodo aggiunto evidenziato
	a.placeNode(&engine.Node{Type: engine.TypeCommand, Label: "Ordina", Program: "sort"})
	added := a.p.Nodes[len(a.p.Nodes)-1].ID
	old, _ := engine.Load(path)
	a.showDiff(old, "salvata")
	d := engine.DiffPipelines(old, a.p)
	a.diffMarks = d.NodeKinds()
	if a.diffMarks[added] != engine.DiffAdded {
		t.Fatalf("diff: %+v", a.diffMarks)
	}
	a.graph.Refresh()
	snap(t, a, "gui-diff.png")
	for _, ov := range a.win.Canvas().Overlays().List() {
		a.win.Canvas().Overlays().Remove(ov)
	}
	a.graph.Refresh()
	snap(t, a, "gui-diff-marks.png")
	a.onEdit(false)
	if a.diffMarks != nil {
		t.Fatal("evidenziazione non tolta dalla modifica")
	}

	// git: commit dal file salvato, storia, ripristino
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git non disponibile")
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "t@example.org"}, {"config", "user.name", "Test"}} {
		if b, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, b)
		}
	}
	a.saveTo(path)
	if _, err := engine.GitCommitFile(path, "prima"); err != nil {
		t.Fatal(err)
	}
	a.p.Name = "Principale 2"
	a.saveTo(path)
	if _, err := engine.GitCommitFile(path, "seconda"); err != nil {
		t.Fatal(err)
	}
	cs, err := engine.GitLog(path, 10)
	if err != nil || len(cs) != 2 || cs[0].Subject != "seconda" {
		t.Fatalf("log: %+v %v", cs, err)
	}
	a.gitDialog()
	snap(t, a, "gui-git.png")
	for _, ov := range a.win.Canvas().Overlays().List() {
		a.win.Canvas().Overlays().Remove(ov)
	}
	prev, err := engine.GitLoad(path, cs[1].Hash)
	if err != nil || prev.Name != "Principale" {
		t.Fatalf("revisione: %v %v", prev, err)
	}
}

// walk visita gli oggetti di un contenitore.
func walk(o fyne.CanvasObject, f func(fyne.CanvasObject)) {
	f(o)
	switch c := o.(type) {
	case *fyne.Container:
		for _, x := range c.Objects {
			walk(x, f)
		}
	case fyne.Widget:
		r := test.WidgetRenderer(c)
		if r != nil {
			for _, x := range r.Objects() {
				walk(x, f)
			}
		}
	}
}
