//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Cache persistente: apertura all'avvio, stato e svuotamento dall'inspector.
package gui

import (
	"github.com/guidocauli/datapipe/i18n"

	"fmt"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/datapipe/engine"
)

const prefDiskCache = "cacheSuDisco"

// openDiskCache collega la cache su disco, salvo che l'utente l'abbia spenta
// o che DATAPIPE_NO_DISK_CACHE sia impostata.
func (a *App) openDiskCache() {
	if os.Getenv("DATAPIPE_NO_DISK_CACHE") != "" || !a.app.Preferences().BoolWithFallback(prefDiskCache, true) {
		a.cache.SetDisk(nil)
		return
	}
	dir, err := engine.DefaultDiskCacheDir()
	if err != nil {
		return
	}
	if dc, err := engine.OpenDiskCache(dir, 0, 0); err == nil {
		a.cache.SetDisk(dc)
		go dc.Prune()
	}
}

func (a *App) cacheSetting(box *fyne.Container) {
	box.Add(widget.NewSeparator())
	box.Add(fieldLabel(i18n.T("gui.cache.section")))
	on := tipCheck(i18n.T("gui.cache.persist"), i18n.T("gui.cache.help"), nil)
	on.SetChecked(a.cache.Disk() != nil)
	if os.Getenv("DATAPIPE_NO_DISK_CACHE") != "" {
		on.Disable()
	}
	info := widget.NewLabel("…")
	info.Wrapping = fyne.TextWrapBreak // i percorsi lunghi non hanno spazi
	info.Importance = widget.LowImportance
	refresh := func() {
		dc := a.cache.Disk()
		if dc == nil {
			info.SetText(fmt.Sprintf(i18n.T("gui.cache.memory_only"), a.cache.Len()))
			return
		}
		go func() {
			b, n := dc.Stats()
			fyne.Do(func() {
				info.SetText(fmt.Sprintf(i18n.T("gui.cache.stats"), a.cache.Len(), n, fmtSize(int(b)), dc.Dir()))
			})
		}()
	}
	on.OnChanged = func(v bool) {
		a.app.Preferences().SetBool(prefDiskCache, v)
		a.openDiskCache()
		refresh()
	}
	clear := tipButton(i18n.T("gui.cache.clear_short"), i18n.T("gui.cache.clear"), func() {
		dialog.ShowConfirm(i18n.T("gui.cache.clear"), i18n.T("gui.cache.clear_confirm"), func(ok bool) {
			if !ok {
				return
			}
			a.cache.Clear()
			if dc := a.cache.Disk(); dc != nil {
				if err := dc.Clear(); err != nil {
					dialog.ShowError(err, a.win)
				}
			}
			refresh()
			a.scheduleRun(0)
		}, a.win)
	})
	box.Add(on)
	box.Add(info)
	box.Add(clear)
	refresh()
}
