//go:build !nogui

// PipeNode Studio — Guido Cauli
//
// Gruppi di nodi nel canvas: cornice colorata attorno ai nodi del gruppo,
// compressione in un unico riquadro con le porte di confine (le porte
// interne collegate a nodi esterni, «nodo · porta»), Raggruppa (Ctrl+G) e
// Separa (Ctrl+Maiusc+G). I gruppi sono solo grafici.

package gui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	groupPad   = 18  // margine della cornice attorno ai nodi
	groupHeadH = 28  // testata della cornice
	groupW     = 260 // larghezza del gruppo compresso
	groupTogW  = 24  // zona del triangolo che comprime ed espande
)

// groupColor converte il colore "#rrggbb" del gruppo.
func groupColor(gr *engine.Group) color.NRGBA {
	s := strings.TrimPrefix(gr.Color, "#")
	if v, err := strconv.ParseUint(s, 16, 32); err == nil && len(s) == 6 {
		return rgb(uint32(v))
	}
	return colAccent
}

// groupBounds è il riquadro dei nodi del gruppo (coordinate del mondo).
func (a *App) groupBounds(gr *engine.Group) (x0, y0, x1, y1 float32, ok bool) {
	x0, y0 = math.MaxFloat32, math.MaxFloat32
	x1, y1 = -math.MaxFloat32, -math.MaxFloat32
	for _, id := range gr.Nodes {
		n := a.p.NodeByID(id)
		if n == nil {
			continue
		}
		ok = true
		nx, ny := float32(n.Pos[0]), float32(n.Pos[1])
		x0, y0 = minf(x0, nx), minf(y0, ny)
		if nx+nodeW > x1 {
			x1 = nx + nodeW
		}
		if ny+nodeHeight(n) > y1 {
			y1 = ny + nodeHeight(n)
		}
	}
	return
}

// groupRect è la cornice del gruppo espanso o il riquadro del gruppo compresso.
func (a *App) groupRect(gr *engine.Group) (x, y, w, h float32, ok bool) {
	x0, y0, x1, y1, ok := a.groupBounds(gr)
	if !ok {
		return 0, 0, 0, 0, false
	}
	if gr.Collapsed {
		ins, outs := a.p.GroupPorts(gr)
		rows := len(ins)
		if len(outs) > rows {
			rows = len(outs)
		}
		if rows < 1 {
			rows = 1
		}
		return x0, y0, groupW, headH + sumH + float32(rows)*prowH + 6, true
	}
	return x0 - groupPad, y0 - groupPad - groupHeadH, x1 - x0 + 2*groupPad, y1 - y0 + 2*groupPad + groupHeadH, true
}

// hiddenIn: il gruppo compresso che nasconde il nodo (nil se il nodo è visibile).
func (a *App) hiddenIn(id string) *engine.Group {
	if gr := a.p.GroupOf(id); gr != nil && gr.Collapsed {
		return gr
	}
	return nil
}

// groupPortPos: posizione della porta di confine i di un gruppo compresso.
func (a *App) groupPortPos(gr *engine.Group, i int, in bool) (float32, float32) {
	x, y, w, _, _ := a.groupRect(gr)
	py := y + headH + sumH + float32(i)*prowH + prowH/2 + 1.5
	if in {
		return x - 1, py
	}
	return x + w + 1, py
}

// portWorld: posizione della porta tenendo conto dei gruppi compressi.
func (a *App) portWorld(n *engine.Node, port string, in bool) (float32, float32) {
	if gr := a.hiddenIn(n.ID); gr != nil {
		ins, outs := a.p.GroupPorts(gr)
		list := outs
		if in {
			list = ins
		}
		for i, gp := range list {
			if gp.Node == n.ID && gp.Port == port {
				return a.groupPortPos(gr, i, in)
			}
		}
		x, y, w, _, _ := a.groupRect(gr)
		if in {
			return x - 1, y + headH/2
		}
		return x + w + 1, y + headH/2
	}
	return portPos(n, port, in)
}

// edgeHidden: arco interno a un gruppo compresso.
func (a *App) edgeHidden(e engine.Edge) bool {
	fn, _ := splitRef(e.From)
	tn, _ := splitRef(e.To)
	g1 := a.hiddenIn(fn)
	return g1 != nil && g1 == a.hiddenIn(tn)
}

