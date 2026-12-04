//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"embed"

	"fyne.io/fyne/v2"
)

// icons/ è generata da assets/icon/make-icons.sh: datapipe.svg e i PNG
// 16…256 per la finestra e per i temi di icone di Linux.
//
//go:embed icons
var iconFS embed.FS

// iconSizes sono le misure dei PNG incorporati.
var iconSizes = []int{16, 24, 32, 48, 64, 128, 256}

func iconFile(name string) []byte {
	b, err := iconFS.ReadFile("icons/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

// AppIcon è l'icona dell'applicazione (finestra, barra delle applicazioni).
var AppIcon = fyne.NewStaticResource("datapipe.png", iconFile("datapipe-256.png"))

// appIconSmall è l'icona disegnata per le misure piccole (barra degli strumenti).
var appIconSmall = fyne.NewStaticResource("datapipe-48.png", iconFile("datapipe-48.png"))
