//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Punti di estensione dell'ispettore e dell'anteprima (riempiti dai blocchi successivi).
package gui

import (
	"fyne.io/fyne/v2"

	"github.com/guidocauli/datapipe/engine"
)

func (a *App) extraInspector(box *fyne.Container, n *engine.Node) { a.freezeButtons(box, n) }

func (a *App) infoExtra(n *engine.Node, r engine.Result) []string { return a.infoExtraBlock3(n, r) }

func (p *preview) showView(n *engine.Node, r engine.Result) bool { return p.showViewBlock3(n, r) }