// groupSelected: il gruppo è selezionato (tutti e soli i suoi nodi).
func (a *App) groupSelected(gr *engine.Group) bool {
	ids := a.selectedIDs()
	if len(ids) != len(gr.Nodes) {
		return false
	}
	for _, id := range gr.Nodes {
		if !a.inSelection(id) {
			return false
		}
	}
	return true
}

// selectedGroup: il gruppo selezionato come tale (clic sulla cornice).
func (a *App) selectedGroup() *engine.Group {
	if a.selGroup == "" {
		return nil
	}
	gr := a.p.GroupByID(a.selGroup)
	if gr == nil || !a.groupSelected(gr) {
		return nil
	}
	return gr
}

// ------------------------------------------------------------------ hit test

// hitGroup individua la parte di un gruppo sotto il punto (coordinate del mondo).
func (g *GraphView) hitGroup(wx, wy float32) hit {
	a := g.a
	// prima i gruppi compressi (sopra), poi le testate delle cornici
	for pass := 0; pass < 2; pass++ {
		for i := len(a.p.Groups) - 1; i >= 0; i-- {
			gr := a.p.Groups[i]
			if gr.Collapsed != (pass == 0) {
				continue
			}
			x, y, w, h, ok := a.groupRect(gr)
			if !ok {
				continue
			}
			bottom := y + h
			if !gr.Collapsed {
				bottom = y + groupHeadH
			}
			if wx < x || wx > x+w || wy < y || wy > bottom {
				continue
			}
			kind := hitGroup
			if wy <= y+headH && wx <= x+groupTogW {
				kind = hitGroupToggle
			}
			return hit{kind: kind, group: gr.ID}
		}
	}
	return hit{}
}

// groupPortHit: porta di confine di un gruppo compresso sotto il punto.
func (g *GraphView) groupPortHit(wx, wy, r float32) hit {
	a := g.a
	for i := len(a.p.Groups) - 1; i >= 0; i-- {
		gr := a.p.Groups[i]
		if !gr.Collapsed {
			continue
		}
		ins, outs := a.p.GroupPorts(gr)
		for j, gp := range outs {
			if x, y := a.groupPortPos(gr, j, false); hypot(wx-x, wy-y) <= r {
				return hit{kind: hitOut, node: gp.Node, port: gp.Port}
			}
		}
		for j, gp := range ins {
			if x, y := a.groupPortPos(gr, j, true); hypot(wx-x, wy-y) <= r {
				return hit{kind: hitIn, node: gp.Node, port: gp.Port}
			}
		}
	}
	return hit{}
}

// ------------------------------------------------------------------ disegno

// groupFrame disegna la cornice di un gruppo espanso (sotto archi e nodi).
func (r *graphRenderer) groupFrame(gr *engine.Group) {
	a := r.g.a
	x, y, w, h, ok := a.groupRect(gr)
	if !ok {
		return
	}
	c := groupColor(gr)
	stroke, sw := color.Color(color.NRGBA{c.R, c.G, c.B, 0xb0}), float32(1.5)
	if a.groupSelected(gr) {
		stroke, sw = colAccent, 2.5
	}
	r.rect(x, y, w, h, color.NRGBA{c.R, c.G, c.B, 0x12}, stroke, sw, 12)
	r.rect(x+1, y+1, w-2, groupHeadH-1, color.NRGBA{c.R, c.G, c.B, 0x38}, color.Transparent, 0, 11)
	r.text("▾", x+9, y+groupHeadH/2, 13, c, fyne.TextStyle{Bold: true}, 14, fyne.TextAlignLeading)
	r.text(gr.Name, x+groupTogW+4, y+groupHeadH/2, 12.5, colText, fyne.TextStyle{Bold: true}, w-groupTogW-80, fyne.TextAlignLeading)
	r.text(fmt.Sprintf(i18n.T("gui.group.count"), len(gr.Nodes)), x+w-10, y+groupHeadH/2, 10, colMuted, fyne.TextStyle{}, 70, fyne.TextAlignTrailing)
}

// groupStatus riassume lo stato dei nodi di un gruppo compresso.
func (a *App) groupStatus(gr *engine.Group) string {
	all, any := true, map[string]bool{}
	for _, id := range gr.Nodes {
		res, ok := a.results[id]
		if !ok {
			all = false
			continue
		}
		any[res.Status] = true
		if res.Status != engine.StOK && res.Status != engine.StSkipped {
			all = false
		}
	}
	switch {
	case any[engine.StError] || any[engine.StBlocked]:
		return engine.StError
	case any[engine.StRunning]:
		return engine.StRunning
	case any[engine.StWaiting]:
		return engine.StWaiting
	case all && any[engine.StOK]:
		return engine.StOK
	}
	return ""
}

