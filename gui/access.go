//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Accessibilità: dimensione dell'interfaccia e alto contrasto (preferenze,
// applicate all'avvio), uso del canvas da tastiera e collegamento dei nodi
// dall'ispettore, senza trascinare.
package gui

import (
	"fmt"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	prefScale    = "ui.scale"    // 1 = 100%
	prefContrast = "ui.contrast" // alto contrasto
)

var contrastApplied bool

// uiScale è la dimensione dell'interfaccia scelta (1 = 100%): vale anche per i
// testi disegnati direttamente (titoli delle sezioni, etichette dei campi).
var uiScale float32 = 1

func (a *App) applyAccessibility() {
	pr := a.app.Preferences()
	if pr.Bool(prefContrast) && !contrastApplied {
		highContrast()
		contrastApplied = true
	}
	uiScale = float32(pr.FloatWithFallback(prefScale, 1))
	if uiScale < 0.5 || uiScale > 3 {
		uiScale = 1
	}
	a.app.Settings().SetTheme(darkTheme{scale: uiScale})
}

// accessibilitySetting: dimensione e contrasto (impostazioni della pipeline,
// accanto alla lingua).
func (a *App) accessibilitySetting(box *fyne.Container) {
	box.Add(widget.NewSeparator())
	box.Add(sectionLabel(i18n.T("gui.access.section")))
	pr := a.app.Preferences()
	scales := []float64{0.9, 1, 1.15, 1.3, 1.5}
	var opts []opt
	cur := ""
	for _, s := range scales {
		v := fmt.Sprintf("%.2f", s)
		opts = append(opts, opt{v, fmt.Sprintf("%.0f%%", s*100)})
		if fmt.Sprintf("%.2f", pr.FloatWithFallback(prefScale, 1)) == v {
			cur = v
		}
	}
	restart := func() {
		dialog.ShowInformation(i18n.T("gui.access.section_title"), i18n.T("gui.access.restart"), a.win)
	}
	box.Add(field(i18n.T("gui.access.scale"), choice(opts, cur, func(v string) {
		var f float64
		fmt.Sscanf(v, "%g", &f)
		pr.SetFloat(prefScale, f)
		restart()
	}), i18n.T("gui.access.scale_help")))
	hc := tipCheck(i18n.T("gui.access.contrast"), i18n.T("gui.access.contrast_help"), nil)
	hc.SetChecked(pr.Bool(prefContrast))
	hc.OnChanged = func(on bool) { pr.SetBool(prefContrast, on); restart() }
	box.Add(hc)
}

// nodesInReadingOrder: i nodi da sinistra a destra, poi dall'alto in basso
// (per scorrerli con la tastiera).
func (a *App) nodesInReadingOrder() []*engine.Node {
	ns := append([]*engine.Node(nil), a.p.Nodes...)
	sort.SliceStable(ns, func(i, j int) bool {
		if ns[i].Pos[0] != ns[j].Pos[0] {
			return ns[i].Pos[0] < ns[j].Pos[0]
		}
		return ns[i].Pos[1] < ns[j].Pos[1]
	})
	return ns
}

// cycleNode seleziona il nodo successivo (d=1) o precedente (d=-1).
func (a *App) cycleNode(d int) {
	ns := a.nodesInReadingOrder()
	if len(ns) == 0 {
		return
	}
	i := 0
	if n := a.selectedNode(); n != nil {
		for k, x := range ns {
			if x.ID == n.ID {
				i = (k + d + len(ns)) % len(ns)
			}
		}
	} else if d < 0 {
		i = len(ns) - 1
	}
	a.selectNode(ns[i].ID)
	a.setStatus(fmt.Sprintf(i18n.T("gui.access.selected"), nodeTitle(ns[i]), typeName(ns[i].Type)))
}

// moveSelection sposta i nodi selezionati con le frecce.
func (a *App) moveSelection(dx, dy float64) {
	ids := a.selectedIDs()
	if len(ids) == 0 {
		a.cycleNode(1)
		return
	}
	for _, id := range ids {
		if n := a.p.NodeByID(id); n != nil {
			n.Pos[0] += dx
			n.Pos[1] += dy
		}
	}
	a.markDirty()
	a.graph.Refresh()
}

// connectField: collega un'uscita del nodo a un ingresso libero di un altro
// nodo, scegliendo da un elenco (alternativa al trascinamento).
func (a *App) connectField(n *engine.Node) fyne.CanvasObject {
	outs := n.OutPorts()
	if len(outs) == 0 {
		return nil
	}
	taken := map[string]bool{}
	for _, e := range a.p.Edges {
		taken[e.To] = true
	}
	type target struct{ from, to, label string }
	var ts []target
	for _, m := range a.nodesInReadingOrder() {
		if m.ID == n.ID {
			continue
		}
		for _, in := range m.InPorts() {
			if taken[m.ID+"."+in] {
				continue
			}
			for _, out := range outs {
				ts = append(ts, target{n.ID + "." + out, m.ID + "." + in,
					fmt.Sprintf("%s → %s · %s", portLabel(out), nodeTitle(m), portLabel(in))})
			}
		}
	}
	if len(ts) == 0 {
		return nil
	}
	labels := make([]string, len(ts))
	for i, t := range ts {
		labels[i] = t.label
	}
	sel := widget.NewSelect(labels, nil)
	sel.PlaceHolder = i18n.T("gui.access.connect_ph")
	sel.OnChanged = func(string) {
		t := ts[sel.SelectedIndex()]
		a.p.Edges = append(a.p.Edges, engine.Edge{From: t.from, To: t.to})
		if _, err := a.p.Validate(); err != nil {
			a.p.Edges = a.p.Edges[:len(a.p.Edges)-1]
			dialog.ShowError(err, a.win)
			return
		}
		a.afterGraphChange()
		a.renderInspector()
	}
	return field(i18n.T("gui.access.connect"), sel, i18n.T("gui.access.connect_help"))
}
