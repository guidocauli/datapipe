//go:build !nogui

// PipeNode Studio — Guido Cauli

package gui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func inspectorText(a *App) string {
	var b strings.Builder
	findIn(a.inspector.Content, func(o fyne.CanvasObject) bool {
		switch w := o.(type) {
		case *widget.Label:
			b.WriteString(w.Text + "\n")
		case *widget.RichText:
			b.WriteString(w.String() + "\n")
		case *widget.Button:
			b.WriteString(w.Text + "\n")
		case *canvas.Text:
			b.WriteString(w.Text + "\n")
		}
		return false
	})
	return b.String()
}

// Più nodi dello stesso tipo: i campi comuni si modificano insieme.
func TestGUIMultiEditSameType(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.p.Nodes, a.p.Edges = nil, nil
	a.p.Nodes = []*engine.Node{
		{ID: "c1", Type: engine.TypeCommand, Program: "grep", Timeout: 3, Env: map[string]string{"A": "1"}},
		{ID: "c2", Type: engine.TypeCommand, Program: "sort", Timeout: 3, Env: map[string]string{"A": "1"}},
	}
	a.recordUndo()
	a.selectMany([]string{"c1", "c2"})
	m := a.mproxy
	if m == nil || !m.same {
		t.Fatal("delegato assente")
	}
	if strings.Join(m.differ, ",") != "program" || m.n.Program != "" || m.n.Timeout != 3 {
		t.Fatalf("valori diversi: %v %+v", m.differ, m.n)
	}
	if !strings.Contains(inspectorText(a), "program") {
		t.Error("campi diversi non indicati")
	}
	// modifica dal campo dell'ispettore
	var tout *widget.Entry
	findIn(a.inspector.Content, func(o fyne.CanvasObject) bool {
		if e, ok := o.(*widget.Entry); ok && e.Text == "3" {
			tout = e
			return true
		}
		return false
	})
	if tout == nil {
		t.Fatal("campo timeout assente")
	}
	tout.SetText("7")
	m.n.Env["B"] = "2"
	a.onEdit(false)
	for _, id := range []string{"c1", "c2"} {
		n := a.p.NodeByID(id)
		if n.Timeout != 7 || n.Env["B"] != "2" {
			t.Fatalf("%s non aggiornato: %+v", id, n)
		}
	}
	if a.p.NodeByID("c1").Program != "grep" || a.p.NodeByID("c2").Program != "sort" {
		t.Fatal("campo non modificato sovrascritto")
	}
	// mappe non condivise
	a.p.NodeByID("c1").Env["C"] = "x"
	if _, ok := a.p.NodeByID("c2").Env["C"]; ok {
		t.Fatal("mappa condivisa tra i nodi")
	}
	// un solo passo di annullamento
	a.recordUndo()
	a.doUndo()
	for _, id := range []string{"c1", "c2"} {
		if a.p.NodeByID(id).Timeout != 3 {
			t.Fatalf("annullamento di %s", id)
		}
	}
	// dopo l'annullamento il delegato riparte dai nodi
	if a.mproxy != nil && a.mproxy.n.Timeout != 3 {
		t.Fatal("delegato non ricreato")
	}
}

// Tipi diversi: solo le opzioni comuni; senza opzioni comuni un avviso.
func TestGUIMultiEditMixed(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.p.Nodes, a.p.Edges = []*engine.Node{
		{ID: "c1", Type: engine.TypeCommand, Program: "grep", Retries: 1},
		{ID: "s1", Type: engine.TypeScript, Lang: "bash", Code: "cat", Retries: 2},
		{ID: "m1", Type: engine.TypeMerge},
	}, nil
	a.selectMany([]string{"c1", "s1"})
	m := a.mproxy
	if m == nil || m.same || strings.Join(m.differ, ",") != "retries" {
		t.Fatalf("delegato misto: %+v", m)
	}
	txt := inspectorText(a)
	if !strings.Contains(txt, strings.ToUpper(i18n.T("gui.sec.exec"))) || !strings.Contains(txt, strings.ToUpper(i18n.T("gui.retry.section"))) {
		t.Errorf("sezioni comuni assenti:\n%s", txt)
	}
	m.n.Retries = 4
	m.n.Program = "ignorato"
	a.onEdit(false)
	if a.p.NodeByID("c1").Retries != 4 || a.p.NodeByID("s1").Retries != 4 {
		t.Fatal("tentativi non applicati")
	}
	if a.p.NodeByID("s1").Program != "" {
		t.Fatal("campo non comune applicato a tipi diversi")
	}
	a.selectMany([]string{"c1", "m1"})
	if !strings.Contains(inspectorText(a), i18n.T("gui.multi.no_common")) {
		t.Error("avviso di opzioni non comuni assente")
	}
	// selezione singola: niente delegato
	a.selectNode("c1")
	if a.mproxy != nil {
		t.Error("delegato rimasto con la selezione singola")
	}
}
