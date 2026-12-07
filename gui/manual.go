//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Finestra del manuale d'uso: capitoli a sinistra, testo a destra, ricerca.
package gui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/docs"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func (a *App) showManual() {
	if a.manualWin != nil {
		a.manualWin.Show()
		a.manualWin.RequestFocus()
		return
	}
	title, sections := docs.Sections("")
	w := a.app.NewWindow(title + " — PipeNode Studio")
	a.manualWin = w
	w.SetOnClosed(func() { a.manualWin = nil })

	body := widget.NewRichTextFromMarkdown("")
	body.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(body)

	shown := sections // capitoli visibili (filtrati dalla ricerca)
	list := widget.NewList(
		func() int { return len(shown) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(shown[i].Title) })
	show := func(i int) {
		if i < 0 || i >= len(shown) {
			body.ParseMarkdown("")
			return
		}
		body.ParseMarkdown("## " + shown[i].Title + "\n\n" + shown[i].Body)
		scroll.ScrollToTop()
	}
	list.OnSelected = func(i widget.ListItemID) { show(i) }

	search := widget.NewEntry()
	search.SetPlaceHolder(i18n.T("gui.manual.search"))
	search.OnChanged = func(q string) {
		q = strings.ToLower(strings.TrimSpace(q))
		shown = nil
		for _, s := range sections {
			if q == "" || strings.Contains(strings.ToLower(s.Title+" "+s.Body), q) {
				shown = append(shown, s)
			}
		}
		list.UnselectAll()
		list.Refresh()
		if len(shown) > 0 {
			list.Select(0)
		} else {
			show(-1)
		}
	}

	tut := tipButton(i18n.T("gui.tutorial.title"), i18n.T("gui.tutorial.tip"), func() {
		w.Close()
		a.startTutorial()
	})
	tut.Importance = widget.HighImportance
	left := container.NewBorder(search, tut, nil, nil, list)
	split := container.NewHSplit(left, scroll)
	split.Offset = 0.28
	w.SetContent(split)
	w.Resize(fyne.NewSize(1100, 760))
	w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyEscape {
			w.Close()
		}
	})
	if len(sections) > 0 {
		list.Select(0)
	}
	w.Show()
}
