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
	"fyne.io/fyne/v2/theme"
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
	zImport    = "import"
)

type tutStep struct {
	key   string // tut.<key>.title, tut.<key>.text
	zone  string
	done  func(a *App) bool // nil: passo da leggere
	fill  func(a *App)      // scrive i testi già pronti nelle finestre aperte
	apply func(a *App)      // pulsante Inserisci: esegue la modifica descritta
	auto  bool              // al completamento si passa da soli al passo seguente
}

// tutView è un pannello del tutorial: sopra il canvas o in cima a una
// finestra modale aperta durante il tutorial.
type tutView struct {
	box                *fyne.Container
	title, text, count *widget.Label
	next, back, apply  *widget.Button
}

// tutSnap è lo stato all'inizio di un passo: tornando indietro si ripristina.
type tutSnap struct {
	pipe, path, dir string
	dirty           bool
}

type tutorial struct {
	step        int
	panel       *tutView   // pannello sopra il canvas
	views       []*tutView // pannello e pannelli nelle modali
	snaps       map[int]tutSnap
	doneAtEntry bool // il passo era già completo all'ingresso: niente avanzamento automatico
	stop        chan struct{}
}

func firstNode(a *App, typ string) *engine.Node {
	for _, n := range a.p.Nodes {
		if n.Type == typ {
			return n
		}
	}
	return nil
}

// nodeProgram è il nome del programma senza percorso né .exe.
func nodeProgram(n *engine.Node) string {
	return strings.TrimSuffix(filepath.Base(n.Program), ".exe")
}

func programNode(a *App, prog string) *engine.Node {
	for _, n := range a.p.Nodes {
		if n.Type == engine.TypeCommand && nodeProgram(n) == prog {
			return n
		}
	}
	return nil
}

func linked(a *App, from, to *engine.Node) bool {
	if from == nil || to == nil {
		return false
	}
	for _, e := range a.p.Edges {
		if strings.HasPrefix(e.From, from.ID+".") && strings.HasPrefix(e.To, to.ID+".") {
			return true
		}
	}
	return false
}

func (a *App) wizOpen(typ string) bool { return a.wiz != nil && a.wiz.node.Type == typ }

// tutSample sono le righe di log del tutorial.
func tutSample() string { return i18n.T("tut.sample") }

// tutEntries sono i testi che il tutorial scrive nei campi delle finestre
// (variabile, import) quando si aprono.
func tutEntries() map[string]string {
	return map[string]string{
		"var.name":    "pattern",
		"import.line": "sort | uniq -c",
	}
}

const tutFile = "tutorial.pipe.yaml"

