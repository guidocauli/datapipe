//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Editor: selezione multipla, copia e incolla, annulla/ripeti, salvataggio
// automatico con recupero, Stop e avanzamento dei run.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"gopkg.in/yaml.v3"

	"github.com/guidocauli/pipenode-studio/engine"
)

// ------------------------------------------------------------------ selezione multipla

func (a *App) selectedIDs() []string {
	if len(a.multi) > 0 {
		ids := make([]string, 0, len(a.multi))
		for id := range a.multi {
			if a.p.NodeByID(id) != nil {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		return ids
	}
	if a.sel.kind == selNode && a.p.NodeByID(a.sel.id) != nil {
		return []string{a.sel.id}
	}
	return nil
}

func (a *App) inSelection(id string) bool {
	if len(a.multi) > 0 {
		return a.multi[id]
	}
	return a.sel.kind == selNode && a.sel.id == id
}

func (a *App) toggleSelect(id string) {
	a.selGroup = ""
	if len(a.multi) == 0 {
		a.multi = map[string]bool{}
		if a.sel.kind == selNode {
			a.multi[a.sel.id] = true
		}
	}
	if a.multi[id] {
		delete(a.multi, id)
	} else {
		a.multi[id] = true
	}
	switch len(a.multi) {
	case 0:
		a.sel = selection{}
	case 1:
		for k := range a.multi {
			a.sel = selection{kind: selNode, id: k}
		}
		a.multi = nil
	default:
		a.sel = selection{kind: selNode, id: id}
	}
	a.afterSelect()
}

func (a *App) selectMany(ids []string) {
	switch len(ids) {
	case 0:
		a.multi = nil
		a.sel = selection{}
	case 1:
		a.multi = nil
		a.sel = selection{kind: selNode, id: ids[0]}
	default:
		a.multi = map[string]bool{}
		for _, id := range ids {
			a.multi[id] = true
		}
		a.sel = selection{kind: selNode, id: ids[0]}
	}
	a.afterSelect()
}

func (a *App) selectAll() {
	var ids []string
	for _, n := range a.p.Nodes {
		ids = append(ids, n.ID)
	}
	a.selectMany(ids)
}

func (a *App) deleteNodes(ids []string) {
	del := map[string]bool{}
	for _, id := range ids {
		del[id] = true
		delete(a.results, id)
	}
	var nodes []*engine.Node
	for _, n := range a.p.Nodes {
		if !del[n.ID] {
			nodes = append(nodes, n)
		}
	}
	a.p.Nodes = nodes
	var edges []engine.Edge
	for _, e := range a.p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		if !del[fn] && !del[tn] {
			edges = append(edges, e)
		}
	}
	a.p.Edges = edges
	a.multi = nil
	a.sel = selection{}
	a.afterSelect()
	a.afterGraphChange()
}

// multiInspector: ispettore per più nodi selezionati.
func (a *App) multiInspector(box *fyne.Container, ids []string) {
	box.Add(withInfo(styledText(fmt.Sprintf(i18n.T("gui.multi.selected"), len(ids)), 15, colText, fyne.TextStyle{Bold: true}), i18n.T("gui.multi.help")))
	var names []string
	for _, id := range ids {
		names = append(names, nodeTitle(a.p.NodeByID(id)))
	}
	box.Add(help(strings.Join(names, ", ")))
	a.multiFields(box, ids)
	box.Add(widget.NewSeparator())
	alignH := tipButton(i18n.T("gui.multi.row"), i18n.T("gui.multi.align_row"), func() { a.align(ids, true) })
	alignV := tipButton(i18n.T("gui.multi.col"), i18n.T("gui.multi.align_col"), func() { a.align(ids, false) })
	box.Add(container.NewGridWithColumns(2, alignH, alignV))
	box.Add(container.NewGridWithColumns(2,
		tipButton(i18n.T("common.copy"), i18n.T("gui.tip.copy_nodes"), a.copySelection),
		tipButton(i18n.T("common.duplicate"), i18n.T("gui.tip.duplicate"), a.duplicateSelection)))
	del := tipButton(i18n.T("common.delete"), i18n.T("gui.multi.delete"), func() { a.deleteNodes(ids) })
	del.Importance = widget.DangerImportance
	box.Add(del)
}

// align dispone i nodi in riga (stessa y) o in colonna (stessa x), equidistanti.
func (a *App) align(ids []string, row bool) {
	var ns []*engine.Node
	for _, id := range ids {
		if n := a.p.NodeByID(id); n != nil {
			ns = append(ns, n)
		}
	}
	if len(ns) < 2 {
		return
	}
	if row {
		sort.Slice(ns, func(i, j int) bool { return ns[i].Pos[0] < ns[j].Pos[0] })
		y, x := ns[0].Pos[1], ns[0].Pos[0]
		for _, n := range ns {
			n.Pos = [2]float64{x, y}
			x += nodeW + 50
		}
	} else {
		sort.Slice(ns, func(i, j int) bool { return ns[i].Pos[1] < ns[j].Pos[1] })
		x, y := ns[0].Pos[0], ns[0].Pos[1]
		for _, n := range ns {
			n.Pos = [2]float64{x, y}
			y += float64(nodeHeight(n)) + 30
		}
	}
	a.markDirty()
	a.graph.Refresh()
}

// ------------------------------------------------------------------ appunti

const clipHeader = "# pipenode-nodi\n"

// fragment estrae i nodi indicati e gli archi tra di loro.
func (a *App) fragment(ids []string) *engine.Pipeline {
	in := map[string]bool{}
	frag := &engine.Pipeline{Version: engine.FormatVersion}
	for _, id := range ids {
		if n := a.p.NodeByID(id); n != nil {
			in[id] = true
			c := clone(n)
			c.Frozen, c.FrozenFile = false, ""
			frag.Nodes = append(frag.Nodes, c)
		}
	}
	for _, e := range a.p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		if in[fn] && in[tn] {
			frag.Edges = append(frag.Edges, e)
		}
	}
	return frag
}

