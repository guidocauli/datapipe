//go:build !nogui

// PipeNode Studio — Guido Cauli
package gui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func menuLabels(items []*fyne.MenuItem) map[string]*fyne.MenuItem {
	m := map[string]*fyne.MenuItem{}
	for _, it := range items {
		m[it.Label] = it
	}
	return m
}

func TestGUINodeMenu(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.addNode(engine.TypeInput)
	in := a.selectedNode()
	in.Text = "nome,valore\na,1\nb,2\n"
	a.addNode(engine.TypeCommand)
	c1 := a.selectedNode()
	c1.Program, c1.Args = "sort", nil
	a.addNode(engine.TypeCommand)
	c2 := a.selectedNode()
	c2.Program, c2.Args = "cat", nil
	a.p.Edges = []engine.Edge{{From: in.ID + ".out", To: c2.ID + ".in"}}
	a.run(engine.ModeSample)
	waitRun(t, a)

	// voci del menu: senza appunti Incolla è disattivato, Esporta attivo
	a.app.Clipboard().SetContent("")
	m := menuLabels(a.nodeMenuItems(c2.ID))
	for _, k := range []string{"gui.menu.cut", "gui.menu.copy", "gui.menu.paste", "gui.ctx.paste_over", "gui.menu.duplicate", "gui.menu.delete", "gui.ctx.header", "gui.ctx.export"} {
		if m[i18n.T(k)] == nil {
			t.Fatalf("voce %s assente", k)
		}
	}
	if !m[i18n.T("gui.menu.paste")].Disabled || !m[i18n.T("gui.ctx.paste_over")].Disabled || m[i18n.T("gui.ctx.export")].Disabled {
		t.Error("stato delle voci")
	}
	if len(m[i18n.T("gui.ctx.export")].ChildMenu.Items) != len(engine.TableFormats) {
		t.Error("formati di esportazione")
	}

	// copia c1, incolla sovrascrivendo c2 (stesso tipo): restano id, posizione e collegamento
	a.selectNode(c1.ID)
	a.copySelection()
	m = menuLabels(a.nodeMenuItems(c2.ID))
	if m[i18n.T("gui.ctx.paste_over")].Disabled {
		t.Fatal("Incolla sovrascrivendo disattivato per un nodo dello stesso tipo")
	}
	if !menuLabels(a.nodeMenuItems(in.ID))[i18n.T("gui.ctx.paste_over")].Disabled {
		t.Error("Incolla sovrascrivendo attivo per un tipo diverso")
	}
	pos := c2.Pos
	a.pasteOver(c2.ID)
	if a.win.Canvas().Overlays().Top() == nil {
		t.Fatal("manca la conferma della sovrascrittura")
	}
	a.closeModals()
	a.overwriteNode(c2.ID, a.clipboardFragment().Nodes[0])
	n2 := a.p.NodeByID(c2.ID)
	if n2.Program != "sort" || n2.Pos != pos || len(a.p.Edges) != 1 {
		t.Fatalf("sovrascrittura: %+v %v", n2, a.p.Edges)
	}

	// taglia e incolla nel punto indicato
	k := len(a.p.Nodes)
	a.selectNode(c1.ID)
	a.cutSelection()
	if len(a.p.Nodes) != k-1 || a.p.NodeByID(c1.ID) != nil {
		t.Fatal("Taglia")
	}
	a.pasteAt(500, 300)
	if len(a.p.Nodes) != k {
		t.Fatal("Incolla")
	}
	last := a.p.Nodes[len(a.p.Nodes)-1]
	if last.Pos != [2]float64{500, 300} {
		t.Errorf("posizione incollata %v", last.Pos)
	}

	// menu sul canvas (clic destro): si apre un menu a comparsa
	a.graph.TappedSecondary(&fyne.PointEvent{Position: fyne.NewPos(5, 5), AbsolutePosition: fyne.NewPos(5, 5)})
	if a.win.Canvas().Overlays().Top() == nil {
		t.Error("menu contestuale del canvas assente")
	}
	a.win.Canvas().Overlays().Remove(a.win.Canvas().Overlays().Top())

	// vista a tabella: intestazione sì/no
	a.selectNode(in.ID)
	a.run(engine.ModeSample)
	waitRun(t, a)
	a.pv.tab = "out"
	a.pv.update()
	if findIn(a.pv.extra, func(o fyne.CanvasObject) bool { _, ok := o.(*widget.Table); return ok }) == nil {
		t.Fatal("vista a tabella assente")
	}
	check := findIn(a.pv.extra, func(o fyne.CanvasObject) bool {
		c, ok := o.(*widget.Check)
		return ok && c.Text == i18n.T("gui.ctx.header")
	})
	if check == nil || !check.(*widget.Check).Checked {
		t.Fatal("scelta dell'intestazione assente")
	}
	check.(*widget.Check).SetChecked(false)
	if !in.NoHeader {
		t.Fatal("intestazione non disattivata")
	}
	snap(t, a, "gui-table-noheader.png")
	// esportazione: si apre la finestra di salvataggio
	a.exportResult(in.ID, "xlsx")
	if a.win.Canvas().Overlays().Top() == nil {
		t.Error("finestra di salvataggio assente")
	}
	a.closeModals()
}
