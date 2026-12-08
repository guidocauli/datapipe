//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func TestGUIElevate(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.addNode(engine.TypeCommand)
	n := a.selectedNode()
	check := findIn(a.inspector, func(o fyne.CanvasObject) bool {
		c, ok := o.(*ttwidget.Check)
		return ok && c.Text == i18n.T("gui.elevate.enable")
	})
	if check == nil {
		t.Fatal("opzione dei privilegi elevati assente")
	}
	test.Tap(check.(*ttwidget.Check))
	if n.Elevate == nil || n.Elevate.Linux.Method != "pkexec" || n.Elevate.Windows.Method != "gsudo" {
		t.Fatalf("valori proposti: %+v", n.Elevate)
	}
	if !strings.Contains(summary(n), ": ") {
		t.Error("riepilogo senza metodo")
	}
	bad := map[string]bool{}
	checkOverflow(t, a, "", bad)
	if len(bad) > 0 {
		t.Errorf("testi oltre i bordi: %v", bad)
	}
	a.inspector.ScrollToOffset(fyne.NewPos(0, 900))
	snap(t, a, "gui-elevate.png")
	check = findIn(a.inspector, func(o fyne.CanvasObject) bool {
		c, ok := o.(*ttwidget.Check)
		return ok && c.Text == i18n.T("gui.elevate.enable")
	})
	test.Tap(check.(*ttwidget.Check))
	if n.Elevate != nil {
		t.Fatal("opzione non disattivata")
	}
}