func tutSteps() []tutStep {
	input := func(a *App) *engine.Node { return firstNode(a, engine.TypeInput) }
	command := func(a *App) *engine.Node { return firstNode(a, engine.TypeCommand) }
	grep := func(a *App) *engine.Node {
		in, c := input(a), command(a)
		if linked(a, in, c) && nodeProgram(c) == "grep" && len(c.Args) > 0 {
			return c
		}
		return nil
	}
	pattern := func(a *App) *engine.Var {
		for i := range a.p.Vars {
			if a.p.Vars[i].Name == "pattern" {
				return &a.p.Vars[i]
			}
		}
		return nil
	}
	return []tutStep{
		{key: "welcome", zone: zCanvas},
		{key: "input", zone: zPalette, auto: true, done: func(a *App) bool { return a.wizOpen(engine.TypeInput) || input(a) != nil }},
		{key: "source", auto: true, done: func(a *App) bool {
			if a.wizOpen(engine.TypeInput) {
				return a.wiz.step() >= 1 && a.wiz.node.Source == engine.SourceText
			}
			in := input(a)
			return in != nil && in.Source == engine.SourceText
		}},
		{key: "text", zone: zCanvas, auto: true, fill: func(a *App) {
			if a.wizOpen(engine.TypeInput) {
				n := a.wiz.node
				if a.wiz.step() == 1 && n.Source == engine.SourceText && n.Text != tutSample() {
					n.Text = tutSample()
					a.wiz.rebuild()
				}
				return
			}
			if in := input(a); in != nil && in.Source == engine.SourceText && !strings.Contains(in.Text, "ERROR") {
				in.Text = tutSample()
				a.renderInspector()
				a.onEdit(true)
			}
		}, done: func(a *App) bool {
			in := input(a)
			return !a.wizOpen(engine.TypeInput) && in != nil && in.Source == engine.SourceText && strings.Contains(in.Text, "ERROR")
		}},
		{key: "command", zone: zPalette, auto: true, fill: func(a *App) {
			if in := input(a); a.wiz == nil && in != nil && a.selectedNode() == nil && command(a) == nil {
				a.selectNode(in.ID)
			}
		}, done: func(a *App) bool { return a.wizOpen(engine.TypeCommand) || linked(a, input(a), command(a)) }},
		{key: "grep", zone: zCanvas, auto: true, fill: func(a *App) {
			if a.wizOpen(engine.TypeCommand) {
				n := a.wiz.node
				if a.wiz.step() == 0 && strings.TrimSpace(n.Program) == "" {
					n.Program, n.Args = "grep", []string{"ERROR"}
					a.wiz.rebuild()
				}
				return
			}
			if c := command(a); c != nil && nodeProgram(c) == "cat" && len(c.Args) == 0 {
				c.Program, c.Args = "grep", []string{"ERROR"}
				a.renderInspector()
				a.onEdit(true)
			}
		}, done: func(a *App) bool { return !a.wizOpen(engine.TypeCommand) && grep(a) != nil }},
		{key: "preview", zone: zPreview, done: func(a *App) bool {
			c := grep(a)
			if c == nil {
				return false
			}
			r, ok := a.results[c.ID]
			return ok && r.Status == engine.StOK && r.Out != nil && r.Out.Size > 0
		}},
		{key: "variable", zone: zVars, auto: true, done: func(a *App) bool { return a.openDlg["var"] || pattern(a) != nil }},
		{key: "varname", auto: true, done: func(a *App) bool { return !a.openDlg["var"] && pattern(a) != nil }},
		{key: "varuse", zone: zVars, apply: func(a *App) {
			v := pattern(a)
			if v == nil {
				a.p.Vars = append(a.p.Vars, engine.Var{Name: "pattern"})
				v = &a.p.Vars[len(a.p.Vars)-1]
			}
			v.Value = "ERROR"
			if c := grep(a); c != nil {
				c.Args = []string{"{var:pattern}"}
				a.selectNode(c.ID)
			}
			a.renderVars()
			a.renderInspector()
			a.onEdit(true)
		}, done: func(a *App) bool {
			c, v := grep(a), pattern(a)
			return c != nil && v != nil && v.Value != "" && strings.Contains(strings.Join(c.Args, " "), "{var:pattern}")
		}},
		{key: "import", zone: zImport, auto: true, fill: func(a *App) {
			if c := grep(a); c != nil && !a.openDlg["import"] && !a.isSelected(c.ID) {
				a.selectNode(c.ID)
			}
		}, done: func(a *App) bool { return a.openDlg["import"] || programNode(a, "uniq") != nil }},
		{key: "importline", auto: true, done: func(a *App) bool {
			return !a.openDlg["import"] && programNode(a, "uniq") != nil
		}},
		{key: "run", zone: zRun, done: func(a *App) bool {
			n := programNode(a, "uniq")
			if n == nil {
				n = grep(a)
			}
			if n == nil {
				return false
			}
			r, ok := a.results[n.ID]
			return ok && r.Mode == engine.ModeFull && r.Status == engine.StOK
		}},
		{key: "save", zone: zSave, auto: true, done: func(a *App) bool { return a.openDlg["save"] || (a.path != "" && !a.dirty) }},
		{key: "savefile", auto: true, done: func(a *App) bool { return !a.openDlg["save"] && a.path != "" && !a.dirty }},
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
	// la zona evidenziata nel pannello di sinistra deve essere visibile
	if a.leftScroll != nil {
		switch zone {
		case zPalette:
			a.leftScroll.ScrollToTop()
		case zVars:
			a.leftScroll.ScrollToBottom() // le variabili sono in fondo, dopo i modelli
		}
	}
	for z, r := range a.frames {
		if z == zone {
			r.Show()
		} else {
			r.Hide()
		}
		r.Refresh()
	}
}

// newTutView costruisce un pannello del tutorial; inModal: in cima a una
// finestra modale.
func (a *App) newTutView(inModal bool) *tutView {
	v := &tutView{}
	v.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v.text = widget.NewLabel("")
	v.text.Wrapping = fyne.TextWrapWord
	v.count = widget.NewLabel("")
	v.count.Importance = widget.LowImportance
	v.back = widget.NewButtonWithIcon(i18n.T("gui.tutorial.back"), theme.NavigateBackIcon(), func() { a.tutorialGo(-1) })
	v.next = widget.NewButtonWithIcon(i18n.T("gui.tutorial.next"), theme.NavigateNextIcon(), func() { a.tutorialGo(1) })
	v.next.IconPlacement = widget.ButtonIconTrailingText
	v.apply = widget.NewButton(i18n.T("gui.tutorial.apply"), func() { a.tutorialApply() })
	v.apply.Importance = widget.HighImportance
	v.apply.Hide()
	exit := widget.NewButton(i18n.T("gui.tutorial.exit"), a.stopTutorial)
	exit.Importance = widget.LowImportance
	bg := canvas.NewRectangle(colPanel2)
	bg.StrokeColor = colWarn
	bg.StrokeWidth = 2
	bg.CornerRadius = 8
	label := styledText(i18n.T("gui.tutorial.title"), 10, colWarn, fyne.TextStyle{Bold: true})
	head := container.NewBorder(label, nil, nil, container.NewHBox(v.count, exit), v.title)
	buttons := container.NewHBox(v.apply, layout.NewSpacer(), v.back, v.next)
	v.box = container.NewPadded(container.NewStack(bg, container.NewPadded(container.NewVBox(head, v.text, buttons))))
	if a.tut != nil {
		a.tut.views = append(a.tut.views, v)
	}
	return v
}

func (a *App) dropTutView(v *tutView) {
	if a.tut == nil {
		return
	}
	for i, x := range a.tut.views {
		if x == v {
			a.tut.views = append(a.tut.views[:i], a.tut.views[i+1:]...)
			return
		}
	}
}

// tutorialPanel costruisce il pannello (nascosto) sopra il canvas.
func (a *App) tutorialPanel() fyne.CanvasObject {
	a.tut = &tutorial{}
	a.tut.panel = a.newTutView(false)
	a.tut.panel.box.Hide()
	return a.tut.panel.box
}

// startTutorial apre una pipeline vuota e mostra il primo passo.
func (a *App) startTutorial() {
	start := func() {
		a.closeModals()
		a.showInspector()
		p := &engine.Pipeline{Version: engine.FormatVersion, Dir: a.cwd, Settings: &engine.Settings{}}
		a.load(p, "")
		a.trusted = true
		a.live.SetChecked(true)
		a.tut.step = 0
		a.tut.snaps = map[int]tutSnap{}
		a.tut.panel.box.Show()
		a.graphArea.Refresh()
		a.tutorialEnter()
		if a.tut.stop == nil && !syncUI {
			a.tut.stop = make(chan struct{})
			stop := a.tut.stop
			go func() {
				t := time.NewTicker(250 * time.Millisecond)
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
	a.tut.panel.box.Hide()
	// i pannelli nelle modali aperte restano fino alla chiusura: si nascondono
	for _, v := range a.tut.views {
		if v != a.tut.panel {
			v.box.Hide()
		}
	}
	a.graphArea.Refresh()
	a.highlight("")
}

func (a *App) tutorialActive() bool {
	return a.tut != nil && a.tut.panel != nil && a.tut.panel.box.Visible()
}

// tutorialGo passa al passo seguente (d = 1) o precedente (d = -1); tornando
// indietro si chiudono le finestre aperte e si annulla quanto fatto nel passo
// di arrivo e in quelli successivi.
func (a *App) tutorialGo(d int) {
	steps := tutSteps()
	to := a.tut.step + d
	if to >= len(steps) {
		a.stopTutorial()
		return
	}
	if to < 0 {
		to = 0
	}
	if d < 0 {
		a.closeModals()
		if s, ok := a.tut.snaps[to]; ok {
			a.tutorialRestore(s)
		}
	}
	a.tut.step = to
	a.tutorialEnter()
}

func (a *App) tutorialSnapshot() tutSnap {
	return tutSnap{pipe: a.snapshot(), path: a.path, dir: a.p.Dir, dirty: a.dirty}
}

func (a *App) tutorialRestore(s tutSnap) {
	if a.snapshot() != s.pipe {
		a.restore(s.pipe)
	}
	a.path, a.p.Dir, a.dirty = s.path, s.dir, s.dirty
	a.updateTitle()
}

// tutorialEnter registra lo stato all'inizio del passo e lo mostra.
func (a *App) tutorialEnter() {
	a.tut.snaps[a.tut.step] = a.tutorialSnapshot()
	s := tutSteps()[a.tut.step]
	if s.fill != nil {
		s.fill(a)
	}
	a.tut.doneAtEntry = s.done != nil && s.done(a)
	a.tutorialShow()
}

// tutorialShow mostra il passo attuale in tutti i pannelli.
func (a *App) tutorialShow() {
	for _, v := range a.tut.views {
		a.tutorialShowView(v)
	}
	a.highlight(tutSteps()[a.tut.step].zone)
	a.tutorialCheck()
	relayout(a.graphArea)
	for _, st := range a.modals {
		if st.tut != nil && st.body != nil {
			relayout(st.body)
		}
	}
}

func (a *App) tutorialShowView(v *tutView) {
	steps := tutSteps()
	s := steps[a.tut.step]
	v.title.SetText(i18n.T("tut." + s.key + ".title"))
	v.text.SetText(i18n.T("tut." + s.key + ".text"))
	v.count.SetText(fmt.Sprintf(i18n.T("gui.tutorial.count"), a.tut.step+1, len(steps)))
	if a.tut.step == 0 {
		v.back.Disable()
	} else {
		v.back.Enable()
	}
	if s.apply != nil {
		v.apply.Show()
	} else {
		v.apply.Hide()
	}
	a.tutorialNextButton(v, s)
	v.box.Refresh() // i testi cambiano misura: si ridispone il pannello
}

// tutorialApply esegue la modifica del passo (pulsante Inserisci).
func (a *App) tutorialApply() {
	if !a.tutorialActive() {
		return
	}
	if s := tutSteps()[a.tut.step]; s.apply != nil {
		s.apply(a)
		a.tutorialCheck()
	}
}

func (a *App) tutorialNextButton(v *tutView, s tutStep) {
	done := s.done == nil || s.done(a)
	last := a.tut.step == len(tutSteps())-1
	switch {
	case last:
		v.next.SetText(i18n.T("gui.tutorial.finish"))
		v.next.Enable()
		v.next.Importance = widget.HighImportance
	case s.done == nil:
		v.next.SetText(i18n.T("gui.tutorial.next"))
		v.next.Enable()
		v.next.Importance = widget.HighImportance
	case done:
		v.next.SetText("✓ " + i18n.T("gui.tutorial.next"))
		v.next.Enable()
		v.next.Importance = widget.HighImportance
	default:
		v.next.SetText(i18n.T("gui.tutorial.next"))
		v.next.Disable()
		v.next.Importance = widget.MediumImportance
	}
	v.next.Refresh()
}

// tutorialCheck scrive i testi già pronti nelle finestre aperte e controlla
// se il passo è completato: il pulsante Avanti si attiva oppure, nei passi
// che accompagnano le finestre modali, si passa da soli al seguente.
func (a *App) tutorialCheck() {
	if !a.tutorialActive() {
		return
	}
	s := tutSteps()[a.tut.step]
	if s.fill != nil {
		s.fill(a)
	}
	done := s.done != nil && s.done(a)
	if s.auto && done && !a.tut.doneAtEntry {
		a.tutorialGo(1)
		return
	}
	if !done {
		a.tut.doneAtEntry = false // da qui il completamento fa avanzare
	}
	for _, v := range a.tut.views {
		a.tutorialNextButton(v, s)
	}
}

// tutEntry scrive in un campo di una finestra appena aperta il testo che il
// tutorial prevede (id: var.name, import.line).
func (a *App) tutEntry(id string, e *widget.Entry) {
	if !a.tutorialActive() {
		return
	}
	if t, ok := tutEntries()[id]; ok {
		e.SetText(t)
	}
}

// dlgOpened e dlgClosed seguono le finestre usate dal tutorial.
func (a *App) dlgOpened(kind string) {
	if a.openDlg == nil {
		a.openDlg = map[string]bool{}
	}
	a.openDlg[kind] = true
	a.tutorialCheck()
}

func (a *App) dlgClosed(kind string) {
	delete(a.openDlg, kind)
	a.tutorialCheck()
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
