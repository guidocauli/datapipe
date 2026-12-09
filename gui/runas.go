//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Esegui come: utente di default del progetto (impostazioni della pipeline)
// e utente di un singolo nodo, con il metodo e le opzioni per ciascun
// sistema operativo. Le password le chiede il sistema, mai PipeNode Studio.
package gui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// runAsFields aggiunge utente e metodi per sistema; inherit è il testo
// della scelta vuota (metodo del progetto o predefinito).
func (a *App) runAsFields(box *fyne.Container, ra *engine.RunAs, userPH string, inherit func(sys string) string, changed func()) {
	box.Add(field(i18n.T("gui.runas.user"), entry(ra.User, userPH, false, func(s string) {
		ra.User = strings.TrimSpace(s)
		changed()
	}), i18n.T("gui.runas.user_help")))
	host := engine.HostOS()
	for _, sys := range engine.RunAsSystems {
		sys := sys
		m := ra.For(sys)
		opts := []opt{{"", inherit(sys)}}
		for _, meth := range engine.RunAsMethods[sys] {
			opts = append(opts, opt{meth, meth})
		}
		name := i18n.T("eng.runas.os." + sys)
		if sys == host {
			name += i18n.T("gui.runas.this_os")
		}
		method := choice(opts, m.Method, func(v string) {
			cur := ra.For(sys)
			cur.Method = v
			ra.Set(sys, cur)
			changed()
		})
		flags := entry(strings.Join(m.Flags, " "), "", true, func(s string) {
			cur := ra.For(sys)
			cur.Flags = strings.Fields(s)
			ra.Set(sys, cur)
			changed()
		})
		box.Add(row(field(name, method, i18n.T("gui.runas.methods_help")),
			field(i18n.T("gui.runas.flags"), flags, i18n.T("gui.runas.flags_help"))))
	}
}

// projectRunAs: utente di default dei programmi della pipeline.
func (a *App) projectRunAs(box *fyne.Container) {
	set := a.p.Settings
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.runas.section")))
	ra := set.RunAs
	if ra == nil {
		ra = &engine.RunAs{}
	}
	changed := func() {
		if ra.User == "" && emptyMethods(ra) {
			set.RunAs = nil
		} else {
			set.RunAs = ra
		}
		a.onEdit(true)
	}
	a.runAsFields(box, ra, fmt.Sprintf(i18n.T("gui.runas.current"), engine.CurrentUser()),
		func(sys string) string {
			return fmt.Sprintf(i18n.T("gui.runas.default_method"), engine.DefaultMethod(sys))
		}, changed)
	box.Add(help(i18n.T("gui.runas.project_help")))
}

func emptyMethods(ra *engine.RunAs) bool {
	for _, sys := range engine.RunAsSystems {
		if m := ra.For(sys); m.Method != "" || len(m.Flags) > 0 {
			return false
		}
	}
	return true
}

// nodeRunAs: utente specifico del nodo (vuoto: quello del progetto).
func (a *App) nodeRunAs(box *fyne.Container, n *engine.Node) {
	if !n.RunsProgram() {
		return
	}
	box.Add(sectionLabel(i18n.T("gui.runas.section")))
	if e := a.p.EffectiveRunAs(n); e != nil {
		box.Add(help(fmt.Sprintf(i18n.T("gui.runas.effective"), e.User, e.For(engine.HostOS()).Method)))
	}
	on := tipCheck(i18n.T("gui.runas.node"), i18n.T("gui.runas.node_help"), nil)
	on.SetChecked(n.RunAs != nil)
	on.OnChanged = func(v bool) {
		if v == (n.RunAs != nil) {
			return
		}
		if v {
			n.RunAs = &engine.RunAs{}
		} else {
			n.RunAs = nil
		}
		a.renderInspector()
		a.onEdit(true)
	}
	box.Add(withInfo(on, i18n.T("gui.runas.node_help")))
	if n.RunAs == nil {
		return
	}
	proj := &engine.RunAs{}
	if a.p.Settings != nil && a.p.Settings.RunAs != nil {
		proj = a.p.Settings.RunAs
	}
	userPH := proj.User
	if userPH == "" {
		userPH = engine.CurrentUser()
	}
	a.runAsFields(box, n.RunAs, userPH, func(sys string) string {
		m := proj.For(sys).Method
		if m == "" {
			m = engine.DefaultMethod(sys)
		}
		return fmt.Sprintf(i18n.T("gui.runas.project_method"), m)
	}, func() { a.onEdit(true) })
	if e := a.p.SwitchesUser(n); e != nil {
		if err := engine.RunAsCheck(n, e, engine.HostOS()); err != nil {
			w := widget.NewLabel(err.Error())
			w.Importance = widget.DangerImportance
			w.Wrapping = fyne.TextWrapWord
			box.Add(w)
		}
	}
}
