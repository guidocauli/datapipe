//go:build !nogui && !(linux || freebsd || openbsd || netbsd || darwin)

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Windows: l'icona della barra delle applicazioni è quella della finestra
// (impostata da Fyne con l'icona dell'applicazione) e dell'eseguibile.
package gui

func windowClassHints() {}

func setDockIcon([]byte) {}
