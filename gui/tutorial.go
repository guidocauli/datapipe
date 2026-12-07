//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Tutorial interattivo: una pipeline costruita passo per passo. Un pannello
// sopra il canvas spiega il passo; la zona dell'interfaccia da usare ha una
// cornice ambra (solo il bordo: non copre niente); il passo si completa da
// solo quando la pipeline è come richiesto.
package gui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

const prefTutorialOffered = "tutorial.offered"

// zone dell'interfaccia che un passo può evidenziare
const (
	zPalette   = "palette"
	zCanvas    = "canvas"
	zInspector = "inspector"
	zPreview   = "preview"
	zVars      = "vars"
	zRun       = "run"
	zSave      = "save"
)

type tutStep struct {
	key  string // tut.<key>.title, tut.<key>.text
	zone string
	done func(a *App) bool // nil: passo da leggere
}

type tutorial struct {
	step  int
	box   *fyne.Container
	title *widget.Label
	text  *widget.Label
	count *widget.Label
	next  *widget.Button
	back  *widget.Button
	stop  chan struct{}
}

func firstNode(a *App, typ string) *engine.Node {
	for _, n := range a.p.Nodes {
		if n.Type == typ {
			return n
		}
	}
	return nil
}

func tutSteps() []tutStep {
	input := func(a *App) *engine.Node { return firstNode(a, engine.TypeInput) }
	command := func(a *App) *engine.Node { return firstNode(a, engine.TypeCommand) }
	return []tutStep{
		{key: "welcome", zone: zCanvas},
		{key: "input", zone: zPalette, done: func(a *App) bool { return input(a) != nil }},
		{key: "text", zone: zInspector, done: func(a *App) bool {
			n := input(a)
			return n != nil && n.Source == engine.SourceText && strings.Count(strings.TrimSpace(n.Text), "\n") >= 1
		}},
		{key: "command", zone: zPalette, done: func(a *App) bool {
			in, c := input(a), command(a)
			if in == nil || c == nil {
				return false
			}
			for _, e := range a.p.Edges {
				if strings.HasPrefix(e.From, in.ID+".") && strings.HasPrefix(e.To, c.ID+".") {
					return true
				}
			}
			return false
		}},
		{key: "grep", zone: zInspector, done: func(a *App) bool {
			c := command(a)
			return c != nil && strings.TrimSuffix(filepath.Base(c.Program), ".exe") == "grep" && len(c.Args) > 0
		}},
		{key: "preview", zone: zPreview, done: func(a *App) bool {
			c := command(a)
			if c == nil {
				return false
			}
			r, ok := a.results[c.ID]
			return ok && r.Status == engine.StOK && r.Out != nil && r.Out.Size > 0
		}},
		{key: "variable", zone: zVars, done: func(a *App) bool {
			c := command(a)
			return c != nil && len(a.p.Vars) > 0 && strings.Contains(strings.Join(c.Args, " "), "{var:")
		}},
		{key: "run", zone: zRun, done: func(a *App) bool {
			c := command(a)
			if c == nil {
				return false
			}
			r, ok := a.results[c.ID]
			return ok && r.Mode == engine.ModeFull && r.Status == engine.StOK
		}},
		{key: "save", zone: zSave, done: func(a *App) bool { return a.path != "" && !a.dirty }},
		{key: "end", zone: ""},
	}
}

// frame è la cornice di evidenziazione di una zona: un rettangolo con solo
// il bordo, sopra la zona, che non riceve clic.
func (a *App) frame(zone string, o fyne.CanvasObject) fyne.CanvasObject {
	r := canvas.NewRectangle(nil)
	r.FillColor = nil
	r.StrokeColor = colWarn
	r.StrokeWidth = 3
	r.CornerRadius = 6
	r.Hide()
	if a.frames == nil {
		a.frames = map[string]*canvas.Rectangle{}
	}
	a.frames[zone] = r
	return container.NewStack(o, r)
}

func (a *App) highlight(zone string) {
	for z, r := range a.frames {
		if z == zone {
			r.Show()
		} else {
			r.Hide()
		}
		r.Refresh()
	}
}

