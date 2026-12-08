//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Finestre modali: tutte le finestre di dialogo (comprese quelle di Fyne,
// la scelta dei file e i wizard) si trascinano afferrandone lo sfondo, il
// titolo o le etichette; durante il tutorial ricevono in alto il pannello
// del passo attuale. Fyne non segnala l'apertura di una finestra di
// dialogo: un controllo leggero (un confronto di puntatori ogni 120 ms)
// trova i nuovi livelli modali della finestra principale.
package gui

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// dragHandle è lo sfondo trascinabile di una finestra modale: riceve i
// trascinamenti che i widget della finestra non usano.
type dragHandle struct {
	widget.BaseWidget
	pop    *widget.PopUp
	opaque bool // sostituisce lo sfondo della finestra di dialogo
	rect   *canvas.Rectangle
}

func newDragHandle(pop *widget.PopUp, opaque bool) *dragHandle {
	h := &dragHandle{pop: pop, opaque: opaque}
	h.ExtendBaseWidget(h)
	return h
}

func (h *dragHandle) CreateRenderer() fyne.WidgetRenderer {
	h.rect = canvas.NewRectangle(nil)
	h.applyTheme()
	return &dragRenderer{h}
}

func (h *dragHandle) applyTheme() {
	if !h.opaque {
		h.rect.FillColor = nil
		return
	}
	h.rect.FillColor = theme.Color(theme.ColorNameOverlayBackground)
	h.rect.CornerRadius = theme.Size(theme.SizeNameDialogRadius)
}

// Dragged sposta la finestra, tenendone visibile almeno una parte.
func (h *dragHandle) Dragged(e *fyne.DragEvent) {
	p := h.pop.Position().Add(e.Dragged)
	ps := h.pop.Size()
	if h.pop.Canvas != nil {
		cs := h.pop.Canvas.Size()
		const keep = 80
		p.X = clampF(p.X, keep-ps.Width, cs.Width-keep)
		p.Y = clampF(p.Y, 0, cs.Height-40)
	}
	h.pop.Move(p)
}

func (h *dragHandle) DragEnd() {}

func clampF(v, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type dragRenderer struct{ h *dragHandle }

func (r *dragRenderer) Layout(s fyne.Size)           { r.h.rect.Resize(s) }
func (r *dragRenderer) MinSize() fyne.Size           { return fyne.Size{} }
func (r *dragRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.h.rect} }
func (r *dragRenderer) Destroy()                     {}
func (r *dragRenderer) Refresh() {
	r.h.applyTheme()
	r.h.rect.Refresh()
}

// overlayPopUp è la PopUp modale contenuta in un livello della finestra
// (il contenitore dei livelli di Fyne è interno: se ne legge il campo
// esportato Content).
func overlayPopUp(o fyne.CanvasObject) *widget.PopUp {
	if p, ok := o.(*widget.PopUp); ok {
		return p
	}
	v := reflect.ValueOf(o)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return nil
	}
	f := v.Elem().FieldByName("Content")
	if !f.IsValid() || !f.CanInterface() {
		return nil
	}
	p, _ := f.Interface().(*widget.PopUp)
	if p == nil {
		return nil
	}
	if m := reflect.ValueOf(p).Elem().FieldByName("modal"); m.IsValid() && m.Kind() == reflect.Bool && !m.Bool() {
		return nil // menu e suggerimenti: non sono finestre
	}
	return p
}

// modalKind distingue le finestre di dialogo di Fyne (titolo, contenuto,
// pulsanti) dalle altre modali con un solo contenuto (scelta dei file).
func modalKind(p *widget.PopUp) string {
	c, ok := p.Content.(*fyne.Container)
	if !ok || c.Layout == nil {
		return ""
	}
	switch strings.TrimPrefix(fmt.Sprintf("%T", c.Layout), "*") {
	case "dialog.dialogLayout":
		if len(c.Objects) == 5 {
			return "dialog"
		}
	case "layout.paddedLayout", "layout.stackLayout":
		return "padded"
	}
	return ""
}

