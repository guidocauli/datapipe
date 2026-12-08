//go:build !nogui

package gui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// findIn cerca nell'albero di o il primo oggetto che soddisfa f.
func findIn(o fyne.CanvasObject, f func(fyne.CanvasObject) bool) fyne.CanvasObject {
	if o == nil {
		return nil
	}
	if f(o) {
		return o
	}
	var kids []fyne.CanvasObject
	switch v := o.(type) {
	case *fyne.Container:
		kids = v.Objects
	case fyne.Widget:
		kids = test.WidgetRenderer(v).Objects()
	}
	for _, k := range kids {
		if r := findIn(k, f); r != nil {
			return r
		}
	}
	return nil
}

// topModal è la finestra modale in primo piano.
func topModal(t *testing.T, a *App) *widget.PopUp {
	t.Helper()
	p := overlayPopUp(a.win.Canvas().Overlays().Top())
	if p == nil {
		t.Fatal("nessuna finestra modale aperta")
	}
	return p
}

func tapButton(t *testing.T, o fyne.CanvasObject, text string) {
	t.Helper()
	b := findIn(o, func(x fyne.CanvasObject) bool { b, ok := x.(*widget.Button); return ok && b.Text == text })
	if b == nil {
		t.Fatalf("pulsante %q assente", text)
	}
	test.Tap(b.(*widget.Button))
}

func entryWith(o fyne.CanvasObject, text string) bool {
	return findIn(o, func(x fyne.CanvasObject) bool { e, ok := x.(*widget.Entry); return ok && e.Text == text }) != nil
}

