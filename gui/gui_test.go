//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/zalando/go-keyring"
)

// waitRun attende la fine dell'esecuzione in corso.
func waitRun(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	time.Sleep(50 * time.Millisecond)
	for time.Now().Before(deadline) {
		busy := false
		fyne.DoAndWait(func() { busy = a.cancel != nil || a.runPending })
		if !busy {
			a.bg.Wait()
			time.Sleep(80 * time.Millisecond)
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("esecuzione non terminata")
}

func snap(t *testing.T, a *App, name string) {
	t.Helper()
	dir := os.Getenv("PNS_SNAP")
	if dir == "" {
		return
	}
	var img = a.win.Canvas().Capture()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func loadExample(t *testing.T, name string) (*App, string) {
	t.Helper()
	test.NewTempApp(t)
	dir := t.TempDir()
	for _, f := range []string{"auth-esempio.log", "accessi-falliti.pipe.yaml", "confronto-config.pipe.yaml", "estrai-ip.pipe.yaml", "riepilogo-log.pipe.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "examples", "it", f))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f), b, 0o644)
	}
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown) // lo storico scrive nella cartella del test
	a.win.Resize(fyne.NewSize(1480, 900))
	p, err := engine.Load(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	a.load(p, filepath.Join(dir, name))
	a.graph.fit()
	a.run(engine.ModeSample)
	waitRun(t, a)
	return a, dir
}

func TestGUIExampleRuns(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	for _, id := range []string{"n1", "n2", "n3", "n4", "n5", "n6"} {
		if a.results[id].Status != engine.StOK {
			t.Errorf("%s: %s %s", id, a.results[id].Status, a.results[id].Message)
		}
	}
	if a.results["n7"].Status != engine.StWaiting {
		t.Errorf("n7: %s", a.results["n7"].Status)
	}
	a.selectNode("n3")
	snap(t, a, "gui-01-main.png")
}

func TestGUIDragConnectDelete(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	g := a.graph
	n2 := a.p.NodeByID("n2")
	// Sposta n2 trascinando la testata.
	x0 := n2.Pos[0]
	hp := g.toScreen(float32(n2.Pos[0])+60, float32(n2.Pos[1])+10)
	g.MouseDown(mouse(hp))
	g.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: hp.AddXY(40, 0)}, Dragged: fyne.NewDelta(40, 0)})
	g.DragEnd()
	if n2.Pos[0] <= x0 || !a.dirty {
		t.Fatalf("nodo non spostato: %v -> %v", x0, n2.Pos[0])
	}
	// Aggiungi un Comando collegato al selezionato.
	a.addNode("command")
	id := a.sel.id
	if len(a.p.Edges) != 7 {
		t.Fatalf("archi %d", len(a.p.Edges))
	}
	// Collega n1.out -> nuovo.in trascinando.
	n1, nn := a.p.NodeByID("n1"), a.p.NodeByID(id)
	ox, oy := portPos(n1, "out", false)
	ix, iy := portPos(nn, "in", true)
	from := g.toScreen(ox, oy)
	to := g.toScreen(ix, iy)
	g.MouseDown(mouse(from))
	g.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: to}, Dragged: fyne.NewDelta(to.X-from.X, to.Y-from.Y)})
	g.DragEnd()
	found := false
	for _, e := range a.p.Edges {
		if e.From == "n1.out" && e.To == id+".in" {
			found = true
		}
	}
	if !found {
		t.Fatalf("collegamento mancante: %v", a.p.Edges)
	}
	// Ciclo rifiutato: nuovo.out -> n1? n1 non ha ingressi; prova n3.out -> n2.in (n2 -> n3 esiste).
	before := len(a.p.Edges)
	a.connect("n3.out", "n2.in")
	if len(a.p.Edges) != before {
		t.Fatal("ciclo accettato")
	}
	// Elimina con Canc.
	a.selectNode(id)
	g.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if a.p.NodeByID(id) != nil {
		t.Fatal("nodo non eliminato")
	}
	// Zoom con la rotella.
	k := g.k
	g.Scrolled(&fyne.ScrollEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(300, 200)}, Scrolled: fyne.NewDelta(0, 120)})
	if g.k <= k {
		t.Fatal("zoom non applicato")
	}
}

