//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func TestGUIRunAs(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	// impostazioni della pipeline: utente di default, segnaposto = utente attuale
	a.selectNone()
	a.renderInspector()
	user := findIn(a.inspector, func(o fyne.CanvasObject) bool {
		e, ok := o.(*widget.Entry)
		return ok && strings.HasPrefix(e.PlaceHolder, engine.CurrentUser()+" ")
	})
	if user == nil {
		t.Fatal("utente di default del progetto assente")
	}
	user.(*widget.Entry).SetText("svc")
	if a.p.Settings.RunAs == nil || a.p.Settings.RunAs.User != "svc" {
		t.Fatalf("%+v", a.p.Settings.RunAs)
	}
	bad := map[string]bool{}
	checkOverflow(t, a, "", bad)
	user.(*widget.Entry).SetText("")
	if a.p.Settings.RunAs != nil {
		t.Error("impostazione vuota non rimossa")
	}
	// nodo: utente specifico
	a.addNode(engine.TypeCommand)
	n := a.selectedNode()
	check := findIn(a.inspector, func(o fyne.CanvasObject) bool {
		c, ok := o.(*ttwidget.Check)
		return ok && c.Text == i18n.T("gui.runas.node")
	})
	if check == nil {
		t.Fatal("opzione dell'utente del nodo assente")
	}
	test.Tap(check.(*ttwidget.Check))
	if n.RunAs == nil {
		t.Fatal("opzione non attivata")
	}
	n.RunAs.User = "root"
	if engine.CurrentUser() == "root" {
		n.RunAs.User = "pns-altro"
	}
	a.renderInspector()
	checkOverflow(t, a, "", bad)
	if len(bad) > 0 {
		t.Errorf("testi oltre i bordi: %v", bad)
	}
	a.inspector.ScrollToOffset(fyne.NewPos(0, 900))
	snap(t, a, "gui-runas.png")
	check = findIn(a.inspector, func(o fyne.CanvasObject) bool {
		c, ok := o.(*ttwidget.Check)
		return ok && c.Text == i18n.T("gui.runas.node")
	})
	test.Tap(check.(*ttwidget.Check))
	if n.RunAs != nil {
		t.Fatal("opzione non disattivata")
	}
}
