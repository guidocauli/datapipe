//go:build !nogui && (linux || freebsd || openbsd || netbsd)

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Su X11 GLFW usa come classe della finestra (WM_CLASS) il titolo al momento
// della creazione: le finestre secondarie (manuale) e quelle con il nome del
// file nel titolo non sarebbero riconosciute come PipeNode Studio dalla barra
// delle applicazioni, che mostrerebbe un'icona generica. La classe fissa
// corrisponde a StartupWMClass del file .desktop. Su Wayland l'app_id è
// l'ID dell'applicazione (it.guidocauli.pns), uguale al nome del file .desktop.
package gui

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// windowClassHints va chiamata sul thread principale dopo la prima
// NewWindow (che inizializza GLFW): i suggerimenti valgono per tutte le
// finestre create in seguito.
func windowClassHints() {
	if testing.Testing() {
		return // driver di test: GLFW non è inizializzato
	}
	glfw.WindowHintString(glfw.X11ClassName, "PipeNode Studio")
	glfw.WindowHintString(glfw.X11InstanceName, "pipenode")
}

func setDockIcon([]byte) {}