func TestGUIEditTriggersRun(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	a.selectNode("n2")
	n2 := a.p.NodeByID("n2")
	n2.Args = []string{"--opzione-inesistente"}
	a.onEdit(true)
	time.Sleep(500 * time.Millisecond)
	waitRun(t, a)
	if a.results["n2"].Status != engine.StError || a.results["n3"].Status != engine.StBlocked {
		t.Fatalf("n2=%s n3=%s", a.results["n2"].Status, a.results["n3"].Status)
	}
	a.pv.tab = "err"
	a.pv.update()
	snap(t, a, "gui-02-error.png")
	// Variabile: soglia altissima, ramo vero.
	a.p.Vars[0].Value = "100000"
	n2.Args = []string{"-i", "failed password"}
	a.onEdit(true)
	time.Sleep(500 * time.Millisecond)
	waitRun(t, a)
	if a.results["n5"].Branch != "true" || a.results["n6"].Status != engine.StSkipped {
		t.Fatalf("n5=%s n6=%s", a.results["n5"].Branch, a.results["n6"].Status)
	}
}

func TestGUIFullRunAndSave(t *testing.T) {
	a, dir := loadExample(t, "accessi-falliti.pipe.yaml")
	a.run(engine.ModeFull)
	waitRun(t, a)
	if _, err := os.Stat(filepath.Join(dir, "rapporto-attacchi.txt")); err != nil {
		t.Fatal("rapporto non scritto")
	}
	out := filepath.Join(dir, "copia.pipe.yaml")
	a.saveTo(out)
	if a.dirty {
		t.Fatal("ancora sporca dopo il salvataggio")
	}
	if _, err := engine.Load(out); err != nil {
		t.Fatal(err)
	}
}

func TestGUIConfronto(t *testing.T) {
	a, _ := loadExample(t, "confronto-config.pipe.yaml")
	if a.results["m"].Status != engine.StOK || a.results["no"].Status != engine.StSkipped {
		t.Fatalf("m=%s no=%s", a.results["m"].Status, a.results["no"].Status)
	}
	a.selectNode("m")
	snap(t, a, "gui-03-confronto.png")
}

func mouse(p fyne.Position) *desktopMouse { return newMouse(p) }

func TestGUIBlock2(t *testing.T) {
	a, _ := loadExample(t, "riepilogo-log.pipe.yaml")
	if a.results["each"].Status != engine.StOK || a.results["top"].Status != engine.StOK {
		t.Fatalf("each=%+v top=%s", a.results["each"], a.results["top"].Status)
	}
	// Import collegato al nodo selezionato.
	a.selectNode("top")
	a.importLine("sed 's/^ *//' | cut -d ' ' -f 2", true, a.p.NodeByID("top"))
	if len(a.p.Nodes) != 5 || a.sel.kind != selNode {
		t.Fatalf("nodi %d", len(a.p.Nodes))
	}
	last := a.sel.id
	time.Sleep(300 * time.Millisecond)
	waitRun(t, a)
	if r := a.results[last]; r.Status != engine.StOK || !strings.HasPrefix(r.Out.Text, "203.0.113.5") {
		t.Fatalf("import: %+v", r)
	}
	// Modello aggiunto dalla palette.
	for _, tpl := range engine.BuiltinTemplates() {
		if tpl.Name == "wc -l" {
			n := tpl.Node
			a.placeNode(clone(&n))
		}
	}
	time.Sleep(300 * time.Millisecond)
	waitRun(t, a)
	wc := a.sel.id
	if r := a.results[wc]; r.Status != engine.StOK || strings.TrimSpace(r.Out.Text) != "5" {
		t.Fatalf("modello: %+v", r)
	}
	a.selectNode("each")
	snap(t, a, "gui-04-block2.png")
	// Ispettori dei nuovi tipi senza errori.
	a.renderInspector()
	a.addNode("subpipeline")
	a.addNode("foreach")
	a.renderInspector()
}

