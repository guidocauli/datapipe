//go:build !nogui

// PipeNode Studio — Guido Cauli
package gui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func TestGUIInspectorPane(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	p := &a.insp
	if p.holder.Objects[0] != p.split || p.split.Trailing != p.pane {
		t.Fatal("ispettore non agganciato all'avvio")
	}
	// F4: nasconde e mostra
	a.win.Canvas().(test.WindowlessCanvas).OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyF4}) // tasto F4
	if !p.hidden || p.holder.Objects[0] != p.center {
		t.Fatal("F4 non nasconde l'ispettore")
	}
	if a.menu.insp.Checked {
		t.Error("voce di menu non aggiornata")
	}
	a.toggleInspector()
	if p.hidden || p.holder.Objects[0] != p.split {
		t.Fatal("ispettore non riapparso")
	}
	// sganciato: finestra propria; chiuderla lo riaggancia
	a.toggleDetachInspector()
	if p.win == nil || p.holder.Objects[0] != p.center || p.split.Trailing == p.pane {
		t.Fatal("ispettore non sganciato")
	}
	if findIn(p.win.Content(), func(o fyne.CanvasObject) bool { return o == a.inspector }) == nil {
		t.Fatal("l'ispettore non è nella finestra")
	}
	a.selectNode("cmd1")
	if findIn(a.inspector.Content, func(o fyne.CanvasObject) bool {
		b, ok := o.(*widget.Button)
		return ok && b.Text == i18n.T("gui.sec.general")
	}) == nil {
		t.Error("ispettore sganciato non aggiornato")
	}
	p.detached = false
	a.applyInspector()
	if p.win != nil || p.split.Trailing != p.pane {
		t.Fatal("ispettore non riagganciato")
	}
	if fyne.CurrentApp().Preferences().Bool(prefInspDetached) {
		t.Error("preferenza non salvata")
	}
}

// Le sezioni dell'ispettore si aprono e si chiudono e lo stato si ricorda.
func TestGUIInspectorSections(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.addNode(engine.TypeCommand)
	header := func(title string) *widget.Button {
		o := findIn(a.inspector.Content, func(o fyne.CanvasObject) bool {
			b, ok := o.(*widget.Button)
			return ok && b.Text == strings.ToUpper(title)
		})
		if o == nil {
			t.Fatalf("sezione %q assente", title)
		}
		return o.(*widget.Button)
	}
	for _, k := range []string{"gui.sec.general", "gui.sec.exec", "gui.sec.io", "gui.cpu.section", "gui.retry.section", "gui.runas.section"} {
		header(i18n.T(k))
	}
	// di norma aperta solo la prima
	sectionBody := func(title string) fyne.CanvasObject {
		box := a.inspector.Content.(*fyne.Container).Objects[0].(*fyne.Container)
		for i, o := range box.Objects {
			if findIn(o, func(x fyne.CanvasObject) bool {
				b, ok := x.(*widget.Button)
				return ok && b.Text == strings.ToUpper(title)
			}) != nil {
				return box.Objects[i+1]
			}
		}
		t.Fatalf("corpo di %q assente", title)
		return nil
	}
	if !sectionBody(i18n.T("gui.sec.general")).Visible() || sectionBody(i18n.T("gui.sec.exec")).Visible() {
		t.Fatal("stato iniziale delle sezioni")
	}
	test.Tap(header(i18n.T("gui.sec.exec")))
	if !sectionBody(i18n.T("gui.sec.exec")).Visible() {
		t.Fatal("sezione non aperta")
	}
	// lo stato vale anche per gli altri nodi e si ricorda
	a.selectNode("cmd1")
	if !sectionBody(i18n.T("gui.sec.exec")).Visible() {
		t.Error("stato della sezione non ricordato")
	}
	a.secOpen = nil
	a.renderInspector()
	if !sectionBody(i18n.T("gui.sec.exec")).Visible() {
		t.Error("stato della sezione non salvato nelle preferenze")
	}
	snap(t, a, "gui-inspector-sections.png")
	// la pipeline (nessuna selezione) ha le sue sezioni
	a.selectNone()
	header(i18n.T("gui.sec.general"))
	header(i18n.T("gui.security.section"))
}