func (a *App) copySelection() {
	ids := a.selectedIDs()
	if len(ids) == 0 {
		return
	}
	b, err := a.fragment(ids).Marshal()
	if err != nil {
		dialog.ShowError(err, a.win)
		return
	}
	a.app.Clipboard().SetContent(clipHeader + string(b))
	a.setStatus(fmt.Sprintf(i18n.T("gui.status.copied"), len(ids)))
}

// pasteNodes incolla i nodi degli appunti (anche da un'altra pipeline o finestra).
func (a *App) pasteNodes() {
	text := a.app.Clipboard().Content()
	if !strings.HasPrefix(text, clipHeader) {
		// Un one-liner di shell negli appunti si importa come catena di nodi.
		if t := strings.TrimSpace(text); t != "" && !strings.Contains(t, "\n") && len(t) < 4000 {
			a.importLine(t, false, nil)
		}
		return
	}
	frag, err := engine.Parse([]byte(strings.TrimPrefix(text, clipHeader)))
	if err != nil || len(frag.Nodes) == 0 {
		return
	}
	a.insertFragment(frag, 40)
}

func (a *App) insertFragment(frag *engine.Pipeline, offset float64) {
	for _, n := range frag.Nodes {
		n.Pos[0] += offset
		n.Pos[1] += offset
	}
	ren := a.p.Merge(frag)
	var ids []string
	for _, n := range frag.Nodes {
		ids = append(ids, ren[n.ID])
	}
	a.selectMany(ids)
	a.afterGraphChange()
	a.setStatus(fmt.Sprintf(i18n.T("gui.status.pasted"), len(ids)))
}

func (a *App) duplicateSelection() {
	ids := a.selectedIDs()
	if len(ids) == 0 {
		return
	}
	a.insertFragment(clone(a.fragment(ids)), 30)
}

// ------------------------------------------------------------------ annulla / ripeti

