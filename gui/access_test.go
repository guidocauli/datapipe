//go:build !nogui

package gui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

func TestGUIKeyboardAndConnect(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	a.selectNone()
	// Pagina giù seleziona i nodi in ordine di lettura
	a.graph.TypedKey(&fyne.KeyEvent{Name: fyne.KeyPageDown})
	first := a.nodesInReadingOrder()[0]
	if n := a.selectedNode(); n == nil || n.ID != first.ID {
		t.Fatalf("primo nodo: %v", n)
	}
	a.graph.TypedKey(&fyne.KeyEvent{Name: fyne.KeyPageDown})
	if n := a.selectedNode(); n == nil || n.ID != a.nodesInReadingOrder()[1].ID {
		t.Fatal("nodo successivo")
	}
	a.graph.TypedKey(&fyne.KeyEvent{Name: fyne.KeyPageUp})
	n := a.selectedNode()
	x, y := n.Pos[0], n.Pos[1]
	a.graph.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	a.graph.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if n.Pos[0] != x+10 || n.Pos[1] != y+10 || !a.dirty {
		t.Fatalf("spostamento: %v", n.Pos)
	}
	k := a.graph.k
	a.graph.TypedRune('+')
	if a.graph.k <= k {
		t.Error("zoom da tastiera")
	}
	// collegamento dall'ispettore
	src := a.p.NodeByID("n1")
	a.p.Nodes = append(a.p.Nodes, &engine.Node{ID: "nuovo", Type: engine.TypeCommand, Program: "cat", Pos: [2]float64{900, 900}})
	edges := len(a.p.Edges)
	c := a.connectField(src)
	var sel *widget.Select
	walk(c, func(o fyne.CanvasObject) {
		if s, ok := o.(*widget.Select); ok {
			sel = s
		}
	})
	if sel == nil {
		t.Fatal("campo Collega a mancante")
	}
	idx := -1
	want := nodeTitle(a.p.NodeByID("nuovo"))
	for i, o := range sel.Options {
		if strings.Contains(o, want) {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("opzioni: %v", sel.Options)
	}
	sel.SetSelectedIndex(idx)
	if len(a.p.Edges) != edges+1 {
		t.Fatalf("arco non aggiunto: %d", len(a.p.Edges))
	}
}

func TestThemeScale(t *testing.T) {
	if (darkTheme{scale: 1.5}).Size(theme.SizeNameText) != 1.5*(darkTheme{}).Size(theme.SizeNameText) {
		t.Error("scala del tema")
	}
}