// modalState è ciò che si è aggiunto a una finestra modale.
type modalState struct {
	pop  *widget.PopUp
	body *fyne.Container // contenitore del contenuto (per il tutorial)
	slot int             // indice del contenuto in body.Objects
	tut  *tutView        // pannello del tutorial innestato
}

// enhanceModal rende trascinabile la finestra e ne ricorda il contenuto.
func enhanceModal(p *widget.PopUp) *modalState {
	st := &modalState{pop: p}
	c, _ := p.Content.(*fyne.Container)
	switch modalKind(p) {
	case "dialog":
		c.Objects[1] = newDragHandle(p, true) // lo sfondo, sotto titolo e contenuto
		st.body, st.slot = c, 2
	case "padded":
		c.Objects = append([]fyne.CanvasObject{newDragHandle(p, false)}, c.Objects...)
		st.body, st.slot = c, len(c.Objects)-1
	default:
		return st
	}
	c.Refresh()
	return st
}

// watchModals avvia il controllo dei livelli modali della finestra
// principale (per tutta la vita del programma, come startProgress).
func (a *App) watchModals() {
	go func() {
		t := time.NewTicker(120 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			fyne.Do(a.checkModals)
		}
	}()
}

// checkModals trova le modali nuove e dimentica quelle chiuse.
func (a *App) checkModals() {
	if a.win == nil {
		return
	}
	list := a.win.Canvas().Overlays().List()
	if a.modals == nil {
		a.modals = map[*widget.PopUp]*modalState{}
	}
	seen := map[*widget.PopUp]bool{}
	for _, o := range list {
		p := overlayPopUp(o)
		if p == nil {
			continue
		}
		seen[p] = true
		st := a.modals[p]
		if st == nil {
			st = enhanceModal(p)
			a.modals[p] = st
		}
		if a.tutorialActive() && st.tut == nil && st.body != nil {
			a.tutorialIntoModal(st)
		}
	}
	for p, st := range a.modals {
		if !seen[p] {
			if st.tut != nil {
				a.dropTutView(st.tut)
			}
			delete(a.modals, p)
		}
	}
}

// closeModals chiude tutte le finestre modali (tutorial: si torna indietro).
func (a *App) closeModals() {
	ov := a.win.Canvas().Overlays()
	for _, o := range ov.List() {
		if p := overlayPopUp(o); p != nil {
			p.Hide()
		}
	}
	a.openDlg = nil
	a.wiz = nil
	a.checkModals()
}

// tutorialIntoModal mette il pannello del tutorial in cima alla finestra.
func (a *App) tutorialIntoModal(st *modalState) {
	v := a.newTutView(true)
	st.tut = v
	inner := st.body.Objects[st.slot]
	st.body.Objects[st.slot] = container.NewBorder(v.box, nil, nil, nil, inner)
	a.tutorialShowView(v)
	relayout(st.body)
	// la finestra cresce del pannello: resta centrata e intera
	min := st.pop.MinSize()
	sz := st.pop.Size()
	if sz.Width < min.Width || sz.Height < min.Height {
		sz = fyne.NewSize(fyne.Max(sz.Width, min.Width), fyne.Max(sz.Height, min.Height))
		st.pop.Resize(sz)
	}
	cs := a.win.Canvas().Size()
	if sz.Height > cs.Height || sz.Width > cs.Width {
		return
	}
	pos := st.pop.Position()
	if pos.Y+sz.Height > cs.Height {
		pos.Y = fyne.Max(0, cs.Height-sz.Height)
	}
	if pos.X+sz.Width > cs.Width {
		pos.X = fyne.Max(0, cs.Width-sz.Width)
	}
	st.pop.Move(pos)
}

// relayout ridispone c due volte: le etichette a capo conoscono la propria
// altezza solo dopo aver ricevuto la larghezza.
func relayout(c fyne.CanvasObject) {
	c.Refresh()
	c.Refresh()
}