// groupBox disegna un gruppo compresso: un riquadro con le porte di confine.
func (r *graphRenderer) groupBox(gr *engine.Group) {
	g := r.g
	a := g.a
	x, y, w, h, ok := a.groupRect(gr)
	if !ok {
		return
	}
	c := groupColor(gr)
	if a.groupSelected(gr) {
		r.rect(x-3, y-3, w+6, h+6, color.Transparent, colAccent, 2, 11)
	}
	st := a.groupStatus(gr)
	r.rect(x, y, w, h, colPanel, a.statusColor(st), 1.5, 9)
	r.rect(x+1, y+1, w-2, headH-1, color.NRGBA{c.R, c.G, c.B, 0x38}, color.Transparent, 0, 8)
	r.rect(x+1.5, y+1.5, 3, headH-3, c, color.Transparent, 0, 1)
	r.text("▸", x+9, y+15, 13, c, fyne.TextStyle{Bold: true}, 14, fyne.TextAlignLeading)
	stText, stW := "", float32(0)
	if st != "" {
		stText = engine.StatusText(st)
		stW = fyne.MeasureText(stText, 10, fyne.TextStyle{}).Width + 6
		r.text(stText, x+w-9, y+15, 10, a.statusColor(st), fyne.TextStyle{}, 80, fyne.TextAlignTrailing)
	}
	r.text(gr.Name, x+groupTogW+4, y+15, 12.5, colText, fyne.TextStyle{Bold: true}, w-groupTogW-14-stW, fyne.TextAlignLeading)
	r.polyline([][2]float32{{x + 1, y + headH}, {x + w - 1, y + headH}}, colBorder, 1)
	sum := gr.Desc
	if sum == "" {
		sum = fmt.Sprintf(i18n.T("gui.group.count"), len(gr.Nodes))
	}
	r.text(sum, x+9, y+headH+sumH/2, 10.5, colMuted, fyne.TextStyle{}, w-18, fyne.TextAlignLeading)
	ins, outs := a.p.GroupPorts(gr)
	small := fyne.TextStyle{}
	half := w/2 - 16
	for i, gp := range ins {
		px, py := a.groupPortPos(gr, i, true)
		fill, stroke := color.Color(colPortOn), color.Color(colEdgeOn)
		if g.hotIn == gp.Ref() {
			fill, stroke = colAccent, colAccent
		}
		r.circle(px, py, 6, fill, stroke)
		r.text(a.groupPortLabel(gp), x+12, py, 10.5, colMuted, small, half, fyne.TextAlignLeading)
	}
	for i, gp := range outs {
		px, py := a.groupPortPos(gr, i, false)
		fill, stroke := color.Color(colPanel2), color.Color(rgba(0x566070, 0x99))
		if res, ok := a.results[gp.Node]; ok && res.Active[gp.Port] {
			fill, stroke = colPortOn, colEdgeOn
		}
		r.circle(px, py, 6, fill, stroke)
		r.text(a.groupPortLabel(gp), x+w-12, py, 10.5, colMuted, small, half, fyne.TextAlignTrailing)
	}
}

// groupPortLabel: «nodo · porta».
func (a *App) groupPortLabel(gp engine.GroupPort) string {
	name := gp.Node
	if n := a.p.NodeByID(gp.Node); n != nil {
		name = nodeTitle(n)
	}
	return name + " · " + portLabel(gp.Port)
}

// ------------------------------------------------------------------ azioni

// groupSelection raggruppa i nodi selezionati (Ctrl+G).
func (a *App) groupSelection() {
	ids := a.selectedIDs()
	if len(ids) < 2 {
		a.setStatus(i18n.T("gui.group.need_two"))
		return
	}
	gr := a.p.AddGroup(fmt.Sprintf(i18n.T("gui.group.default_name"), len(a.p.Groups)+1), ids)
	a.selectGroup(gr.ID)
	a.onEdit(false)
	a.recordUndo() // azione distinta: un passo di annullamento proprio
	a.setStatus(fmt.Sprintf(i18n.T("gui.group.created"), gr.Name))
}

