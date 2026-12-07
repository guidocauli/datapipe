//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Apri esempio…: gli esempi incorporati nel programma, divisi per gruppo,
// si copiano nella cartella dell'utente (~/PipeNodeStudio/examples) e si aprono da
// lì, dove si eseguono e si salvano. I file già copiati non si sovrascrivono
// (restano le modifiche), salvo con "Ripristina gli originali".
package gui

import (
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/examples"
	"github.com/guidocauli/pipenode-studio/i18n"
)

var exampleGroupKeys = map[string]string{
	examples.GroupBasic:    "gui.examples.group_basic",
	examples.GroupAdvanced: "gui.examples.group_advanced",
	examples.GroupBio:      "gui.examples.group_bio",
}

func exampleGroupName(g string) string { return i18n.T(exampleGroupKeys[g]) }

func (a *App) examplesDialog() {
	list := examples.List(i18n.Lang())
	dir, derr := examples.UserDir()
	if derr != nil {
		dialog.ShowError(derr, a.win)
		return
	}

	// righe: intestazioni dei gruppi e, sotto, gli esempi
	type row struct {
		group string
		ex    *examples.Example
	}
	var rows []row
	last := ""
	for i := range list {
		if list[i].Group != last {
			last = list[i].Group
			rows = append(rows, row{group: last})
		}
		rows = append(rows, row{ex: &list[i]})
	}

	desc := widget.NewLabel(i18n.T("gui.examples.pick"))
	desc.Wrapping = fyne.TextWrapWord
	file := widget.NewLabel("")
	file.Importance = widget.LowImportance
	file.Truncation = fyne.TextTruncateEllipsis
	restore := widget.NewCheck(i18n.T("gui.examples.restore"), nil)
	where := widget.NewLabel(fmt.Sprintf(i18n.T("gui.examples.where"), dir))
	where.Importance = widget.LowImportance
	where.Truncation = fyne.TextTruncateEllipsis

	var chosen *examples.Example
	var d *dialog.CustomDialog
	var open func()
	open = func() {
		if chosen == nil {
			return
		}
		ex := *chosen
		over := restore.Checked
		d.Hide()
		do := func() {
			p, err := examples.Open(ex, over)
			if err != nil {
				dialog.ShowError(err, a.win)
				return
			}
			a.openExample(p)
		}
		if !a.dirty {
			do()
			return
		}
		dialog.ShowConfirm(i18n.T("gui.menu.open_example"), i18n.T("gui.unsaved.lost"), func(ok bool) {
			if ok {
				do()
			}
		}, a.win)
	}

	openBtn := widget.NewButtonWithIcon(i18n.T("common.open"), iconExamples, func() { open() })
	openBtn.Importance = widget.HighImportance
	openBtn.Disable()
	lst := widget.NewList(func() int { return len(rows) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return container.NewBorder(nil, nil, widget.NewIcon(nil), nil, l)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			box := o.(*fyne.Container)
			l := box.Objects[0].(*widget.Label)
			ic := box.Objects[1].(*widget.Icon)
			r := rows[i]
			if r.ex == nil {
				ic.SetResource(nil)
				l.TextStyle = fyne.TextStyle{Bold: true}
				l.SetText(exampleGroupName(r.group))
				return
			}
			ic.SetResource(iconExamples)
			l.TextStyle = fyne.TextStyle{}
			l.SetText(r.ex.Title)
		})
	lst.OnSelected = func(i widget.ListItemID) {
		r := rows[i]
		if r.ex == nil {
			lst.Unselect(i)
			chosen = nil
			openBtn.Disable()
			desc.SetText(i18n.T("gui.examples.pick"))
			file.SetText("")
			return
		}
		chosen = r.ex
		openBtn.Enable()
		desc.SetText(r.ex.Description)
		file.SetText(filepath.Join(dir, filepath.FromSlash(r.ex.Path)))
	}

	right := container.NewBorder(nil, container.NewVBox(file, restore, where), nil, nil, container.NewVScroll(desc))
	split := container.NewHSplit(lst, right)
	split.Offset = 0.45
	d = dialog.NewCustomWithoutButtons(i18n.T("gui.menu.open_example"), container.NewBorder(nil,
		container.NewHBox(layout.NewSpacer(), widget.NewButton(i18n.T("common.cancel"), func() { d.Hide() }), openBtn), nil, nil, split), a.win)
	d.Resize(fyne.NewSize(860*uiScale, 520*uiScale))
	d.Show()
	// il primo esempio è già selezionato
	if len(rows) > 1 {
		lst.Select(1)
	}
}

// openExample apre un esempio copiato: è un file di PipeNode Studio, quindi
// fidato, e l'anteprima parte subito.
func (a *App) openExample(path string) {
	p, err := engine.Load(path)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	a.load(p, path)
	a.trusted = true
	// lo stato prima del run: l'anteprima lo sostituisce con il suo esito
	a.setStatus(fmt.Sprintf(i18n.T("gui.examples.opened"), path))
	a.live.SetChecked(true)
	a.scheduleRun(0)
}
