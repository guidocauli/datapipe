//go:build !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"syscall"
)

// unblockOpen sblocca un'apertura in lettura di una FIFO ancora senza chi
// scrive: aprirla in scrittura (e richiuderla) fa tornare l'open.
func unblockOpen(path string) {
	st, err := os.Stat(path)
	if err != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return
	}
	if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
		f.Close()
	}
}
