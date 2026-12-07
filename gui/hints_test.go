//go:build !nogui

package gui

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

func TestGUIHints(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "h.pipe.yaml")
	os.WriteFile(path, []byte("pipenode: 1\nname: h\nnodes:\n  - {id: in, type: input, source: text, text: \"alfa\\n\", pos: [0, 0]}\n  - {id: g, type: command, program: grep, args: [zeta], pos: [300, 0]}\nedges:\n  - [in.out, g.in]\n"), 0o644)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	p, _ := engine.Load(path)
	a.load(p, path)
	a.trusted = true
	a.run(engine.ModeFull)
	waitRun(t, a)
	a.selectNode("g")
	a.pv.update()
	snap(t, a, "gui-hints.png")
	var fix *widget.Button
	walk(a.pv.hints, func(o fyne.CanvasObject) {
		if b, ok := o.(*widget.Button); ok && b.Importance == widget.HighImportance {
			fix = b
		}
	})
	if fix == nil {
		t.Fatal("nessuna correzione proposta")
	}
	test.Tap(fix)
	if n := a.p.NodeByID("g"); len(n.OkCodes) != 2 || !a.dirty {
		t.Fatalf("correzione non applicata: %v", n.OkCodes)
	}
	a.run(engine.ModeFull)
	waitRun(t, a)
	if a.results["g"].Status != engine.StOK {
		t.Fatalf("dopo la correzione: %+v", a.results["g"])
	}
	a.pv.update()
	if len(a.pv.hints.Objects) != 0 {
		t.Error("spiegazione rimasta dopo la correzione")
	}
}
