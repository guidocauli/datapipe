//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Riproducibilità nell'interfaccia: ambiente conda per nodo con lockfile,
// immagini dei container fissate con il digest.
package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// pipelinePath risolve un percorso come fa il motore ({dir}, relativi alla cartella).
func (a *App) pipelinePath(s string) string {
	s = strings.ReplaceAll(s, "{dir}", a.p.Dir)
	if s != "" && !filepath.IsAbs(s) {
		s = filepath.Join(a.p.Dir, s)
	}
	return s
}

// relToPipeline rende relativo alla cartella della pipeline un percorso scelto.
func (a *App) relToPipeline(s string) string {
	if filepath.IsAbs(s) && a.p.Dir != "" {
		if rel, err := filepath.Rel(a.p.Dir, s); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return s
}

// condaFields: ambiente conda del nodo e stato del suo lockfile.
func (a *App) condaFields(box *fyne.Container, n *engine.Node) {
	status := widget.NewLabel("")
	status.Truncation = fyne.TextTruncateEllipsis
	status.Importance = widget.LowImportance
	upd := func() {
		if n.Conda == "" {
			status.SetText("")
			status.Hide()
			return
		}
		status.Show()
		lock := engine.CondaLockPath(a.pipelinePath(n.Conda))
		if fileExistsGUI(lock) {
			status.SetText(fmt.Sprintf(i18n.T("gui.conda.locked"), filepath.Base(lock)))
		} else {
			status.SetText(fmt.Sprintf(i18n.T("gui.conda.unlocked"), filepath.Base(lock)))
		}
	}
	path := a.pathField(n.Conda, "envs/tools.yml", func(s string) {
		n.Conda = a.relToPipeline(strings.TrimSpace(s))
		upd()
		a.onEdit(true)
	})
	box.Add(field(i18n.T("gui.conda.env"), path, i18n.T("gui.conda.env_help")))
	relock := tipButton(i18n.T("gui.conda.relock"), i18n.T("gui.conda.relock_help"), func() {
		if n.Conda == "" {
			return
		}
		a.runLock(func(ctx context.Context) (string, error) {
			lock, err := engine.LockCondaEnv(ctx, a.pipelinePath(n.Conda))
			if err != nil {
				return "", err
			}
			return fmt.Sprintf(i18n.T("gui.conda.lock_done"), lock), nil
		}, upd)
	})
	box.Add(container.NewBorder(nil, nil, nil, relock, status))
	upd()
}

// imagePinFields: immagine del container fissata con il digest.
func (a *App) imagePinFields(box *fyne.Container, n *engine.Node) {
	if strings.Contains(n.Container, "@sha256:") {
		l := widget.NewLabel(i18n.T("gui.image.pinned"))
		l.Importance = widget.LowImportance
		box.Add(l)
		return
	}
	box.Add(tipButton(i18n.T("gui.image.pin"), i18n.T("gui.image.pin_help"), func() {
		var ref string
		a.runLock(func(ctx context.Context) (string, error) {
			var err error
			ref, err = engine.PinImage(ctx, n)
			return ref, err
		}, func() {
			if ref != "" {
				n.Container = ref
				a.renderInspector()
				a.onEdit(false)
			}
		})
	}))
}

// reproSetting: fissa le versioni di tutti gli ambienti e le immagini.
func (a *App) reproSetting(box *fyne.Container) {
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.repro.section")))
	box.Add(help(i18n.T("gui.repro.help")))
	box.Add(tipButton(i18n.T("gui.repro.lock_all"), i18n.T("gui.repro.lock_all_help"), func() {
		var res engine.LockResult
		a.runLock(func(ctx context.Context) (string, error) {
			res = engine.LockPipeline(ctx, a.p, nil)
			var lines []string
			for _, l := range res.Lockfiles {
				lines = append(lines, i18n.T("cli.lock.written")+" "+l)
			}
			for id, ref := range res.Pinned {
				lines = append(lines, id+": "+ref)
			}
			lines = append(lines, res.Errors...)
			if len(lines) == 0 {
				lines = append(lines, i18n.T("cli.lock.nothing"))
			}
			return strings.Join(lines, "\n"), nil
		}, func() {
			if len(res.Pinned) > 0 {
				a.renderInspector()
				a.onEdit(false)
			}
		})
	}))
}

// runLock esegue un'operazione lunga (creazione di ambienti, download di
// immagini) con una finestra di attesa annullabile, poi mostra l'esito.
func (a *App) runLock(work func(ctx context.Context) (string, error), after func()) {
	ctx, cancel := context.WithCancel(context.Background())
	bar := widget.NewProgressBarInfinite()
	wait := dialog.NewCustom(i18n.T("gui.repro.working"), i18n.T("common.cancel"), bar, a.win)
	wait.SetOnClosed(cancel)
	wait.Show()
	var msg string
	var err error
	a.background(func() { msg, err = work(ctx) }, func() {
		wait.SetOnClosed(nil)
		wait.Hide()
		cancel()
		if after != nil {
			after()
		}
		switch {
		case ctx.Err() != nil && err != nil:
		case err != nil:
			dialog.ShowError(err, a.win)
		default:
			l := widget.NewLabel(msg)
			l.Wrapping = fyne.TextWrapWord
			d := dialog.NewCustom(i18n.T("gui.repro.done"), i18n.T("common.close"), l, a.win)
			d.Resize(fyne.NewSize(620, 260))
			d.Show()
		}
	})
}

func fileExistsGUI(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
