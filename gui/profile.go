//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ripresa dei run interrotti e profilo del run (diagramma di Gantt).
package gui

import (
	"fmt"
	"image/color"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

var (
	iconResume  = svgIcon("fast_forward", "M4 18l8.5-6L4 6v12zm9-12v12l8.5-6L13 6z")
	iconProfile = svgIcon("align_horizontal_left", "M4 22H2V2h2v20zM22 7H6v3h16V7zm-6 7H6v3h10v-3z")
)

// updateResumeButton mostra "Riprendi" se c'è un run interrotto da riprendere.
func (a *App) updateResumeButton() {
	if a.resumeBtn == nil {
		return
	}
	if a.path != "" && (a.p == nil || a.p.Settings == nil || !a.p.Settings.NoCheckpoint) && engine.HasCheckpoint(a.path) {
		a.resumeBtn.Show()
	} else {
		a.resumeBtn.Hide()
	}
}

// resumeRun riprende il run completo interrotto: i nodi già riusciti non si
// rieseguono (neppure quelli con effetti collaterali).
func (a *App) resumeRun() {
	if a.path == "" || !engine.HasCheckpoint(a.path) {
		a.updateResumeButton()
		return
	}
	c, err := engine.OpenCheckpoint(a.path)
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	nodes, last := c.Info()
	msg := widget.NewLabel(fmt.Sprintf(i18n.T("gui.resume.confirm"), nodes, last.Format("02/01/2006 15:04")))
	msg.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(i18n.T("gui.toolbar.resume"), i18n.T("gui.resume.do"), i18n.T("common.cancel"), msg, func(ok bool) {
		if ok {
			a.resume = true
			a.run(engine.ModeFull)
		}
	}, a.win)
	d.Resize(fyne.NewSize(540, 220))
	d.Show()
}

// currentProfile è il profilo dell'ultimo run mostrato nel canvas.
func (a *App) currentProfile() []engine.ProfileRow {
	var rows []engine.ProfileRow
	for _, n := range a.p.Nodes {
		r, ok := a.results[n.ID]
		if !ok {
			continue
		}
		switch r.Status {
		case engine.StOK, engine.StError, engine.StCancelled:
		default:
			continue
		}
		rows = append(rows, engine.ProfileRow{Node: n.ID, Label: nodeTitle(n), Status: r.Status, Start: r.Start, Dur: r.Duration,
			CPU: r.CPU, MaxRSS: r.MaxRSS, Cores: r.Cores, Cached: r.Cached, Resumd: r.Resumed})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Start < rows[j].Start })
	return rows
}

func (a *App) profileDialog() {
	rows := a.currentProfile()
	if len(rows) == 0 {
		dialog.ShowInformation(i18n.T("gui.profile.title"), i18n.T("gui.profile.empty"), a.win)
		return
	}
	a.showProfile(i18n.T("gui.profile.title")+" — "+a.runWhat, rows, true)
}

// showProfile mostra il diagramma di Gantt del run con tempi, CPU, memoria e
// core di ogni nodo. selectable: un clic sul nome seleziona il nodo nel canvas.
func (a *App) showProfile(title string, rows []engine.ProfileRow, selectable bool) {
	var end, cpu float64
	var peak int64
	for _, r := range rows {
		if e := r.Start + r.Dur; e > end {
			end = e
		}
		cpu += r.CPU
		if r.MaxRSS > peak {
			peak = r.MaxRSS
		}
	}
	if end <= 0 {
		end = 1
	}
	head := func(s string) *widget.Label {
		l := widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		return l
	}
	grid := container.New(&profileLayout{},
		head(i18n.T("eng.prof.node")), head(i18n.T("eng.prof.timeline")), head(i18n.T("eng.prof.time")), head("CPU"), head("RSS"), head(i18n.T("eng.prof.cores")))
	var d dialog.Dialog
	for _, r := range rows {
		r := r
		var name fyne.CanvasObject
		if selectable {
			b := widget.NewButton(r.Label, func() {
				a.selectNode(r.Node)
				if d != nil {
					d.Hide()
				}
			})
			b.Alignment = widget.ButtonAlignLeading
			b.Importance = widget.LowImportance
			name = b
		} else {
			l := widget.NewLabel(r.Label)
			l.Truncation = fyne.TextTruncateEllipsis
			name = l
		}
		col := colOK
		switch {
		case r.Status == engine.StError:
			col = colErr
		case r.Status == engine.StCancelled:
			col = colMuted
		case r.Cached || r.Resumd:
			col = colOKDim
		}
		bar := newGanttBar(r.Start/end, (r.Start+r.Dur)/end, col)
		dur := engine.FmtMillis(r.Dur)
		switch {
		case r.Resumd:
			dur = i18n.T("gui.profile.resumed")
		case r.Cached:
			dur = i18n.T("gui.profile.cached")
		}
		cpuTxt, rss, cores := "", "", ""
		if r.CPU > 0 {
			cpuTxt = engine.FmtMillis(r.CPU)
		}
		if r.MaxRSS > 0 {
			rss = fmtSize(int(r.MaxRSS))
		}
		if r.Cores > 0 {
			cores = fmt.Sprint(r.Cores)
		}
		grid.Add(name)
		grid.Add(bar)
		for _, s := range []string{dur, cpuTxt, rss, cores} {
			l := widget.NewLabel(s)
			l.Alignment = fyne.TextAlignTrailing
			grid.Add(l)
		}
	}
	peakTxt := "—"
	if peak > 0 {
		peakTxt = fmtSize(int(peak))
	}
	summary := widget.NewLabel(fmt.Sprintf(i18n.T("gui.profile.summary"), engine.FmtMillis(end), engine.FmtMillis(cpu), cpu/end, peakTxt))
	summary.Wrapping = fyne.TextWrapWord
	note := widget.NewLabel(i18n.T("gui.profile.note"))
	note.Wrapping = fyne.TextWrapWord
	note.Importance = widget.LowImportance
	body := container.NewBorder(summary, note, nil, nil, container.NewVScroll(grid))
	d = dialog.NewCustom(title, i18n.T("common.close"), body, a.win)
	d.Resize(fyne.NewSize(980, 560))
	d.Show()
}

