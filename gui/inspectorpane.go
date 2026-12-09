//go:build !nogui

// PipeNode Studio — Guido Cauli
//
// Posizione dell'ispettore: agganciato a destra del canvas, nascosto (F4 o
// pulsante di chiusura) oppure sganciato in una finestra propria (utile con
// due monitor). La scelta si ricorda tra una sessione e l'altra.
package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	prefInspHidden   = "inspector.hidden"
	prefInspDetached = "inspector.detached"
)

type inspectorPane struct {
	holder   *fyne.Container   // area centrale: canvas e anteprima, con o senza ispettore
	center   fyne.CanvasObject // canvas e anteprima
	split    *container.Split  // canvas | ispettore
	pane     fyne.CanvasObject // ispettore con la sua barra
	win      fyne.Window       // finestra dell'ispettore sganciato
	hidden   bool
	detached bool
	detach   *widget.Button
}

// buildInspectorPane costruisce l'ispettore con la barra (Sgancia, Chiudi)
// e l'area che lo affianca al canvas.
func (a *App) buildInspectorPane(center fyne.CanvasObject) fyne.CanvasObject {
	p := &a.insp
	p.center = center
	p.detach = widget.NewButtonWithIcon("", theme.ViewFullScreenIcon(), a.toggleDetachInspector)
	p.detach.Importance = widget.LowImportance
	closeBtn := widget.NewButtonWithIcon("", theme.CancelIcon(), a.toggleInspector)
	closeBtn.Importance = widget.LowImportance
	title := styledText(i18n.T("gui.insp.title"), 11, colMuted, fyne.TextStyle{Bold: true})
	bar := container.NewBorder(nil, nil, container.NewPadded(title), container.NewHBox(p.detach, closeBtn))
	p.pane = container.NewBorder(bar, nil, nil, nil, a.frame(zInspector, a.inspector))
	p.split = container.NewHSplit(center, p.pane)
	p.split.Offset = 1 - 0.24*float64(uiScale) // pannelli laterali più larghi con l'interfaccia ingrandita
	p.holder = container.NewStack()
	prefs := a.app.Preferences()
	p.hidden = prefs.Bool(prefInspHidden)
	p.detached = prefs.Bool(prefInspDetached) && !syncUI
	a.applyInspector()
	return p.holder
}

// applyInspector dispone l'ispettore secondo lo stato.
func (a *App) applyInspector() {
	p := &a.insp
	if p.holder == nil {
		return
	}
	docked := !p.hidden && !p.detached
	if docked {
		a.closeInspectorWindow()
		p.split.Leading, p.split.Trailing = p.center, p.pane
		p.holder.Objects = []fyne.CanvasObject{p.split}
	} else {
		// l'ispettore lascia lo split prima di entrare in un'altra finestra
		p.split.Leading, p.split.Trailing = widget.NewLabel(""), widget.NewLabel("")
		p.holder.Objects = []fyne.CanvasObject{p.center}
		if p.detached && !p.hidden {
			a.openInspectorWindow()
		} else {
			a.closeInspectorWindow()
		}
	}
	p.split.Refresh()
	p.holder.Refresh()
	if p.detached {
		p.detach.SetIcon(theme.ViewRestoreIcon())
	} else {
		p.detach.SetIcon(theme.ViewFullScreenIcon())
	}
	if a.menu != nil {
		a.updateInspectorMenu()
	}
	a.app.Preferences().SetBool(prefInspHidden, p.hidden)
	a.app.Preferences().SetBool(prefInspDetached, p.detached)
}

func (a *App) openInspectorWindow() {
	p := &a.insp
	if p.win != nil {
		return
	}
	w := a.app.NewWindow(i18n.T("gui.insp.title") + " — PipeNode Studio")
	w.SetContent(withToolTips(p.pane, w.Canvas()))
	w.Resize(fyne.NewSize(420*uiScale, 760*uiScale))
	// chiudere la finestra riaggancia l'ispettore
	w.SetCloseIntercept(func() {
		p.detached = false
		a.applyInspector()
	})
	// i tasti della finestra principale valgono anche qui
	w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyF4 {
			a.toggleInspector()
		}
	})
	p.win = w
	w.Show()
}

func (a *App) closeInspectorWindow() {
	p := &a.insp
	if p.win == nil {
		return
	}
	w := p.win
	p.win = nil
	w.SetContent(widget.NewLabel(""))
	w.Close()
}

// toggleInspector mostra o nasconde l'ispettore (F4).
func (a *App) toggleInspector() {
	a.insp.hidden = !a.insp.hidden
	a.applyInspector()
}

// toggleDetachInspector sgancia l'ispettore in una finestra o lo riaggancia.
func (a *App) toggleDetachInspector() {
	a.insp.detached = !a.insp.detached
	a.insp.hidden = false
	a.applyInspector()
}

// showInspector rende visibile l'ispettore (tutorial, selezione da menu).
func (a *App) showInspector() {
	if a.insp.hidden {
		a.insp.hidden = false
		a.applyInspector()
	}
}
