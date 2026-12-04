//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

// icon.png è generata da assets/icon/make-icons.sh.
//
//go:embed icon.png
var iconPNG []byte

// AppIcon è l'icona dell'applicazione (finestra, barra delle applicazioni).
var AppIcon = fyne.NewStaticResource("datapipe.png", iconPNG)