func TestGUIBlock3(t *testing.T) {
	a, dir := loadExample(t, "accessi-falliti.pipe.yaml")
	// Congela "Conta per IP" e verifica che a valle non cambi.
	a.selectNode("n3")
	before := a.results["n4"].Out.Text
	if err := a.p.Freeze(a.p.NodeByID("n3"), a.outcomes["n3"]); err != nil {
		t.Fatal(err)
	}
	a.renderInspector()
	n2 := a.p.NodeByID("n2")
	n2.Args = []string{"-i", "accepted"}
	a.onEdit(true)
	time.Sleep(500 * time.Millisecond)
	waitRun(t, a)
	if a.results["n4"].Out.Text != before || !strings.Contains(a.results["n3"].Message, "congelato") {
		t.Fatalf("congelamento: %+v", a.results["n3"])
	}
	if _, err := os.Stat(filepath.Join(dir, ".pipenode", "frozen", "n3.out")); err != nil {
		t.Fatal(err)
	}
	snap(t, a, "gui-05-frozen.png")
	a.p.Unfreeze(a.p.NodeByID("n3"))
	a.afterGraphChange()
	time.Sleep(300 * time.Millisecond)
	waitRun(t, a)
	// Confronto con l'output precedente di n2.
	a.selectNode("n2")
	a.pv.tab = "diff"
	a.pv.update()
	if _, ok := a.prevOut["n2"]; !ok {
		t.Fatal("output precedente non registrato")
	}
	snap(t, a, "gui-06-diff.png")

	// Vista tabella e JSON.
	p := &engine.Pipeline{Version: 1, Dir: dir, Nodes: []*engine.Node{
		{ID: "csv", Type: "input", Label: "CSV", Pos: [2]float64{40, 40}, Source: "text", Text: "host,ip,vlan\nsrv01,10.0.0.1,1008\nsrv02,10.0.0.2,1688\nnas01,10.0.0.9,1009\n"},
		{ID: "json", Type: "input", Label: "JSON", Pos: [2]float64{40, 220}, Source: "text", Text: `{"cluster":"pve","nodes":[{"name":"pve01","vms":12},{"name":"pve02","vms":9}],"ceph":{"health":"HEALTH_OK"}}`},
	}}
	a.load(p, "")
	a.run(engine.ModeSample)
	waitRun(t, a)
	a.selectNode("csv")
	a.pv.tab = "out"
	a.pv.update()
	if _, ok := a.pv.extra.Objects[0].(*widget.Table); !ok {
		if c, ok := a.pv.extra.Objects[0].(*fyne.Container); !ok || len(c.Objects) == 0 {
			t.Fatalf("vista tabella assente: %T", a.pv.extra.Objects[0])
		}
	}
	snap(t, a, "gui-07-table.png")
	a.selectNode("json")
	a.pv.update()
	if _, ok := a.pv.extra.Objects[0].(*widget.Tree); !ok {
		t.Fatalf("vista JSON assente: %T", a.pv.extra.Objects[0])
	}
	snap(t, a, "gui-08-json.png")
}

func TestGUISweep(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	a.runSweep("soglia", []string{"10", "100", "1000"}, "n4")
	time.Sleep(1500 * time.Millisecond)
	snap(t, a, "gui-09-sweep.png")
	if a.p.Vars[0].Value != "20" {
		t.Fatal("lo sweep ha cambiato la variabile")
	}
}

func TestGUIBlock4(t *testing.T) {
	a, dir := loadExample(t, "confronto-config.pipe.yaml")
	// Nodo remoto simulato.
	ssh := filepath.Join(dir, "fakessh")
	os.WriteFile(ssh, []byte("#!/bin/sh\nwhile [ $# -gt 0 ]; do case \"$1\" in -o) shift 2;; --) shift; break;; *) shift;; esac; done\nexec sh -c \"$1\"\n"), 0o755)
	n := a.p.NodeByID("sa")
	n.Host, n.SSHCommand = "pve01", ssh
	a.selectNode("sa")
	a.onEdit(true)
	time.Sleep(500 * time.Millisecond)
	waitRun(t, a)
	if a.results["sa"].Status != engine.StOK || a.results["m"].Status != engine.StOK {
		t.Fatalf("remoto: %+v", a.results["sa"])
	}
	snap(t, a, "gui-10-ssh.png")
	// Export a passi.
	for _, f := range exportFormats() {
		s, err := f.gen(clone(a.p), "t")
		if err != nil || s == "" {
			t.Fatalf("%s: %v", f.label, err)
		}
	}
	a.exportDialog()
	a.saveTo(filepath.Join(dir, "confronto-config.pipe.yaml"))
	a.scheduleDialog()
	snap(t, a, "gui-11-schedule.png")
}

