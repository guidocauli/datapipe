//go:build !nogui

// PipeNode Studio — Guido Cauli
//
// Ispettore a sezioni: le funzioni che compongono l'ispettore aggiungono un
// segnaposto (sectionLabel) all'inizio di ogni gruppo di campi; sectionize
// trasforma il risultato in sezioni richiudibili. Lo stato aperto/chiuso di
// ogni sezione si ricorda (per titolo) anche tra una sessione e l'altra.
package gui

import (
	"encoding/json"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const prefSections = "inspector.sections"

// secMark segna l'inizio di una sezione (end: la fine delle sezioni).
type secMark struct {
	widget.BaseWidget
	title string
	end   bool
}

func (m *secMark) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewWithoutLayout())
}
func (m *secMark) MinSize() fyne.Size { return fyne.Size{} }

// sectionLabel apre una sezione dell'ispettore con il titolo indicato.
func sectionLabel(title string) fyne.CanvasObject {
	m := &secMark{title: title}
	m.ExtendBaseWidget(m)
	return m
}

// endSections chiude le sezioni: ciò che segue resta sempre visibile.
func endSections() fyne.CanvasObject {
	m := &secMark{end: true}
	m.ExtendBaseWidget(m)
	return m
}

// sectionOpen: la sezione è aperta (di norma solo la prima).
func (a *App) sectionOpen(title string, first bool) bool {
	if a.secOpen == nil {
		a.secOpen = map[string]bool{}
		json.Unmarshal([]byte(a.app.Preferences().String(prefSections)), &a.secOpen)
	}
	if v, ok := a.secOpen[title]; ok {
		return v
	}
	return first
}

func (a *App) setSectionOpen(title string, open bool) {
	a.secOpen[title] = open
	b, _ := json.Marshal(a.secOpen)
	a.app.Preferences().SetString(prefSections, string(b))
}

// sectionize raggruppa gli oggetti di box in sezioni richiudibili.
func (a *App) sectionize(box *fyne.Container) *fyne.Container {
	out := container.NewVBox()
	var cur *fyne.Container
	first := true
	seen := map[string]int{}
	for _, o := range box.Objects {
		m, ok := o.(*secMark)
		switch {
		case ok && m.end:
			cur = nil
		case ok:
			title := m.title
			if seen[title] > 0 { // stesso titolo due volte: si prosegue nella stessa sezione
				continue
			}
			seen[title]++
			cur = container.NewVBox()
			out.Add(a.sectionHeader(title, first, cur))
			out.Add(cur)
			first = false
		case cur != nil:
			cur.Add(o)
		default:
			out.Add(o)
		}
	}
	return out
}

// sectionHeader è l'intestazione cliccabile che apre e chiude body.
func (a *App) sectionHeader(title string, first bool, body *fyne.Container) fyne.CanvasObject {
	open := a.sectionOpen(title, first)
	var b *widget.Button
	set := func() {
		if open {
			b.SetIcon(theme.MenuDropDownIcon())
			body.Show()
		} else {
			b.SetIcon(theme.MenuExpandIcon())
			body.Hide()
		}
	}
	b = widget.NewButtonWithIcon(strings.ToUpper(title), nil, func() {
		open = !open
		a.setSectionOpen(title, open)
		set()
		if a.inspector != nil {
			a.inspector.Refresh()
		}
	})
	b.Alignment = widget.ButtonAlignLeading
	b.Importance = widget.LowImportance
	set()
	return container.NewVBox(widget.NewSeparator(), b)
}