// ungroupSelection separa il gruppo selezionato o i gruppi dei nodi selezionati (Ctrl+Maiusc+G).
func (a *App) ungroupSelection() {
	seen := map[string]bool{}
	for _, id := range a.selectedIDs() {
		if gr := a.p.GroupOf(id); gr != nil && !seen[gr.ID] {
			seen[gr.ID] = true
		}
	}
	if len(seen) == 0 {
		a.setStatus(i18n.T("gui.group.none"))
		return
	}
	for id := range seen {
		a.p.RemoveGroup(id)
	}
	a.selGroup = ""
	a.afterSelect()
	a.onEdit(false)
	a.recordUndo()
}

// selectGroup seleziona i nodi del gruppo e mostra il gruppo nell'ispettore.
func (a *App) selectGroup(id string) {
	gr := a.p.GroupByID(id)
	if gr == nil {
		return
	}
	a.selGroup = id
	a.selectMany(gr.Nodes)
}

// toggleGroup comprime o espande il gruppo.
func (a *App) toggleGroup(id string) {
	gr := a.p.GroupByID(id)
	if gr == nil {
		return
	}
	gr.Collapsed = !gr.Collapsed
	if gr.Collapsed {
		// i nodi nascosti restano selezionati solo come gruppo
		if !a.groupSelected(gr) {
			for _, n := range gr.Nodes {
				if a.inSelection(n) {
					a.selectGroup(id)
					break
				}
			}
		}
	}
	a.renderInspector()
	a.onEdit(false)
	a.recordUndo()
}

// groupInspector: nome, descrizione e colore del gruppo, poi le opzioni comuni dei nodi.
func (a *App) groupInspector(box *fyne.Container, gr *engine.Group) {
	box.Add(styledText(i18n.T("gui.group.title"), 15, colText, fyne.TextStyle{Bold: true}))
	box.Add(styledText(fmt.Sprintf(i18n.T("gui.group.count"), len(gr.Nodes))+" · "+gr.ID, 11, colMuted, fyne.TextStyle{}))
	box.Add(sectionLabel(i18n.T("gui.group.section")))
	box.Add(field(i18n.T("common.name"), entry(gr.Name, gr.ID, false, func(s string) {
		gr.Name = s
		a.onEdit(false)
	}), ""))
	desc := entry(gr.Desc, i18n.T("gui.group.desc_ph"), false, func(s string) { gr.Desc = s; a.onEdit(false) })
	desc.MultiLine = true
	desc.Wrapping = fyne.TextWrapWord
	desc.SetMinRowsVisible(2)
	box.Add(field(i18n.T("gui.group.desc"), desc, ""))
	box.Add(field(i18n.T("gui.group.color"), a.colorSwatches(gr), ""))
	tog := i18n.T("gui.group.collapse")
	if gr.Collapsed {
		tog = i18n.T("gui.group.expand")
	}
	box.Add(container.NewGridWithColumns(2,
		tipButton(tog, i18n.T("gui.group.toggle_tip"), func() { a.toggleGroup(gr.ID) }),
		tipButton(i18n.T("gui.group.ungroup"), i18n.T("gui.group.ungroup_tip"), func() {
			a.p.RemoveGroup(gr.ID)
			a.selGroup = ""
			a.afterSelect()
			a.onEdit(false)
		})))
	var names []string
	for _, id := range gr.Nodes {
		if n := a.p.NodeByID(id); n != nil {
			names = append(names, nodeTitle(n))
		}
	}
	box.Add(help(strings.Join(names, ", ")))
	if len(gr.Nodes) > 1 {
		a.multiFields(box, gr.Nodes)
	} else if n := a.p.NodeByID(gr.Nodes[0]); n != nil {
		box.Add(tipButton(nodeTitle(n), i18n.T("gui.group.open_node"), func() { a.selectNode(n.ID) }))
	}
	box.Add(endSections())
}

// colorSwatches: i colori proposti per il gruppo.
func (a *App) colorSwatches(gr *engine.Group) fyne.CanvasObject {
	row := container.NewGridWithColumns(4)
	for _, hex := range engine.GroupColors {
		hex := hex
		b := widget.NewButton("", func() {
			gr.Color = hex
			a.renderInspector()
			a.onEdit(false)
		})
		if strings.EqualFold(gr.Color, hex) {
			b.SetIcon(theme.ConfirmIcon())
		}
		v, _ := strconv.ParseUint(hex[1:], 16, 32)
		b.Importance = widget.LowImportance
		bg := canvas.NewRectangle(rgb(uint32(v)))
		bg.CornerRadius = 4
		row.Add(container.NewStack(bg, b))
	}
	return row
}