func TestGUIBlock5(t *testing.T) {
	keyring.MockInit()
	a, dir := loadExample(t, "accessi-falliti.pipe.yaml")
	a.run(engine.ModeFull)
	waitRun(t, a)
	time.Sleep(400 * time.Millisecond)
	runs, err := engine.ListRuns(dir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("storico: %v %v (%s)", runs, err, a.status.Text)
	}
	a.historyDialog()
	snap(t, a, "gui-12-history.png")
	// Variabile segreta.
	a.p.Vars = append(a.p.Vars, engine.Var{Name: "token", Secret: true})
	if err := engine.SetSecret("token", "abcd1234"); err != nil {
		t.Fatal(err)
	}
	a.renderVars()
	n := a.p.NodeByID("n6")
	n.Args = []string{"-e", "1i token {var:token}"}
	a.onEdit(true)
	time.Sleep(500 * time.Millisecond)
	waitRun(t, a)
	if r := a.results["n6"]; r.Status != engine.StOK || strings.Contains(r.Out.Text, "abcd1234") || !strings.Contains(r.Out.Text, "••••") {
		t.Fatalf("segreto: %+v", r.Out)
	}
	a.saveTo(filepath.Join(dir, "s.pipe.yaml"))
	b, _ := os.ReadFile(filepath.Join(dir, "s.pipe.yaml"))
	if strings.Contains(string(b), "abcd1234") {
		t.Fatal("segreto salvato nel file")
	}
	a.selectNone()
	snap(t, a, "gui-13-settings.png")
}

func TestGUIv03(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	if opts := engine.MatchPrograms("gre", 10); len(opts) == 0 || opts[0] != "grep" {
		t.Fatalf("suggerimenti: %v", opts)
	}
	a.selectNode("n2")
	a.p.Settings.Stream = true
	a.run(engine.ModeFull)
	waitRun(t, a)
	if r := a.results["n2"]; r.Status != engine.StOK || !strings.Contains(r.Message, "streaming") {
		t.Fatalf("streaming: %+v", r)
	}
	if a.results["n7"].Status != engine.StOK {
		t.Fatalf("output: %+v", a.results["n7"])
	}
	if err := a.p.Freeze(a.p.NodeByID("n2"), a.outcomes["n2"]); err == nil {
		t.Fatal("congelato un nodo intermedio in streaming")
	}
	snap(t, a, "gui-14-stream.png")
}

func TestGUIMulticore(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	n := a.p.NodeByID("n2")
	n.Parallel = -1
	a.selectNode("n2")
	a.renderInspector()
	a.run(engine.ModeFull)
	waitRun(t, a)
	if r := a.results["n2"]; r.Status != engine.StOK || !strings.Contains(r.Message, "parallelo") {
		t.Fatalf("parallelo: %+v", r)
	}
	if a.pool.InUse() != 0 {
		t.Fatalf("core non restituiti: %d", a.pool.InUse())
	}
	snap(t, a, "gui-15-multicore.png")
	a.runSweep("soglia", []string{"10", "50", "100", "500"}, "n4")
	time.Sleep(1500 * time.Millisecond)
	snap(t, a, "gui-16-sweep-parallel.png")
}

