//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// flowLayout dispone gli oggetti in riga e va a capo quando lo spazio finisce,
// così una fila di etichette non esce mai dai bordi.
package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

type flowLayout struct {
	width float32 // ultima larghezza ricevuta, per calcolare l'altezza minima
}

func newFlow(objs ...fyne.CanvasObject) *fyne.Container {
	return container.New(&flowLayout{}, objs...)
}

func (f *flowLayout) rows(objs []fyne.CanvasObject, width float32, place bool) fyne.Size {
	pad := theme.Padding()
	x, y, rowH, maxW := float32(0), float32(0), float32(0), float32(0)
	for _, o := range objs {
		if !o.Visible() {
			continue
		}
		m := o.MinSize()
		if m.Width > width && width > 0 {
			m.Width = width // un oggetto più largo della riga viene ristretto
		}
		if x > 0 && x+m.Width > width {
			x, y = 0, y+rowH+pad
			rowH = 0
		}
		if place {
			o.Move(fyne.NewPos(x, y))
			o.Resize(m)
		}
		x += m.Width + pad
		if m.Height > rowH {
			rowH = m.Height
		}
		if x > maxW {
			maxW = x
		}
	}
	return fyne.NewSize(maxW, y+rowH)
}

func (f *flowLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	if size.Width != f.width {
		f.width = size.Width
	}
	f.rows(objs, size.Width, true)
}

func (f *flowLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	minW := float32(0)
	for _, o := range objs {
		if o.Visible() && o.MinSize().Width > minW {
			minW = o.MinSize().Width
		}
	}
	w := f.width
	if w < minW {
		w = minW
	}
	h := f.rows(objs, w, false).Height
	if minW > 160 {
		minW = 160 // si può restringere: gli oggetti larghi vengono ristretti
	}
	return fyne.NewSize(minW, h)
}
