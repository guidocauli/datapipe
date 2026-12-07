//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Pannello anteprima: output, errori e dettagli del nodo selezionato.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"image/color"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

type preview struct {
	a     *App
	obj   fyne.CanvasObject
	title *widget.Label
	head  *fyne.Container
	chips *fyne.Container
	tabs  map[string]*widget.Button
	tab   string
	body  *widget.TextGrid
	extra *fyne.Container // viste alternative (tabella, JSON…)
	hints *fyne.Container // spiegazione dell'errore e correzioni
	last  string
}

func newPreview(a *App) *preview {
	p := &preview{a: a, tab: "out", tabs: map[string]*widget.Button{}}
	p.title = widget.NewLabelWithStyle(i18n.T("gui.preview.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	p.title.Truncation = fyne.TextTruncateEllipsis
	p.chips = newFlow()
	tabBox := container.NewHBox()
	for _, t := range p.tabNames() {
		t := t
		b := widget.NewButton(t[1], func() { p.tab = t[0]; p.update() })
		b.Importance = widget.LowImportance
		p.tabs[t[0]] = b
		tabBox.Add(b)
	}
	p.body = widget.NewTextGrid()
	p.body.Scroll = fyne.ScrollBoth
	p.extra = container.NewStack(p.body)
	// Titolo e schede su una riga (il titolo si accorcia), le etichette sotto,
	// disposte su più righe se non stanno in una.
	p.hints = container.NewVBox()
	head := container.NewVBox(container.NewBorder(nil, nil, nil, tabBox, p.title), container.New(&padLayout{h: 8, v: 0}, p.chips), p.hints)
	p.head = head
	bg := canvas.NewRectangle(colInput)
	p.obj = container.NewBorder(container.NewVBox(head, widget.NewSeparator()), nil, nil, nil,
		container.NewStack(bg, p.extra))
	return p
}

func (p *preview) tabNames() [][2]string {
	return [][2]string{{"out", i18n.T("gui.preview.tab_output")}, {"raw", i18n.T("gui.preview.tab_text")}, {"err", i18n.T("gui.preview.tab_errors")}, {"diff", i18n.T("gui.preview.tab_compare")}, {"info", i18n.T("gui.preview.tab_details")}}
}

func chip(text string, col color.Color) fyne.CanvasObject {
	bg := canvas.NewRectangle(colPanel2)
	bg.CornerRadius = 9
	bg.StrokeColor = col
	bg.StrokeWidth = 1
	t := styledText(text, 11, col, fyne.TextStyle{})
	return container.NewStack(bg, container.New(&padLayout{h: 8, v: 2}, t))
}

// padLayout aggiunge un margine orizzontale e verticale fisso.
type padLayout struct{ h, v float32 }

func (l *padLayout) Layout(objs []fyne.CanvasObject, s fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.NewPos(l.h, l.v))
		o.Resize(fyne.NewSize(s.Width-2*l.h, s.Height-2*l.v))
	}
}

func (l *padLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	var m fyne.Size
	for _, o := range objs {
		m = m.Max(o.MinSize())
	}
	return fyne.NewSize(m.Width+2*l.h, m.Height+2*l.v)
}

func (p *preview) setBody(s string) {
	if s == p.last {
		return
	}
	p.last = s
	p.body.SetText(s)
}

