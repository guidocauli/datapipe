//go:build !nogui && !(linux || freebsd || openbsd || netbsd)

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Windows e macOS: l'icona è nelle risorse dell'eseguibile (go-winres) e
// nell'app bundle (Info.plist, .icns); non serve altro all'avvio.
package gui

func setupDesktop() {}