func TestGUITutorial(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	a.startTutorial()
	panel := a.tut.panel
	if !a.tutorialActive() || len(a.p.Nodes) != 0 || panel.next.Disabled() {
		t.Fatal("inizio del tutorial")
	}
	at := func(key string) {
		t.Helper()
		a.tutorialCheck()
		if s := tutSteps()[a.tut.step]; s.key != key {
			t.Fatalf("passo %q, atteso %q", s.key, key)
		}
	}
	next := func() { t.Helper(); test.Tap(panel.next) }
	next()
	at("input")
	if !a.frames[zPalette].Visible() || a.frames[zInspector].Visible() {
		t.Error("cornice della palette")
	}
	snap(t, a, "gui-tutorial.png")

	// Input: il wizard è una modale con il pannello del tutorial in cima.
	a.paletteAdd(engine.TypeInput)
	at("source")
	a.checkModals()
	pop := topModal(t, a)
	if len(a.tut.views) != 2 || findIn(pop, func(x fyne.CanvasObject) bool { return x == a.tut.views[1].box }) == nil {
		t.Fatal("pannello del tutorial non innestato nel wizard")
	}
	if a.tut.views[1].title.Text != a.tut.panel.title.Text {
		t.Error("pannelli non allineati")
	}
	a.wiz.node.Source = engine.SourceText
	a.wiz.next()
	at("text")
	snap(t, a, "gui-tutorial-wizard.png")
	if a.wiz.node.Text != tutSample() {
		t.Fatalf("testo non pronto: %q", a.wiz.node.Text)
	}
	a.wiz.next()
	a.wiz.next() // Crea
	at("command")
	a.checkModals()
	if len(a.tut.views) != 1 {
		t.Error("pannello del wizard chiuso non rimosso")
	}

	// Comando: grep ed ERROR già inseriti.
	a.paletteAdd(engine.TypeCommand)
	at("grep")
	if a.wiz.node.Program != "grep" || len(a.wiz.node.Args) != 1 {
		t.Fatalf("comando non pronto: %q %v", a.wiz.node.Program, a.wiz.node.Args)
	}
	// Indietro con il wizard aperto: si chiude e il passo si annulla.
	a.checkModals()
	test.Tap(panel.back)
	at("command")
	if a.wiz != nil || a.win.Canvas().Overlays().Top() != nil || firstNode(a, engine.TypeCommand) != nil {
		t.Fatal("tornando indietro il wizard doveva chiudersi")
	}
	a.paletteAdd(engine.TypeCommand)
	at("grep")
	for i := 0; i < 3; i++ {
		a.wiz.next()
	}
	at("preview")
	a.run(engine.ModeSample)
	waitRun(t, a)
	at("preview")
	if panel.next.Disabled() {
		t.Fatal("anteprima non completata")
	}
	next()

	// Variabile: nome già inserito nella finestra.
	at("variable")
	a.addVar()
	at("varname")
	pop = topModal(t, a)
	if !entryWith(pop, "pattern") {
		t.Fatal("nome della variabile non pronto")
	}
	a.checkModals()
	snap(t, a, "gui-tutorial-var.png")
	tapButton(t, pop, i18n.T("common.add"))
	at("varuse")
	if !panel.apply.Visible() {
		t.Fatal("pulsante Inserisci assente")
	}
	snap(t, a, "gui-tutorial-apply.png")
	a.tutorialApply()
	c := firstNode(a, engine.TypeCommand)
	if c.Args[0] != "{var:pattern}" || panel.next.Disabled() {
		t.Fatal("Inserisci")
	}
	next()
	at("import")
	// Indietro: l'argomento e il valore tornano com'erano.
	test.Tap(panel.back)
	at("varuse")
	c = firstNode(a, engine.TypeCommand)
	if c.Args[0] != "ERROR" || a.p.Vars[0].Value != "" {
		t.Fatalf("passo non annullato: %v %+v", c.Args, a.p.Vars)
	}
	a.tutorialApply()
	next()

	// Import: la riga è già pronta.
	at("import")
	a.importDialog()
	at("importline")
	pop = topModal(t, a)
	if !entryWith(pop, "sort | uniq -c") {
		t.Fatal("riga da importare non pronta")
	}
	tapButton(t, pop, i18n.T("gui.toolbar.import"))
	at("run")
	if u := programNode(a, "uniq"); u == nil || !linked(a, firstNode(a, engine.TypeCommand), programNode(a, "sort")) {
		t.Fatal("import non collegato a grep")
	}
	a.run(engine.ModeFull)
	waitRun(t, a)
	at("run")
	next()

	// Salvataggio: nome del file già pronto.
	at("save")
	a.save(false)
	at("savefile")
	a.checkModals()
	if !entryWith(topModal(t, a), tutFile) {
		t.Error("nome del file non pronto")
	}
	a.closeModals()
	a.saveTo(filepath.Join(t.TempDir(), tutFile))
	at("end")
	next()
	if a.tutorialActive() || a.frames[zSave].Visible() {
		t.Error("tutorial non chiuso")
	}
}

// Le finestre modali si trascinano dallo sfondo e restano nella finestra.
func TestGUIModalDrag(t *testing.T) {
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1200, 800))
	for i, open := range []func(){
		func() { dialog.ShowInformation("x", "y", a.win) },
		func() { a.importDialog() },
		func() { a.save(true) },
	} {
		open()
		a.checkModals()
		pop := topModal(t, a)
		h := findIn(pop, func(x fyne.CanvasObject) bool { _, ok := x.(*dragHandle); return ok })
		if h == nil {
			t.Fatalf("%d %T: finestra non trascinabile", i, pop.Content)
		}
		p0 := pop.Position()
		h.(*dragHandle).Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-40, 25)})
		if p := pop.Position(); p.X != p0.X-40 || p.Y != p0.Y+25 {
			t.Fatalf("posizione %v, attesa %v", p, p0.Add(fyne.NewDelta(-40, 25)))
		}
		h.(*dragHandle).Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(5000, 5000)})
		if p := pop.Position(); p.X > 1200-80 || p.Y > 800-40 {
			t.Fatalf("finestra fuori dallo schermo: %v", p)
		}
		a.closeModals()
		if len(a.modals) != 0 {
			t.Fatal("modale chiusa non dimenticata")
		}
	}
}
