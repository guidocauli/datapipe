//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// v0.3: autocompletamento dei programmi dal PATH, impostazione streaming.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"os/exec"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

// programEntry è il campo Programma con i suggerimenti dal PATH e il percorso risolto.
func (a *App) programEntry(n *engine.Node, placeholder string) fyne.CanvasObject {
	info := widget.NewLabel("")
	info.Importance = widget.LowImportance
	info.Truncation = fyne.TextTruncateEllipsis
	se := widget.NewSelectEntry(nil)
	se.TextStyle = fyne.TextStyle{Monospace: true}
	se.SetPlaceHolder(placeholder)
	se.SetText(n.Program)
	describe := func(s string) {
		s = strings.TrimSpace(s)
		switch {
		case s == "":
			info.SetText("")
		case n.Host != "":
			info.SetText(i18n.T("gui.prog.remote") + n.Host)
		case n.Container != "":
			info.SetText(i18n.T("gui.prog.container"))
		case n.Conda != "":
			info.SetText(i18n.T("gui.prog.conda") + filepath.Base(n.Conda))
		default:
			if p, err := exec.LookPath(s); err == nil {
				info.SetText(p)
			} else {
				info.SetText(i18n.T("gui.prog.not_found"))
			}
		}
	}
	se.SetOptions(engine.MatchPrograms(n.Program, 25))
	describe(n.Program)
	se.OnChanged = func(s string) {
		n.Program = s
		se.SetOptions(engine.MatchPrograms(s, 25))
		describe(s)
		a.onEdit(true)
	}
	ver := tipButton(i18n.T("gui.prog.version"), i18n.T("gui.tip.version"), func() {
		prog := strings.TrimSpace(n.Program)
		if prog == "" || n.Host != "" || n.Container != "" || n.Conda != "" {
			return
		}
		info.SetText(i18n.T("gui.prog.reading_version"))
		go func() {
			p, v, ok := engine.ProgramInfo(prog)
			fyne.Do(func() {
				switch {
				case !ok:
					info.SetText(i18n.T("gui.prog.not_found"))
				case v == "":
					info.SetText(p + i18n.T("gui.prog.no_version"))
				default:
					info.SetText(p + " · " + v)
				}
			})
		}()
	})
	ver.Importance = widget.LowImportance
	return container.NewVBox(se, container.NewBorder(nil, nil, nil, ver, info))
}

func (a *App) streamSetting(box *fyne.Container) {
	set := a.p.Settings
	c := tipCheck(i18n.T("gui.stream.short"), i18n.T("gui.stream.help"), nil)
	c.SetChecked(set.Stream)
	c.OnChanged = func(on bool) { set.Stream = on; a.markDirty() }
	box.Add(c)
}