func (p *preview) update() {
	a := p.a
	for k, b := range p.tabs {
		if k == p.tab {
			b.Importance = widget.MediumImportance
		} else {
			b.Importance = widget.LowImportance
		}
		b.Refresh()
	}
	p.chips.RemoveAll()
	p.hints.RemoveAll()
	p.showText()
	n := a.selectedNode()
	if n == nil {
		p.title.SetText(i18n.T("gui.preview.title"))
		p.head.Refresh()
		p.setBody(i18n.T("gui.preview.pick_node"))
		return
	}
	p.title.SetText(nodeTitle(n))
	p.head.Refresh()
	r, ok := a.results[n.ID]
	if !ok {
		if a.trusted {
			p.setBody(i18n.T("gui.preview.no_result"))
		} else {
			p.setBody(i18n.T("gui.preview.suspended"))
		}
		return
	}
	stCol := color.Color(colMuted)
	switch r.Status {
	case engine.StOK:
		stCol = colOK
	case engine.StError, engine.StBlocked:
		stCol = colErr
	case engine.StWaiting:
		stCol = colWarn
	case engine.StRunning:
		stCol = colRun
	}
	p.chips.Add(chip(engine.StatusText(r.Status), stCol))
	if r.Mode == engine.ModeFull {
		p.chips.Add(chip(i18n.T("gui.run.full"), colMuted))
	} else {
		p.chips.Add(chip(i18n.T("gui.run.preview"), colMuted))
	}
	if r.Sample {
		p.chips.Add(chip(i18n.T("gui.chip.sample"), colWarn))
	}
	if r.Partial {
		p.chips.Add(chip(i18n.T("gui.chip.partial"), colWarn))
	}
	if r.Cached {
		p.chips.Add(chip(i18n.T("gui.chip.cached"), colMuted))
	}
	if r.Resumed {
		p.chips.Add(chip(i18n.T("gui.chip.resumed"), colMuted))
	}
	if r.Iterations > 0 {
		p.chips.Add(chip(i18n.T("gui.chip.iterations", r.Iterations), colMuted))
	}
	if r.Attempt > 1 {
		p.chips.Add(chip(i18n.T("gui.chip.attempt", r.Attempt), colWarn))
	}
	if r.Job != "" {
		p.chips.Add(chip(r.Job, colRun))
	}
	if r.MaxRSS > 0 && r.Mode == engine.ModeFull {
		p.chips.Add(chip("RSS "+fmtSize(int(r.MaxRSS)), colMuted))
	}
	if strings.HasPrefix(r.Message, i18n.T("eng.msg.parallel_prefix")) {
		p.chips.Add(chip(strings.SplitN(r.Message, ",", 2)[0], colRun))
	}
	if strings.HasPrefix(r.Message, i18n.T("eng.msg.streaming")) {
		p.chips.Add(chip(i18n.T("gui.chip.streaming"), colRun))
	}
	if r.Branch != "" {
		b := i18n.T("common.false")
		if r.Branch == "true" {
			b = i18n.T("common.true")
		}
		p.chips.Add(chip(i18n.T("gui.node.branch")+b, colMuted))
	}
	if n.Type == engine.TypeCommand || n.Type == engine.TypeScript || (n.Type == engine.TypeCondition && n.Test == "command") {
		c := color.Color(colMuted)
		if r.Status == engine.StError {
			c = colErr
		}
		p.chips.Add(chip(fmt.Sprintf("exit %d", r.ExitCode), c))
	}
	if r.Status != engine.StRunning {
		f := "%.0f ms"
		if r.Duration < 10 {
			f = "%.1f ms"
		}
		p.chips.Add(chip(fmt.Sprintf(f, r.Duration), colMuted))
	}
	if r.Out != nil {
		p.chips.Add(chip(fmt.Sprintf(i18n.T("gui.preview.lines"), fmtSize(r.Out.Size), r.Out.Lines), colMuted))
	}
	if a.stale[n.ID] {
		p.chips.Add(chip(i18n.T("gui.chip.updating"), colRun))
	}
	p.showHints(n, r)
	p.chips.Refresh()
	p.head.Refresh()
	// l'altezza delle etichette può cambiare: il bordo ridistribuisce lo spazio
	if p.obj != nil {
		p.obj.Refresh()
	}

	switch p.tab {
	case "info":
		var lines []string
		lines = append(lines, i18n.T("gui.details.status")+engine.StatusText(r.Status))
		if r.Message != "" {
			lines = append(lines, i18n.T("gui.details.message")+r.Message)
		}
		if len(r.Active) > 0 {
			var ports []string
			for k := range r.Active {
				ports = append(ports, portLabel(k))
			}
			sort.Strings(ports)
			lines = append(lines, i18n.T("gui.details.active")+strings.Join(ports, ", "))
		}
		lines = append(lines, "", i18n.T("gui.details.config"), summary(n))
		if n.HasEffects() {
			lines = append(lines, "", i18n.T("gui.details.effects"))
		}
		lines = append(lines, a.infoExtra(n, r)...)
		p.setBody(strings.Join(lines, "\n"))
		return
	case "err":
		p.setBody(previewText(r.Err, r.Message, i18n.T("gui.preview.stderr_empty")))
		return
	case "raw":
		p.setBody(previewText(r.Out, r.Message, i18n.T("gui.preview.no_output")))
		return
	}
	if p.showView(n, r) {
		return
	}
	p.setBody(previewText(r.Out, r.Message, i18n.T("gui.preview.no_output")))
}

func previewText(pv *engine.Preview, msg, empty string) string {
	if pv == nil || (pv.Size == 0 && pv.Text == "") {
		if msg != "" {
			return msg
		}
		return empty
	}
	t := strings.ReplaceAll(pv.Text, "\t", "    ")
	if pv.Truncated {
		t += fmt.Sprintf(i18n.T("gui.preview.shown_first"), fmtSize(pv.Size))
	}
	return t
}

// showText riporta il pannello alla vista testuale.
func (p *preview) showText() {
	if len(p.extra.Objects) != 1 || p.extra.Objects[0] != p.body {
		p.extra.Objects = []fyne.CanvasObject{p.body}
		p.extra.Refresh()
	}
}

// showHints spiega l'errore del nodo e propone le correzioni con un clic.
func (p *preview) showHints(n *engine.Node, r engine.Result) {
	if r.Status != engine.StError && r.Status != engine.StBlocked {
		return
	}
	stderr := ""
	if r.Err != nil {
		stderr = r.Err.Text
	}
	timeout := 10.0
	if p.a.p.Settings != nil && p.a.p.Settings.Timeout > 0 {
		timeout = p.a.p.Settings.Timeout
	}
	hs := engine.Explain(n, r, stderr, timeout)
	if len(hs) == 0 {
		return
	}
	box := container.NewVBox()
	for _, h := range hs {
		h := h
		l := widget.NewLabel("💡 " + h.Text)
		l.Wrapping = fyne.TextWrapWord
		var row fyne.CanvasObject = l
		if h.Fix != "" {
			b := widget.NewButton(h.Label, func() {
				if engine.ApplyFix(n, h.Fix, h.Arg) {
					p.a.onEdit(true)
					p.a.renderInspector()
					p.a.setStatus(h.Label + ": " + nodeTitle(n))
				}
			})
			b.Importance = widget.HighImportance
			row = container.NewBorder(nil, nil, nil, container.NewVBox(b), l)
		}
		box.Add(row)
	}
	bg := canvas.NewRectangle(colPanel2)
	bg.CornerRadius = 8
	bg.StrokeColor = colWarn
	bg.StrokeWidth = 1
	p.hints.Add(container.NewPadded(container.NewStack(bg, container.NewPadded(box))))
}
