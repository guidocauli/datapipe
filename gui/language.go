//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Lingua dell'interfaccia: automatica (dal sistema), italiano o inglese.
package gui

import (
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/i18n"
)

const prefLang = "lingua"

// applyLangPref applica la lingua scelta nelle preferenze (vuota = sistema).
// PNS_LANG, se impostata, ha la precedenza.
func applyLangPref(fa fyne.App) {
	if i18n.Normalize(envLang()) != "" {
		return
	}
	if l := fa.Preferences().String(prefLang); l != "" {
		i18n.SetLang(l)
	}
}

func (a *App) languageSetting(box *fyne.Container) {
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.lang.section")))
	opts := []opt{{"", i18n.T("gui.lang.auto")}, {i18n.Italian, "Italiano"}, {i18n.English, "English"}}
	cur := a.app.Preferences().String(prefLang)
	sel := choice(opts, cur, func(v string) {
		if v == a.app.Preferences().String(prefLang) {
			return
		}
		a.app.Preferences().SetString(prefLang, v)
		next := i18n.Normalize(v)
		if next == "" {
			next = i18n.Detect()
		}
		dialog.ShowInformation(i18n.In(next, "gui.lang.title"), i18n.In(next, "gui.lang.restart"), a.win)
	})
	note := ""
	if i18n.Normalize(envLang()) != "" {
		note = i18n.T("gui.lang.env_forced")
		sel.Disable()
	}
	box.Add(field(i18n.T("gui.lang.label"), sel, note))
}

func envLang() string { return os.Getenv("PNS_LANG") }
