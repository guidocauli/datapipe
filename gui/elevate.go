//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ispettore: esecuzione con privilegi elevati (Comando, Script, Per ogni,
// Ripeti), con metodo e opzioni per ciascun sistema operativo.
package gui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// canElevate: nodi che eseguono un programma (non una sotto-pipeline).
func canElevate(n *engine.Node) bool {
	if !n.CanRetry() {
		return false
	}
	return (n.Type != engine.TypeForEach && n.Type != engine.TypeRepeat) || n.Body != "pipeline"
}

func (a *App) elevateFields(box *fyne.Container, n *engine.Node) {
	if !canElevate(n) {
		return
	}
	box.Add(fieldLabel(i18n.T("gui.elevate.section")))
	on := tipCheck(i18n.T("gui.elevate.enable"), i18n.T("gui.elevate.enable_help"), nil)
	on.SetChecked(n.Elevate != nil)
	on.OnChanged = func(v bool) {
		if v == (n.Elevate != nil) {
			return
		}
		if v {
			n.Elevate = engine.DefaultElevate()
		} else {
			n.Elevate = nil
		}
		a.renderInspector()
		a.onEdit(false)
	}
	box.Add(withInfo(on, i18n.T("gui.elevate.enable_help")))
	e := n.Elevate
	if e == nil {
		return
	}
	host := engine.HostOS()
	for _, sys := range engine.ElevateSystems {
		sys := sys
		m := e.For(sys)
		opts := []opt{{"", i18n.T("gui.elevate.none")}}
		for _, meth := range engine.ElevateMethods[sys] {
			opts = append(opts, opt{meth, meth})
		}
		name := i18n.T("eng.elevate.os." + sys)
		if sys == host {
			name += i18n.T("gui.elevate.this_os")
		}
		method := choice(opts, m.Method, func(v string) {
			cur := e.For(sys)
			cur.Method = v
			e.Set(sys, cur)
			a.onEdit(false)
		})
		flags := entry(strings.Join(m.Flags, " "), "", true, func(s string) {
			cur := e.For(sys)
			cur.Flags = strings.Fields(s)
			e.Set(sys, cur)
			a.onEdit(false)
		})
		box.Add(row(field(name, method, i18n.T("gui.elevate.methods_help")),
			field(i18n.T("gui.elevate.flags"), flags, i18n.T("gui.elevate.flags_help"))))
	}
	box.Add(field(i18n.T("gui.elevate.user"), entry(e.User, "root", false, func(s string) {
		e.User = strings.TrimSpace(s)
		a.onEdit(false)
	}), i18n.T("gui.elevate.user_help")))
	if err := engine.ElevateCheck(n, host); err != nil {
		w := widget.NewLabel(err.Error())
		w.Importance = widget.DangerImportance
		w.Wrapping = fyne.TextWrapWord
		box.Add(w)
	}
}