const maxUndo = 200

// snapshot serializza lo stato modificabile della pipeline.
func (a *App) snapshot() string {
	b, _ := json.Marshal(a.p)
	return string(b)
}

// recordUndo registra lo stato attuale (subito, senza attendere la pausa).
func (a *App) recordUndo() {
	if a.undoTimer != nil {
		a.undoTimer.Stop()
		a.undoTimer = nil
	}
	s := a.snapshot()
	if len(a.undo) > 0 && a.undo[len(a.undo)-1] == s {
		return
	}
	a.undo = append(a.undo, s)
	if len(a.undo) > maxUndo {
		a.undo = a.undo[len(a.undo)-maxUndo:]
	}
	a.redo = nil
	a.updateUndoButtons()
}

// scheduleUndo registra lo stato dopo una breve pausa, così una parola scritta
// in un campo diventa un solo passo di annullamento.
func (a *App) scheduleUndo() {
	if a.restoring {
		return
	}
	if a.undoTimer != nil {
		a.undoTimer.Stop()
	}
	a.undoTimer = time.AfterFunc(600*time.Millisecond, func() { fyne.Do(a.recordUndo) })
}

func (a *App) restore(s string) {
	var p engine.Pipeline
	if json.Unmarshal([]byte(s), &p) != nil {
		return
	}
	a.restoring = true
	defer func() { a.restoring = false }()
	a.mproxy = nil
	dir := a.p.Dir
	a.p = &p
	if a.p.Settings == nil {
		a.p.Settings = &engine.Settings{}
	}
	a.p.Dir = dir
	keep := map[string]bool{}
	for _, id := range a.selectedIDs() {
		if a.p.NodeByID(id) != nil {
			keep[id] = true
		}
	}
	if len(keep) == 0 {
		a.multi, a.sel = nil, selection{}
	} else if len(keep) == 1 {
		a.multi = nil
		for k := range keep {
			a.sel = selection{kind: selNode, id: k}
		}
	} else {
		a.multi = keep
	}
	if a.sel.kind == selEdge {
		a.sel = selection{}
	}
	a.dirty = true
	a.updateTitle()
	a.renderVars()
	a.renderInspector()
	a.pv.update()
	a.graph.Refresh()
	a.scheduleRun(150 * time.Millisecond)
	a.updateUndoButtons()
}

func (a *App) doUndo() {
	if a.undoTimer != nil {
		a.recordUndo()
	}
	if len(a.undo) < 2 {
		return
	}
	cur := a.undo[len(a.undo)-1]
	a.undo = a.undo[:len(a.undo)-1]
	a.redo = append(a.redo, cur)
	a.restore(a.undo[len(a.undo)-1])
	a.setStatus(i18n.T("gui.status.undone"))
}

func (a *App) doRedo() {
	if len(a.redo) == 0 {
		return
	}
	s := a.redo[len(a.redo)-1]
	a.redo = a.redo[:len(a.redo)-1]
	a.undo = append(a.undo, s)
	a.restore(s)
	a.setStatus(i18n.T("gui.status.redone"))
}

func (a *App) resetUndo() {
	if a.undoTimer != nil {
		a.undoTimer.Stop()
		a.undoTimer = nil
	}
	a.undo = []string{a.snapshot()}
	a.redo = nil
	a.updateUndoButtons()
}

func (a *App) updateUndoButtons() {
	if a.undoBtn == nil {
		return
	}
	if len(a.undo) > 1 || a.undoTimer != nil {
		a.undoBtn.Enable()
	} else {
		a.undoBtn.Disable()
	}
	if len(a.redo) > 0 {
		a.redoBtn.Enable()
	} else {
		a.redoBtn.Disable()
	}
	a.syncMenu()
}

// ------------------------------------------------------------------ salvataggio automatico

type recoveryMeta struct {
	Path  string    `yaml:"path"`
	Dir   string    `yaml:"dir"`
	Saved time.Time `yaml:"saved"`
	PID   int       `yaml:"pid"`
}

func recoveryDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(engine.AppDir(d), "recovery")
}

// recoveryBase identifica il file di recupero della pipeline aperta.
func (a *App) recoveryBase() string {
	key := a.path
	if key == "" {
		key = fmt.Sprintf("senza-titolo-%d", a.session)
	}
	h := sha256.Sum256([]byte(key))
	return filepath.Join(recoveryDir(), hex.EncodeToString(h[:8]))
}

// autosave scrive una copia di recupero se ci sono modifiche non salvate.
func (a *App) autosave() {
	if !a.dirty || a.p == nil {
		return
	}
	b, err := a.p.Marshal() // le variabili segrete restano fuori
	if err != nil {
		return
	}
	os.MkdirAll(recoveryDir(), 0o700)
	base := a.recoveryBase()
	meta, _ := yaml.Marshal(recoveryMeta{Path: a.path, Dir: a.p.Dir, Saved: time.Now(), PID: os.Getpid()})
	if os.WriteFile(base+".pipe.yaml.tmp", b, 0o600) == nil {
		os.Rename(base+".pipe.yaml.tmp", base+".pipe.yaml")
		os.WriteFile(base+".meta", meta, 0o600)
	}
}

// clearRecovery cancella la copia di recupero (dopo un salvataggio o una chiusura voluta).
func (a *App) clearRecovery() {
	base := a.recoveryBase()
	os.Remove(base + ".pipe.yaml")
	os.Remove(base + ".meta")
}

func (a *App) startAutosave() {
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for range t.C {
			fyne.Do(a.autosave)
		}
	}()
}

// recoverable è una copia di recupero che si può riaprire.
type recoverable struct {
	file, base string
	meta       recoveryMeta
	newerDisk  bool // il file su disco è cambiato dopo la copia
}

// recoverables elenca le copie di recupero, dalla più recente, escluse
// quelle di un'altra istanza di PipeNode Studio ancora aperta.
func recoverables() []recoverable {
	files, _ := filepath.Glob(filepath.Join(recoveryDir(), "*.pipe.yaml"))
	var out []recoverable
	for _, c := range files {
		r := recoverable{file: c, base: strings.TrimSuffix(c, ".pipe.yaml")}
		if raw, err := os.ReadFile(r.base + ".meta"); err == nil {
			yaml.Unmarshal(raw, &r.meta)
		}
		if r.meta.PID != 0 && r.meta.PID != os.Getpid() && processAlive(r.meta.PID) {
			continue
		}
		if r.meta.Saved.IsZero() {
			if st, err := os.Stat(c); err == nil {
				r.meta.Saved = st.ModTime()
			}
		}
		if r.meta.Path != "" {
			if st, err := os.Stat(r.meta.Path); err == nil && st.ModTime().After(r.meta.Saved) {
				r.newerDisk = true
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].meta.Saved.After(out[j].meta.Saved) })
	return out
}

func (r recoverable) discard() {
	os.Remove(r.file)
	os.Remove(r.base + ".meta")
}