// profileLayout dispone le celle a sei colonne: nome, barra (larghezza
// variabile), durata, CPU, memoria, core.
type profileLayout struct{}

var profileCols = [6]float32{200, 0, 80, 80, 90, 56}

func (profileLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	rows := (len(objs) + 5) / 6
	h := float32(0)
	for i := 0; i < rows; i++ {
		h += rowHeight(objs, i)
	}
	w := float32(240)
	for _, c := range profileCols {
		w += c
	}
	return fyne.NewSize(w, h)
}

func rowHeight(objs []fyne.CanvasObject, row int) float32 {
	h := float32(0)
	for c := 0; c < 6 && row*6+c < len(objs); c++ {
		if m := objs[row*6+c].MinSize().Height; m > h {
			h = m
		}
	}
	return h
}

func (profileLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	fixed := float32(0)
	for _, c := range profileCols {
		fixed += c
	}
	barW := size.Width - fixed
	if barW < 120 {
		barW = 120
	}
	y := float32(0)
	for row := 0; row*6 < len(objs); row++ {
		h := rowHeight(objs, row)
		x := float32(0)
		for c := 0; c < 6 && row*6+c < len(objs); c++ {
			w := profileCols[c]
			if c == 1 {
				w = barW
			}
			o := objs[row*6+c]
			o.Move(fyne.NewPos(x, y))
			o.Resize(fyne.NewSize(w, h))
			x += w
		}
		y += h
	}
}

// ganttBar disegna una barra tra le frazioni a e z della larghezza.
type ganttBar struct {
	widget.BaseWidget
	a, z float64
	col  color.Color
}

func newGanttBar(a, z float64, col color.Color) *ganttBar {
	g := &ganttBar{a: a, z: z, col: col}
	g.ExtendBaseWidget(g)
	return g
}

func (g *ganttBar) CreateRenderer() fyne.WidgetRenderer {
	track := canvas.NewRectangle(color.NRGBA{R: 0x88, G: 0x92, B: 0xa2, A: 0x26})
	track.CornerRadius = 3
	bar := canvas.NewRectangle(g.col)
	bar.CornerRadius = 3
	return &ganttRenderer{g: g, track: track, bar: bar}
}

type ganttRenderer struct {
	g          *ganttBar
	track, bar *canvas.Rectangle
}

func (r *ganttRenderer) Layout(size fyne.Size) {
	h := size.Height * 0.5
	y := (size.Height - h) / 2
	r.track.Move(fyne.NewPos(0, y))
	r.track.Resize(fyne.NewSize(size.Width, h))
	x0 := float32(r.g.a) * size.Width
	w := float32(r.g.z-r.g.a) * size.Width
	if w < 3 {
		w = 3
	}
	if x0+w > size.Width {
		x0 = size.Width - w
	}
	r.bar.Move(fyne.NewPos(x0, y))
	r.bar.Resize(fyne.NewSize(w, h))
}

func (r *ganttRenderer) MinSize() fyne.Size           { return fyne.NewSize(120, 22) }
func (r *ganttRenderer) Refresh()                     { r.bar.FillColor = r.g.col; r.bar.Refresh() }
func (r *ganttRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.track, r.bar} }
func (r *ganttRenderer) Destroy()                     {}
