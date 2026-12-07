//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Tooltip: pulsanti e caselle con etichette brevi e la descrizione nel
// suggerimento; icona informativa per le spiegazioni dei campi.
package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	fynetooltip "github.com/dweymouth/fyne-tooltip"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// tipButton è un pulsante con tooltip.
func tipButton(label, tip string, onTapped func()) *ttwidget.Button {
	b := ttwidget.NewButton(label, onTapped)
	b.SetToolTip(tip)
	return b
}

// tipCheck è una casella con tooltip.
func tipCheck(label, tip string, onChanged func(bool)) *ttwidget.Check {
	c := ttwidget.NewCheck(label, onChanged)
	c.SetToolTip(tip)
	return c
}

// infoIcon mostra una piccola icona "i" con la spiegazione nel tooltip.
func infoIcon(tip string) fyne.CanvasObject {
	ic := ttwidget.NewIcon(theme.InfoIcon())
	ic.SetToolTip(tip)
	return container.NewGridWrap(fyne.NewSize(16, 16), ic)
}

// withInfo affianca a un oggetto l'icona informativa (se tip non è vuoto).
func withInfo(obj fyne.CanvasObject, tip string) fyne.CanvasObject {
	if tip == "" {
		return obj
	}
	return container.NewBorder(nil, nil, nil, container.NewCenter(infoIcon(tip)), obj)
}

// withToolTips abilita i tooltip nel contenuto di una finestra.
func withToolTips(content fyne.CanvasObject, c fyne.Canvas) fyne.CanvasObject {
	return fynetooltip.AddWindowToolTipLayer(content, c)
}