// offerRecovery propone di riaprire le pipeline rimaste non salvate (dopo un
// crash o una chiusura forzata): tutte le copie in un elenco, con l'avviso
// se il file su disco è stato modificato dopo, e il confronto con quello.
func (a *App) offerRecovery() bool {
	rs := recoverables()
	if len(rs) == 0 {
		return false
	}
	label := func(r recoverable) string {
		what := i18n.T("gui.recovery.never_saved")
		if r.meta.Path != "" {
			what = r.meta.Path
		}
		s := r.meta.Saved.Format("02/01/2006 15:04") + "  ·  " + what
		if r.newerDisk {
			s += "  ·  " + i18n.T("gui.recovery.disk_newer")
		}
		return s
	}
	sel := 0
	list := widget.NewList(func() int { return len(rs) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(label(rs[i])) })
	list.OnSelected = func(i widget.ListItemID) { sel = i }
	intro := widget.NewLabel(i18n.T("gui.recovery.intro"))
	intro.Wrapping = fyne.TextWrapWord
	var d dialog.Dialog
	doRecover := func(compare bool) {
		r := rs[sel]
		p, err := engine.Load(r.file)
		if err != nil {
			dialog.ShowError(err, a.win)
			r.discard()
			return
		}
		p.Dir = r.meta.Dir
		if p.Dir == "" {
			p.Dir = a.cwd
		}
		d.Hide()
		r.discard()
		a.load(p, r.meta.Path)
		a.dirty = true
		a.updateTitle()
		a.trusted = false
		a.live.SetChecked(false)
		a.setStatus(i18n.T("gui.status.recovered"))
		if compare && r.meta.Path != "" {
			if disk, err := engine.Load(r.meta.Path); err == nil {
				a.showDiff(disk, filepath.Base(r.meta.Path)+" ("+i18n.T("gui.diff.on_disk")+")")
			}
		}
	}
	cmp := widget.NewButton(i18n.T("gui.recovery.compare"), func() { doRecover(true) })
	discardAll := widget.NewButton(i18n.T("gui.recovery.discard_all"), func() {
		for _, r := range rs {
			r.discard()
		}
		d.Hide()
	})
	discardAll.Importance = widget.DangerImportance
	discardOne := widget.NewButton(i18n.T("gui.recovery.discard"), func() {
		rs[sel].discard()
		rs = append(rs[:sel], rs[sel+1:]...)
		if len(rs) == 0 {
			d.Hide()
			return
		}
		sel = 0
		list.UnselectAll()
		list.Select(0)
		list.Refresh()
	})
	ok := widget.NewButton(i18n.T("gui.recovery.recover"), func() { doRecover(false) })
	ok.Importance = widget.HighImportance
	buttons := container.NewHBox(discardAll, discardOne, layout.NewSpacer(), cmp, ok)
	body := container.NewBorder(intro, buttons, nil, nil, list)
	d = dialog.NewCustomWithoutButtons(i18n.T("gui.recovery.title"), body, a.win)
	d.Resize(fyne.NewSize(780, 340))
	d.Show()
	list.Select(0)
	return true
}

// ------------------------------------------------------------------ stop e avanzamento

func (a *App) stopRun() {
	if a.cancel != nil {
		a.cancel()
		a.setStatus(i18n.T("gui.status.interrupted"))
	}
}

// progressTick aggiorna stato e pulsanti mentre un run è in corso.
func (a *App) startProgress() {
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			fyne.Do(func() {
				running := a.cancel != nil
				if running {
					a.stopBtn.Enable()
				} else {
					a.stopBtn.Disable()
				}
				a.syncMenu()
				if !running || a.runStart.IsZero() {
					return
				}
				done, inCorso := 0, []string{}
				for _, n := range a.p.Nodes {
					r, ok := a.results[n.ID]
					switch {
					case ok && r.Status == engine.StRunning:
						inCorso = append(inCorso, nodeTitle(n))
					case ok && !a.stale[n.ID]:
						done++
					}
				}
				el := time.Since(a.runStart).Round(time.Second)
				if el < 2*time.Second {
					return
				}
				msg := fmt.Sprintf(i18n.T("gui.progress"), a.runWhat, done, len(a.p.Nodes), el)
				if len(inCorso) > 0 {
					if len(inCorso) > 3 {
						inCorso = append(inCorso[:3], "…")
					}
					msg += i18n.T("gui.progress.running") + strings.Join(inCorso, ", ")
				}
				a.setStatus(msg)
				a.graph.Refresh()
			})
		}
	}()
}

// goToError seleziona il primo nodo non riuscito e mostra i suoi errori.
func (a *App) goToError() {
	order, err := a.p.Validate()
	if err != nil {
		return
	}
	for _, n := range order {
		if r, ok := a.results[n.ID]; ok && r.Status == engine.StError {
			a.selectNode(n.ID)
			a.pv.tab = "err"
			a.pv.update()
			a.centerOn(n)
			return
		}
	}
}

