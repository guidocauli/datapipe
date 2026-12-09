//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Cache persistente: apertura all'avvio, stato e svuotamento dall'inspector.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

const (
	prefDiskCache   = "cacheSuDisco"
	prefSharedCache = "cacheCondivisa" // cartella della cache condivisa ("" = personale)
)

// sharedCacheDir: PNS_SHARED_CACHE o la cartella scelta nelle impostazioni.
func (a *App) sharedCacheDir() string {
	if d := engine.SharedCacheDir(); d != "" {
		return d
	}
	return a.app.Preferences().String(prefSharedCache)
}

// openDiskCache collega la cache su disco, salvo che l'utente l'abbia spenta
// o che PNS_NO_DISK_CACHE sia impostata.
func (a *App) openDiskCache() {
	if os.Getenv("PNS_NO_DISK_CACHE") != "" || !a.app.Preferences().BoolWithFallback(prefDiskCache, true) {
		a.cache.SetDisk(nil)
		return
	}
	if shared := a.sharedCacheDir(); shared != "" {
		if dc, err := engine.OpenSharedDiskCache(shared, 0, 0); err == nil {
			a.cache.SetDisk(dc)
			go dc.Prune()
			return
		}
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
	box.Add(sectionLabel(i18n.T("gui.cache.section")))
	on := tipCheck(i18n.T("gui.cache.persist"), i18n.T("gui.cache.help"), nil)
	on.SetChecked(a.cache.Disk() != nil)
	if os.Getenv("PNS_NO_DISK_CACHE") != "" {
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
		var b int64
		var n int
		a.background(func() { b, n = dc.Stats() }, func() {
			info.SetText(fmt.Sprintf(i18n.T("gui.cache.stats"), a.cache.Len(), n, fmtSize(int(b)), dc.Dir()))
		})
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
	shared := widget.NewEntry()
	shared.SetPlaceHolder(i18n.T("gui.cache.shared_ph"))
	shared.SetText(a.sharedCacheDir())
	if engine.SharedCacheDir() != "" {
		shared.Disable() // impostata dall'ambiente
	}
	shared.OnSubmitted = func(v string) {
		a.app.Preferences().SetString(prefSharedCache, strings.TrimSpace(v))
		a.openDiskCache()
		refresh()
	}
	box.Add(field(i18n.T("gui.cache.shared"), shared, i18n.T("gui.cache.shared_help")))
	box.Add(info)
	box.Add(clear)
	refresh()
}

// syncUI: nei test i lavori in background girano subito, in modo sincrono.
var syncUI bool

// background esegue work fuori dal thread dell'interfaccia e poi apply su di esso.
func (a *App) background(work, apply func()) {
	if syncUI {
		work()
		apply()
		return
	}
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		work()
		fyne.Do(apply)
	}()
}