func TestGUIEditorUndoMultiClipboard(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	nodes0 := len(a.p.Nodes)
	// Annulla / ripeti di un'eliminazione.
	a.selectNode("n3")
	a.deleteSelection()
	a.recordUndo()
	if a.p.NodeByID("n3") != nil {
		t.Fatal("non eliminato")
	}
	a.doUndo()
	if a.p.NodeByID("n3") == nil || len(a.p.Edges) != 6 {
		t.Fatalf("annulla: nodo=%v archi=%d", a.p.NodeByID("n3") != nil, len(a.p.Edges))
	}
	a.doRedo()
	if a.p.NodeByID("n3") != nil {
		t.Fatal("ripeti")
	}
	a.doUndo()
	// Una modifica a un campo diventa un passo solo dopo la pausa.
	a.p.NodeByID("n2").Label = "X"
	a.markDirty()
	a.p.NodeByID("n2").Label = "XY"
	a.markDirty()
	a.recordUndo()
	a.doUndo()
	if a.p.NodeByID("n2").Label != "Solo fallimenti" {
		t.Fatalf("etichetta %q", a.p.NodeByID("n2").Label)
	}
	// Selezione a riquadro sui primi due nodi della prima riga.
	g := a.graph
	n1, n2 := a.p.NodeByID("n1"), a.p.NodeByID("n2")
	from := g.toScreen(float32(n1.Pos[0])-10, float32(n1.Pos[1])-10)
	to := g.toScreen(float32(n2.Pos[0])+50, float32(n2.Pos[1])+40)
	g.MouseDown(&desktopMouse{PointEvent: fyne.PointEvent{Position: from}, Button: desktop.MouseButtonPrimary, Modifier: fyne.KeyModifierShift})
	g.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: to}, Dragged: fyne.NewDelta(to.X-from.X, to.Y-from.Y)})
	g.DragEnd()
	if ids := a.selectedIDs(); strings.Join(ids, ",") != "n1,n2" {
		t.Fatalf("riquadro: %v", ids)
	}
	a.renderInspector()
	snap(t, a, "gui-17-multi.png")
	// Trascinare uno dei selezionati sposta entrambi.
	x1, x2 := n1.Pos[0], n2.Pos[0]
	hp := g.toScreen(float32(n2.Pos[0])+60, float32(n2.Pos[1])+10)
	g.MouseDown(mouse(hp))
	g.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: hp.AddXY(0, 50)}, Dragged: fyne.NewDelta(30, 0)})
	g.DragEnd()
	if n1.Pos[0] == x1 || n2.Pos[0] == x2 {
		t.Fatal("gruppo non spostato")
	}
	// Copia e incolla: due nodi e l'arco tra loro.
	a.copySelection()
	a.pasteNodes()
	if len(a.p.Nodes) != nodes0+2 || len(a.selectedIDs()) != 2 {
		t.Fatalf("incolla: %d nodi, selezione %v", len(a.p.Nodes), a.selectedIDs())
	}
	if _, err := a.p.Validate(); err != nil {
		t.Fatal(err)
	}
	pasted := a.selectedIDs()
	linked := false
	for _, e := range a.p.Edges {
		if strings.HasPrefix(e.From, pasted[0]+".") || strings.HasPrefix(e.From, pasted[1]+".") {
			linked = true
		}
	}
	if !linked {
		t.Fatal("arco tra i nodi incollati mancante")
	}
	// Un one-liner negli appunti si incolla come catena.
	a.app.Clipboard().SetContent("sort | uniq -c")
	a.pasteNodes()
	if len(a.p.Nodes) != nodes0+4 {
		t.Fatalf("one-liner: %d", len(a.p.Nodes))
	}
	a.deleteSelection()
	// Salvataggio automatico e file di recupero.
	a.autosave()
	files, _ := filepath.Glob(filepath.Join(recoveryDir(), "*.pipe.yaml"))
	if len(files) != 1 {
		t.Fatalf("recupero: %v", files)
	}
	a.saveTo(filepath.Join(t.TempDir(), "x.pipe.yaml"))
	files, _ = filepath.Glob(filepath.Join(recoveryDir(), "*.pipe.yaml"))
	if len(files) != 0 {
		t.Fatalf("recupero non cancellato dopo il salvataggio: %v", files)
	}
}

func TestGUIStopAndError(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	n := a.p.NodeByID("n3")
	n.Type, n.Program, n.Args, n.Lang, n.Code = engine.TypeCommand, "sleep", []string{"30"}, "", ""
	a.run(engine.ModeFull)
	time.Sleep(300 * time.Millisecond)
	t0 := time.Now()
	a.stopRun()
	waitRun(t, a)
	if time.Since(t0) > 5*time.Second {
		t.Fatal("stop lento")
	}
	n.Program, n.Args = "sh", []string{"-c", "exit 3"}
	a.run(engine.ModeFull)
	waitRun(t, a)
	a.updateErrorButton()
	if a.errBtn.Hidden {
		t.Fatal("pulsante errore nascosto")
	}
	a.goToError()
	if a.sel.id != "n3" || a.pv.tab != "err" {
		t.Fatalf("vai all'errore: %v %s", a.sel, a.pv.tab)
	}
}

func TestDiskCacheSetting(t *testing.T) {
	a := newApp(test.NewApp(), "t")
	if a.cache.Disk() == nil {
		t.Fatal("cache su disco non aperta")
	}
	box := container.NewVBox()
	a.cacheSetting(box)
	var on *ttwidget.Check
	var clear *ttwidget.Button
	for _, o := range box.Objects {
		switch w := o.(type) {
		case *ttwidget.Check:
			on = w
		case *ttwidget.Button:
			clear = w
		}
	}
	if on == nil || clear == nil || !on.Checked {
		t.Fatal("controlli mancanti")
	}
	on.SetChecked(false)
	if a.cache.Disk() != nil || a.app.Preferences().Bool(prefDiskCache) {
		t.Fatal("non spenta")
	}
	on.SetChecked(true)
	if a.cache.Disk() == nil {
		t.Fatal("non riaccesa")
	}
}
