//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Finestra di export (bash e altri formati).
package gui

import (
	"github.com/guidocauli/datapipe/i18n"

	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/datapipe/engine"
)

type exportFormat struct {
	key, label, ext string
	dir             bool // export in una cartella (un file per nodo)
	gen             func(p *engine.Pipeline, version string) (string, error)
}

func exportFormats() []exportFormat {
	return []exportFormat{
		{key: "bash", label: i18n.T("gui.export.bash"), ext: ".sh", gen: engine.ExportBash},
		stepsFormat(engine.FormatMake, "Makefile (make -j)"),
		stepsFormat(engine.FormatSnakemake, "Snakemake"),
		stepsFormat(engine.FormatDAGMan, "HTCondor DAGMan"),
	}
}

func (a *App) exportDialog() {
	formats := exportFormats()
	text := widget.NewMultiLineEntry()
	text.TextStyle = fyne.TextStyle{Monospace: true}
	text.Wrapping = fyne.TextWrapOff
	cur := formats[0]
	gen := func() {
		s, err := cur.gen(clone(a.p), a.Version)
		if err != nil {
			s = i18n.T("gui.export.error_prefix") + err.Error()
		}
		text.SetText(s)
	}
	var labels []string
	for _, f := range formats {
		labels = append(labels, f.label)
	}
	sel := widget.NewSelect(labels, func(l string) {
		for _, f := range formats {
			if f.label == l {
				cur = f
			}
		}
		gen()
	})
	sel.SetSelected(cur.label)
	copyBtn := tipButton(i18n.T("common.copy"), i18n.T("gui.tip.copy_clip"), func() {
		a.app.Clipboard().SetContent(text.Text)
		a.setStatus(i18n.T("gui.status.export_copied"))
	})
	saveBtn := tipButton(i18n.T("common.save_dots"), i18n.T("gui.tip.save_file"), func() {
		if cur.dir {
			a.saveStepsTo(cur)
			return
		}
		d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
			if err != nil || w == nil {
				return
			}
			path := w.URI().Path()
			w.Write([]byte(text.Text))
			w.Close()
			if cur.ext == ".sh" {
				os.Chmod(path, 0o755)
			}
			a.setStatus(i18n.T("gui.status.export_saved") + path)
		}, a.win)
		name := "pipeline"
		if a.p.Name != "" {
			name = slug(a.p.Name)
		}
		d.SetFileName(name + cur.ext)
		setDialogDir(d, a.dialogDir())
		d.Resize(fyne.NewSize(820, 560))
		d.Show()
	})
	saveBtn.Importance = widget.HighImportance
	content := container.NewBorder(container.NewBorder(nil, nil, widget.NewLabel(i18n.T("gui.export.format")), container.NewHBox(copyBtn, saveBtn), sel), nil, nil, nil, text)
	d := dialog.NewCustom(i18n.T("gui.toolbar.export"), i18n.T("common.close"), content, a.win)
	d.Resize(fyne.NewSize(900, 620))
	d.Show()
}
