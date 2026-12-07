//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

type rect struct{ x0, y0, x1, y1 float32 }

// overflow cerca i testi più larghi del loro riquadro o tagliati dal
// contenitore che li ritaglia (finestra o scroll).
func overflow(o fyne.CanvasObject, origin fyne.Position, clip rect, vscroll bool, out map[string]bool) {
	overflowH(o, origin, clip, vscroll, false, out)
}

func overflowH(o fyne.CanvasObject, origin fyne.Position, clip rect, vscroll, hscroll bool, out map[string]bool) {
	if o == nil || !o.Visible() {
		return
	}
	pos := origin.Add(o.Position())
	size := o.Size()
	switch w := o.(type) {
	case *GraphView:
		return // il canvas dei nodi si sposta e si ritaglia per scelta
	case *canvas.Text:
		if strings.TrimSpace(w.Text) == "" || size.Width <= 0 {
			return
		}
		tw := fyne.MeasureText(w.Text, w.TextSize, w.TextStyle).Width
		left := pos.X
		switch w.Alignment {
		case fyne.TextAlignCenter:
			left = pos.X + (size.Width-tw)/2
		case fyne.TextAlignTrailing:
			left = pos.X + size.Width - tw
		}
		right := left + tw
		if !hscroll && (right > clip.x1+1 || left < clip.x0-1) {
			out[fmt.Sprintf("%q (largo %.0f, spazio %.0f…%.0f)", w.Text, tw, clip.x0, clip.x1)] = true
		}
		if !vscroll && pos.Y+size.Height > clip.y1+2 {
			out[fmt.Sprintf("%q tagliato in basso", w.Text)] = true
		}
		return
	case *container.Scroll:
		c := clip
		r := rect{pos.X, pos.Y, pos.X + size.Width, pos.Y + size.Height}
		c = rect{max32(c.x0, r.x0), max32(c.y0, r.y0), min32(c.x1, r.x1), min32(c.y1, r.y1)}
		if w.Direction == container.ScrollNone {
			return
		}
		overflowH(w.Content, pos.Subtract(w.Offset), c, vscroll || w.Direction != container.ScrollHorizontalOnly,
			hscroll || w.Direction == container.ScrollBoth || w.Direction == container.ScrollHorizontalOnly, out)
		return
	case *fyne.Container:
		lay := fmt.Sprintf("%T", w.Layout)
		if !strings.Contains(lay, "stack") && !strings.Contains(lay, "padLayout") && !strings.Contains(lay, "dialogLayout") && !hscroll {
			for _, c := range w.Objects {
				if c.Visible() && c.Position().X+c.Size().Width > size.Width+1 && c.Size().Width > 0 && firstText(c) != "" {
					out[fmt.Sprintf("%s esce dal contenitore %s (%.0f > %.0f): %s", describe(c), lay, c.Position().X+c.Size().Width, size.Width, firstText(c))] = true
				}
			}
		}
		for _, c := range w.Objects {
			overflowH(c, pos, clip, vscroll, hscroll, out)
		}
		return
	case fyne.Widget:
		r := test.WidgetRenderer(w)
		r.Layout(size)
		for _, c := range r.Objects() {
			overflowH(c, pos, clip, vscroll, hscroll, out)
		}
	}
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func checkOverflow(t *testing.T, a *App, where string, bad map[string]bool) {
	c := a.win.Canvas()
	s := c.Size()
	full := rect{0, 0, s.Width, s.Height}
	overflow(c.Content(), fyne.NewPos(0, 0), full, false, bad)
	for _, ov := range c.Overlays().List() {
		overflow(ov, fyne.NewPos(0, 0), full, false, bad)
	}
}

// Nessun testo esce dai bordi, in entrambe le lingue e a più dimensioni della finestra.
func TestNoTextOverflow(t *testing.T) {
	defer i18n.SetLang(i18n.Italian)
	t.Setenv("PNS_GALAXY_OFFLINE", "1")
	t.Setenv("PNS_GALAXY_SERVERS", filepath.Join(t.TempDir(), "servers.json"))
	engine.SaveGalaxyServers([]engine.GalaxyServer{{Name: "Laboratory Galaxy server with a long name", URL: "https://galaxy.laboratory.example.org/galaxy"}})
	dir := t.TempDir()
	for _, f := range []string{"auth-esempio.log", "accessi-falliti.pipe.yaml"} {
		b, _ := os.ReadFile(filepath.Join("..", "examples", "it", f))
		os.WriteFile(filepath.Join(dir, f), b, 0o644)
	}
	for _, lang := range []string{i18n.Italian, i18n.English} {
		i18n.SetLang(lang)
		test.NewTempApp(t)
		a := newApp(fyne.CurrentApp(), "test")
		t.Cleanup(a.shutdown)
		min := a.win.Content().MinSize()
		if min.Width > 1280 {
			t.Errorf("%s: la finestra non può essere più stretta di %.0f px", lang, min.Width)
		}
		p, err := engine.Load(filepath.Join(dir, "accessi-falliti.pipe.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		a.load(p, filepath.Join(dir, "accessi-falliti.pipe.yaml"))
		a.run(engine.ModeSample)
		waitRun(t, a)
		for _, sz := range []fyne.Size{{Width: 1280, Height: 760}, {Width: 1480, Height: 900}, {Width: 1920, Height: 1080}} {
			if sz.Width < min.Width {
				sz.Width = min.Width
			}
			a.win.Resize(sz)
			bad := map[string]bool{}
			states := []func(){
				func() { a.selectNode(""); a.renderInspector() },
			}
			for _, n := range a.p.Nodes {
				id := n.ID
				states = append(states, func() { a.selectNode(id) })
			}
			for _, typ := range []string{"foreach", "subpipeline", "merge", "logic", "repeat"} {
				typ := typ
				states = append(states, func() { a.addNode(typ) })
			}
			states = append(states, func() {
				a.placeNode(&engine.Node{Type: engine.TypeSub, Label: "Modulo", Pipeline: "module:filtro@^1.0",
					SetVars: map[string]string{"n": "x", "altro": "1"}})
				a.renderInspector()
			})
			states = append(states, func() {
				// impostazioni con cluster e motore Nextflow
				a.p.Settings.Cluster, a.p.Settings.Executor = engine.ClusterSlurm, engine.ExecNextflow
				a.selectNode("")
				a.renderInspector()
				a.p.Settings.Cluster, a.p.Settings.Executor = "", ""
			})
			for _, split := range []string{engine.SplitSamplesheet, engine.SplitGroups} {
				split := split
				states = append(states, func() {
					a.p.Settings.Cluster = engine.ClusterSlurm
					a.placeNode(&engine.Node{Type: engine.TypeForEach, Split: split, Body: "command", Program: "echo", Key: "regex", KeyRegex: "x", Batch: 10})
					a.renderInspector()
					a.p.Settings.Cluster = ""
				})
			}
			states = append(states, func() { a.selectAll(); a.renderInspector() })
			for _, tab := range []string{"out", "text", "err", "diff", "info"} {
				tab := tab
				states = append(states, func() { a.selectNode("n2"); a.pv.tab = tab; a.pv.update() })
			}
			for _, st := range states {
				st()
				checkOverflow(t, a, "", bad)
			}
			// Finestre di dialogo, una alla volta.
			a.run(engine.ModeFull)
			waitRun(t, a)
			for i, d := range []func(){a.exportDialog, a.scheduleDialog, a.historyDialog, a.importDialog, a.findNodeDialog,
				func() { a.sweepDialog(&a.p.Vars[0]) }, a.check, func() { a.exportDialogFormat("galaxy") }, a.galaxyServersDialog,
				func() { a.nodeWizard("input") }, func() { w := a.nodeWizard("logic"); w.next() }, func() { w := a.nodeWizard("input"); w.node.Source = "command"; w.next() },
				func() { w := a.nodeWizard("repeat"); w.node.Test = "command"; w.next() },
				func() {
					a.regexTester(regexTest{pattern: "ERROR|error", flavor: flavorRE2, apply: func(string, bool) {}})
				}, a.profileDialog, a.compareDialog, func() { a.moduleDialog(func(string) {}) }, a.publishDialog, a.gitDialog, a.examplesDialog, a.aboutDialog,
				func() { a.varProps(&a.p.Vars[0]) }, func() {
					old := *a.p
					old.Nodes = old.Nodes[1:]
					a.showDiff(&old, "prima")
				}} {
				d()
				checkOverflow(t, a, "", bad)
				snap(t, a, fmt.Sprintf("dialog-%s-%.0f-%d.png", lang, sz.Width, i))
				for _, ov := range a.win.Canvas().Overlays().List() {
					a.win.Canvas().Overlays().Remove(ov)
				}
			}
			// Tutorial: ogni passo, con il pannello sopra il canvas.
			p0, path0 := a.p, a.path
			a.dirty = false
			a.startTutorial()
			for i := range tutSteps() {
				a.tut.step = i
				a.tutorialShow()
				checkOverflow(t, a, "", bad)
			}
			snap(t, a, fmt.Sprintf("tutorial-%s-%.0f.png", lang, sz.Width))
			a.stopTutorial()
			a.load(p0, path0)
			a.run(engine.ModeSample)
			waitRun(t, a)
			// Manuale.
			a.showManual()
			mw := a.manualWin
			mw.Resize(fyne.NewSize(900, 640))
			ms := mw.Canvas().Size()
			overflow(mw.Canvas().Content(), fyne.NewPos(0, 0), rect{0, 0, ms.Width, ms.Height}, false, bad)
			mw.Close()
			snap(t, a, fmt.Sprintf("overflow-%s-%.0f.png", lang, sz.Width))
			if len(bad) > 0 {
				var l []string
				for k := range bad {
					l = append(l, k)
				}
				sort.Strings(l)
				t.Errorf("%s %vx%v: testi oltre i bordi:\n  %s", lang, sz.Width, sz.Height, strings.Join(l, "\n  "))
			}
		}
	}
}

func describe(o fyne.CanvasObject) string { return fmt.Sprintf("%T", o) }

// firstText restituisce il primo testo dentro un oggetto, per i messaggi.
func firstText(o fyne.CanvasObject) string {
	var l []string
	texts(o, &l)
	for _, s := range l {
		if strings.TrimSpace(s) != "" {
			return fmt.Sprintf("%q", s)
		}
	}
	return ""
}