func (a *App) centerOn(n *engine.Node) {
	g := a.graph
	s := g.Size()
	g.offX = s.Width/2 - (float32(n.Pos[0])+nodeW/2)*g.k
	g.offY = s.Height/2 - (float32(n.Pos[1])+60)*g.k
	g.Refresh()
}

func (a *App) updateErrorButton() {
	if a.errBtn == nil {
		return
	}
	show := false
	for _, r := range a.results {
		if r.Status == engine.StError {
			show = true
			break
		}
	}
	if show == a.errBtn.Visible() {
		return
	}
	if show {
		a.errBtn.Show()
	} else {
		a.errBtn.Hide()
	}
	// Il pulsante cambia la larghezza della barra: va ridisposta (le dimensioni
	// minime dei contenitori sono memorizzate e vanno invalidate).
	if a.toolbar != nil {
		a.toolRight.Refresh()
		a.toolbar.Layout.Layout(a.toolbar.Objects, a.toolbar.Size())
		a.toolbar.Refresh()
	}
}

// ------------------------------------------------------------------ scorciatoie

func (a *App) editorShortcuts() {
	c := a.win.Canvas()
	add := func(k fyne.KeyName, mod fyne.KeyModifier, f func()) {
		c.AddShortcut(&desktop.CustomShortcut{KeyName: k, Modifier: mod}, func(fyne.Shortcut) { f() })
	}
	ctrl := fyne.KeyModifierShortcutDefault
	add(fyne.KeyZ, ctrl, a.doUndo)
	add(fyne.KeyZ, ctrl|fyne.KeyModifierShift, a.doRedo)
	add(fyne.KeyY, ctrl, a.doRedo)
	add(fyne.KeyX, ctrl, a.cutSelection)
	add(fyne.KeyC, ctrl, a.copySelection)
	add(fyne.KeyV, ctrl, a.pasteNodes)
	add(fyne.KeyD, ctrl, a.duplicateSelection)
	add(fyne.KeyG, ctrl, a.groupSelection)
	add(fyne.KeyG, ctrl|fyne.KeyModifierShift, a.ungroupSelection)
	add(fyne.KeyA, ctrl, a.selectAll)
	add(fyne.KeyF, ctrl, a.findNodeDialog)
	add(fyne.KeyR, ctrl, a.fullRun)
	add(fyne.KeyPeriod, ctrl, a.stopRun)
}

// findNodeDialog cerca un nodo per nome, id o comando.
func (a *App) findNodeDialog() {
	e := widget.NewEntry()
	e.SetPlaceHolder(i18n.T("gui.find.placeholder"))
	var matches []*engine.Node
	list := widget.NewList(func() int { return len(matches) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			n := matches[i]
			o.(*widget.Label).SetText(nodeTitle(n) + "  ·  " + summary(n))
		})
	var d dialog.Dialog
	pick := func(n *engine.Node) {
		a.selectNode(n.ID)
		a.centerOn(n)
		d.Hide()
	}
	update := func(q string) {
		q = strings.ToLower(q)
		matches = nil
		for _, n := range a.p.Nodes {
			if strings.Contains(strings.ToLower(nodeTitle(n)+" "+n.ID+" "+summary(n)), q) {
				matches = append(matches, n)
			}
		}
		list.Refresh()
	}
	e.OnChanged = update
	e.OnSubmitted = func(string) {
		if len(matches) > 0 {
			pick(matches[0])
		}
	}
	list.OnSelected = func(i widget.ListItemID) { pick(matches[i]) }
	update("")
	d = dialog.NewCustom(i18n.T("gui.find.title"), i18n.T("common.close"), container.NewBorder(e, nil, nil, nil, list), a.win)
	d.Resize(fyne.NewSize(560, 420))
	d.Show()
	a.win.Canvas().Focus(e)
}