// tutorialPanel costruisce il pannello (nascosto) sopra il canvas.
func (a *App) tutorialPanel() fyne.CanvasObject {
	t := &tutorial{}
	t.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	t.text = widget.NewLabel("")
	t.text.Wrapping = fyne.TextWrapWord
	t.count = widget.NewLabel("")
	t.count.Importance = widget.LowImportance
	t.back = widget.NewButton(i18n.T("gui.tutorial.back"), func() { a.tutorialGo(-1) })
	t.next = widget.NewButton(i18n.T("gui.tutorial.next"), func() { a.tutorialGo(1) })
	exit := widget.NewButton(i18n.T("gui.tutorial.exit"), a.stopTutorial)
	exit.Importance = widget.LowImportance
	bg := canvas.NewRectangle(colPanel2)
	bg.StrokeColor = colWarn
	bg.StrokeWidth = 1
	bg.CornerRadius = 8
	head := container.NewBorder(nil, nil, nil, container.NewHBox(t.count, exit), t.title)
	buttons := container.NewHBox(layout.NewSpacer(), t.back, t.next)
	t.box = container.NewPadded(container.NewStack(bg, container.NewPadded(container.NewVBox(head, t.text, buttons))))
	t.box.Hide()
	a.tut = t
	return t.box
}

// startTutorial apre una pipeline vuota e mostra il primo passo.
func (a *App) startTutorial() {
	start := func() {
		p := &engine.Pipeline{Version: engine.FormatVersion, Dir: a.cwd, Settings: &engine.Settings{}}
		a.load(p, "")
		a.trusted = true
		a.live.SetChecked(true)
		a.tut.step = 0
		a.tut.box.Show()
		a.graphArea.Refresh()
		a.tutorialShow()
		if a.tut.stop == nil && !syncUI {
			a.tut.stop = make(chan struct{})
			stop := a.tut.stop
			go func() {
				t := time.NewTicker(400 * time.Millisecond)
				defer t.Stop()
				for {
					select {
					case <-stop:
						return
					case <-t.C:
						fyne.Do(a.tutorialCheck)
					}
				}
			}()
		}
	}
	if a.dirty {
		dialog.ShowConfirm(i18n.T("gui.tutorial.title"), i18n.T("gui.tutorial.unsaved"), func(ok bool) {
			if ok {
				start()
			}
		}, a.win)
		return
	}
	start()
}

func (a *App) stopTutorial() {
	if a.tut == nil {
		return
	}
	if a.tut.stop != nil {
		close(a.tut.stop)
		a.tut.stop = nil
	}
	a.tut.box.Hide()
	a.graphArea.Refresh()
	a.highlight("")
}

func (a *App) tutorialActive() bool { return a.tut != nil && a.tut.box.Visible() }

func (a *App) tutorialGo(d int) {
	steps := tutSteps()
	a.tut.step += d
	if a.tut.step >= len(steps) {
		a.stopTutorial()
		return
	}
	if a.tut.step < 0 {
		a.tut.step = 0
	}
	a.tutorialShow()
}

// tutorialShow mostra il passo attuale.
func (a *App) tutorialShow() {
	steps := tutSteps()
	s := steps[a.tut.step]
	a.tut.title.SetText(i18n.T("tut." + s.key + ".title"))
	a.tut.text.SetText(i18n.T("tut." + s.key + ".text"))
	a.tut.count.SetText(fmt.Sprintf(i18n.T("gui.tutorial.count"), a.tut.step+1, len(steps)))
	if a.tut.step == 0 {
		a.tut.back.Disable()
	} else {
		a.tut.back.Enable()
	}
	if a.tut.step == len(steps)-1 {
		a.tut.next.SetText(i18n.T("gui.tutorial.finish"))
	} else {
		a.tut.next.SetText(i18n.T("gui.tutorial.next"))
	}
	a.highlight(s.zone)
	a.tutorialCheck()
	a.tut.box.Refresh() // i testi cambiano misura: si ridispone il pannello
	a.graphArea.Refresh()
}

// tutorialCheck controlla se il passo attuale è completato: il pulsante
// Avanti si attiva e si mette in evidenza.
func (a *App) tutorialCheck() {
	if !a.tutorialActive() {
		return
	}
	s := tutSteps()[a.tut.step]
	done := s.done == nil || s.done(a)
	switch {
	case s.done == nil:
		a.tut.next.Enable()
		a.tut.next.Importance = widget.HighImportance
	case done:
		a.tut.next.Enable()
		a.tut.next.Importance = widget.HighImportance
		if !strings.HasPrefix(a.tut.next.Text, "✓") {
			a.tut.next.SetText("✓ " + i18n.T("gui.tutorial.next"))
		}
	default:
		a.tut.next.Disable()
		a.tut.next.Importance = widget.MediumImportance
	}
	a.tut.next.Refresh()
}

// offerTutorial propone il tutorial al primo avvio.
func (a *App) offerTutorial() {
	pr := a.app.Preferences()
	if pr.Bool(prefTutorialOffered) {
		return
	}
	pr.SetBool(prefTutorialOffered, true)
	dialog.ShowConfirm(i18n.T("gui.tutorial.title"), i18n.T("gui.tutorial.offer"), func(ok bool) {
		if ok {
			a.startTutorial()
		}
	}, a.win)
}
