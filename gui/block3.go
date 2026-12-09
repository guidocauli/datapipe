//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Blocco 3: congelamento, viste specializzate (tabella, JSON, log), confronto, sweep.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

// ------------------------------------------------------------------ congelamento

func (a *App) freezeButtons(box *fyne.Container, n *engine.Node) {
	if n.Type == engine.TypeInput || n.Type == engine.TypeOutput {
		return
	}
	box.Add(widget.NewSeparator())
	if n.Frozen {
		box.Add(withInfo(help(i18n.T("gui.frozen.short")), i18n.T("gui.frozen.info")+n.FrozenFile+"."))
		box.Add(tipButton(i18n.T("gui.frozen.unfreeze"), i18n.T("gui.tip.unfreeze"), func() {
			a.p.Unfreeze(n)
			a.renderInspector()
			a.afterGraphChange()
		}))
		return
	}
	b := tipButton(i18n.T("gui.frozen.freeze"), i18n.T("gui.frozen.help"), func() {
		oc := a.outcomes[n.ID]
		if err := a.p.Freeze(n, oc); err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		a.setStatus(i18n.T("gui.status.frozen_prefix") + nodeTitle(n) + i18n.T("gui.status.frozen_suffix"))
		a.renderInspector()
		a.afterGraphChange()
	})
	oc := a.outcomes[n.ID]
	if oc == nil || oc.Result.Status != engine.StOK {
		b.Disable()
	} else if oc.Outputs["out"] == nil && oc.Outputs["true"] == nil && oc.Outputs["false"] == nil {
		b.Disable()
		box.Add(b)
		box.Add(help(i18n.T("gui.frozen.streamed")))
		return
	}
	box.Add(b)
}

// ------------------------------------------------------------------ storico degli output

func (a *App) trackOutput(r engine.Result) {
	if r.Status != engine.StOK || r.Out == nil {
		return
	}
	if cur, ok := a.curOut[r.Node]; ok && cur != r.Out.Text {
		a.prevOut[r.Node] = cur
	}
	a.curOut[r.Node] = r.Out.Text
}

// ------------------------------------------------------------------ viste

func (a *App) infoExtraBlock3(n *engine.Node, r engine.Result) []string {
	var out []string
	if r.Out != nil {
		out = append(out, "", i18n.T("gui.frozen.format")+formatName(engine.DetectFormat(r.Out.Text)))
	}
	if n.Frozen {
		out = append(out, i18n.T("gui.frozen.where")+n.FrozenFile)
	}
	return out
}

func formatName(f string) string {
	return map[string]string{"json": "JSON", "csv": "CSV", "tsv": "TSV", "log": "log", "text": i18n.T("gui.format.text")}[f]
}

// showViewBlock3 mostra l'output con la vista adatta al formato.
func (p *preview) showViewBlock3(n *engine.Node, r engine.Result) bool {
	switch p.tab {
	case "diff":
		p.showDiff(n, r)
		return true
	case "out":
	default:
		return false
	}
	if r.Out == nil || r.Out.Binary || r.Out.Size == 0 {
		return false
	}
	f := engine.DetectFormat(r.Out.Text)
	switch f {
	case "json":
		if v, ok := parseJSON(r.Out.Text); ok {
			p.setExtra(jsonTree(v))
			return true
		}
	case "csv", "tsv":
		rows := engine.ParseTable(r.Out.Text, f)
		if r.Out.Truncated && len(rows) > 1 {
			rows = rows[:len(rows)-1] // ultima riga probabilmente tagliata
		}
		if len(rows) >= 2 {
			p.setExtra(p.a.resultTable(n, rows))
			return true
		}
	case "log":
		p.showText()
		p.setBody(previewText(r.Out, r.Message, ""))
		p.colorLog()
		return true
	}
	return false
}

func (p *preview) setExtra(o fyne.CanvasObject) {
	p.last = ""
	p.extra.Objects = []fyne.CanvasObject{o}
	p.extra.Refresh()
}

var (
	styleErr  = &widget.CustomTextGridStyle{FGColor: colErr}
	styleWarn = &widget.CustomTextGridStyle{FGColor: colWarn}
	styleAdd  = &widget.CustomTextGridStyle{FGColor: colOK, BGColor: rgba(0x5cc98b, 0x18)}
	styleDel  = &widget.CustomTextGridStyle{FGColor: colErr, BGColor: rgba(0xf06b6b, 0x18)}
	styleHunk = &widget.CustomTextGridStyle{FGColor: colFaint}
)

func (p *preview) colorLog() {
	for i, l := range strings.Split(p.body.Text(), "\n") {
		u := strings.ToUpper(l)
		switch {
		case strings.Contains(u, "ERROR") || strings.Contains(u, "FATAL") || strings.Contains(u, "FAIL") || strings.Contains(u, "CRIT"):
			p.body.SetRowStyle(i, styleErr)
		case strings.Contains(u, "WARN"):
			p.body.SetRowStyle(i, styleWarn)
		}
	}
}

// ------------------------------------------------------------------ JSON

func parseJSON(s string) (interface{}, bool) {
	t := strings.TrimSpace(s)
	var v interface{}
	if json.Unmarshal([]byte(t), &v) == nil {
		return v, true
	}
	// JSON Lines: un oggetto per riga.
	var arr []interface{}
	for _, l := range strings.Split(t, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		var x interface{}
		if json.Unmarshal([]byte(l), &x) != nil {
			return nil, false
		}
		arr = append(arr, x)
	}
	return arr, len(arr) > 0
}

func jsonTree(root interface{}) fyne.CanvasObject {
	// Ogni nodo dell'albero ha come id il percorso: "", "/0", "/0/name"...
	get := func(uid string) interface{} {
		v := root
		if uid == "" {
			return v
		}
		for _, part := range strings.Split(uid[1:], "/") {
			switch x := v.(type) {
			case map[string]interface{}:
				v = x[unescapeKey(part)]
			case []interface{}:
				i, _ := strconv.Atoi(part)
				if i < len(x) {
					v = x[i]
				}
			}
		}
		return v
	}
	children := func(uid string) []string {
		switch x := get(uid).(type) {
		case map[string]interface{}:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			out := make([]string, len(keys))
			for i, k := range keys {
				out[i] = uid + "/" + escapeKey(k)
			}
			return out
		case []interface{}:
			n := len(x)
			if n > 2000 {
				n = 2000
			}
			out := make([]string, n)
			for i := 0; i < n; i++ {
				out[i] = uid + "/" + strconv.Itoa(i)
			}
			return out
		}
		return nil
	}
	isBranch := func(uid string) bool {
		switch get(uid).(type) {
		case map[string]interface{}, []interface{}:
			return true
		}
		return false
	}
	tree := widget.NewTree(
		func(uid widget.TreeNodeID) []widget.TreeNodeID { return children(uid) },
		func(uid widget.TreeNodeID) bool { return isBranch(uid) },
		func(bool) fyne.CanvasObject {
			l := widget.NewLabel("")
			l.TextStyle = fyne.TextStyle{Monospace: true}
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(uid widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
			key := i18n.T("gui.tree.root")
			if uid != "" {
				key = unescapeKey(uid[strings.LastIndex(uid, "/")+1:])
			}
			v := get(uid)
			var desc string
			switch x := v.(type) {
			case map[string]interface{}:
				desc = fmt.Sprintf("{%d}", len(x))
			case []interface{}:
				desc = fmt.Sprintf("[%d]", len(x))
			case string:
				desc = strconv.Quote(x)
			case nil:
				desc = "null"
			default:
				b, _ := json.Marshal(x)
				desc = string(b)
			}
			o.(*widget.Label).SetText(key + ": " + desc)
		})
	tree.Root = ""
	tree.OpenBranch("")
	return tree
}

func escapeKey(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}
func unescapeKey(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~1", "/"), "~0", "~")
}

// ------------------------------------------------------------------ tabella

type sortTable struct {
	head []string
	rows [][]string
	col  int
	desc bool
	t    *widget.Table
}

// resultTable è la vista a tabella dell'output di n, con la scelta
// dell'intestazione e l'esportazione.
func (a *App) resultTable(n *engine.Node, rows [][]string) fyne.CanvasObject {
	head := widget.NewCheck(i18n.T("gui.ctx.header"), nil)
	head.SetChecked(!n.NoHeader)
	head.OnChanged = func(v bool) {
		if v == !n.NoHeader {
			return
		}
		n.NoHeader = !v
		a.markDirty()
		a.pv.update()
	}
	var sub []*fyne.MenuItem
	for _, f := range engine.TableFormats {
		f := f
		sub = append(sub, fyne.NewMenuItem(exportLabel(f), func() { a.exportResult(n.ID, f) }))
	}
	var exp *widget.Button
	exp = widget.NewButtonWithIcon(i18n.T("gui.ctx.export"), iconExport, func() {
		widget.ShowPopUpMenuAtRelativePosition(fyne.NewMenu("", sub...), a.win.Canvas(), fyne.NewPos(0, exp.Size().Height), exp)
	})
	exp.Importance = widget.LowImportance
	if a.resultPacket(n) == nil {
		exp.Disable()
	}
	return newSortTable(rows, !n.NoHeader, container.NewHBox(head, exp))
}

// newSortTable: header = la prima riga è l'intestazione (altrimenti le
// colonne si numerano); tools va nella barra in basso.
func newSortTable(all [][]string, header bool, tools fyne.CanvasObject) fyne.CanvasObject {
	st := &sortTable{col: -1}
	if header {
		st.head, st.rows = all[0], all[1:]
	} else {
		st.rows = all
		w := 0
		for _, r := range all {
			w = max(w, len(r))
		}
		for c := 0; c < w; c++ {
			st.head = append(st.head, strconv.Itoa(c+1))
		}
	}
	cols := len(st.head)
	for _, r := range st.rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	st.t = widget.NewTableWithHeaders(
		func() (int, int) { return len(st.rows), cols },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.TextStyle = fyne.TextStyle{Monospace: true}
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			v := ""
			if id.Row < len(st.rows) && id.Col < len(st.rows[id.Row]) {
				v = st.rows[id.Row][id.Col]
			}
			o.(*widget.Label).SetText(v)
		})
	st.t.ShowHeaderColumn = false
	st.t.CreateHeader = func() fyne.CanvasObject {
		b := widget.NewButton("", nil)
		b.Alignment = widget.ButtonAlignLeading
		b.Importance = widget.LowImportance
		return b
	}
	st.t.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		b := o.(*widget.Button)
		if id.Col < 0 {
			b.SetText("")
			return
		}
		name := ""
		if id.Col < len(st.head) {
			name = st.head[id.Col]
		}
		if st.col == id.Col {
			if st.desc {
				name += " ▼"
			} else {
				name += " ▲"
			}
		}
		b.SetText(name)
		col := id.Col
		b.OnTapped = func() { st.sortBy(col) }
	}
	for c := 0; c < cols; c++ {
		w := 60
		if c < len(st.head) {
			w = len([]rune(st.head[c]))*8 + 40
		}
		for i, r := range st.rows {
			if i > 200 {
				break
			}
			if c < len(r) && len([]rune(r[c]))*8+24 > w {
				w = len([]rune(r[c]))*8 + 24
			}
		}
		if w > 320 {
			w = 320
		}
		st.t.SetColumnWidth(c, float32(w))
	}
	label := widget.NewLabel(fmt.Sprintf(i18n.T("gui.table.summary"), len(st.rows), cols))
	label.Importance = widget.LowImportance
	bottom := fyne.CanvasObject(label)
	if tools != nil {
		bottom = container.NewBorder(nil, nil, label, tools)
	}
	return container.NewBorder(nil, bottom, nil, nil, st.t)
}

func (st *sortTable) sortBy(c int) {
	if st.col == c {
		st.desc = !st.desc
	} else {
		st.col, st.desc = c, false
	}
	cell := func(r []string) string {
		if c < len(r) {
			return r[c]
		}
		return ""
	}
	sort.SliceStable(st.rows, func(i, j int) bool {
		a, b := cell(st.rows[i]), cell(st.rows[j])
		fa, ea := strconv.ParseFloat(strings.TrimSpace(a), 64)
		fb, eb := strconv.ParseFloat(strings.TrimSpace(b), 64)
		less := a < b
		if ea == nil && eb == nil {
			less = fa < fb
		}
		if st.desc {
			return !less && a != b
		}
		return less
	})
	st.t.Refresh()
}

// ------------------------------------------------------------------ confronto

func (p *preview) showDiff(n *engine.Node, r engine.Result) {
	a := p.a
	cur := ""
	if r.Out != nil {
		cur = r.Out.Text
	}
	ref, isRef := a.refs[n.ID]
	if !isRef {
		ref = a.prevOut[n.ID]
	}
	pin := tipButton(i18n.T("gui.diff.pin"), i18n.T("gui.diff.set_ref"), func() {
		a.refs[n.ID] = cur
		p.update()
	})
	var top fyne.CanvasObject
	what := i18n.T("gui.diff.vs_previous")
	if isRef {
		what = i18n.T("gui.diff.vs_ref")
		top = container.NewBorder(nil, nil, widget.NewLabel(what), container.NewHBox(pin, tipButton(i18n.T("gui.diff.unpin"), i18n.T("gui.diff.clear_ref"), func() {
			delete(a.refs, n.ID)
			p.update()
		})))
	} else {
		top = container.NewBorder(nil, nil, widget.NewLabel(what), pin)
	}
	tg := widget.NewTextGrid()
	tg.Scroll = fyne.ScrollBoth
	if !isRef && ref == "" {
		tg.SetText(i18n.T("gui.diff.none_prev"))
	} else {
		d, trunc := engine.LineDiff(ref, cur)
		txt, add, del := engine.FormatDiff(d, 3)
		if add == 0 && del == 0 {
			txt = i18n.T("gui.diff.same")
		} else {
			txt = fmt.Sprintf(i18n.T("gui.diff.counts"), add, del) + txt
			if trunc {
				txt += i18n.T("gui.diff.limited")
			}
		}
		tg.SetText(strings.TrimRight(txt, "\n"))
		for i, l := range strings.Split(tg.Text(), "\n") {
			switch {
			case strings.HasPrefix(l, "+ "):
				tg.SetRowStyle(i, styleAdd)
			case strings.HasPrefix(l, "- "):
				tg.SetRowStyle(i, styleDel)
			case l == "@@" || i == 0:
				tg.SetRowStyle(i, styleHunk)
			}
		}
	}
	p.setExtra(container.NewBorder(top, nil, nil, nil, tg))
}

// ------------------------------------------------------------------ sweep

func (a *App) sweepDialog(v *engine.Var) {
	spec := ""
	if v.Min != nil && v.Max != nil {
		step := 1.0
		if v.Step != nil && *v.Step > 0 {
			step = *v.Step
		}
		if (*v.Max-*v.Min)/step > 20 {
			step = (*v.Max - *v.Min) / 10
		}
		spec = fmt.Sprintf("%s:%s:%s", fnum(*v.Min), fnum(*v.Max), fnum(step))
	}
	values := widget.NewEntry()
	values.SetText(spec)
	values.SetPlaceHolder(i18n.T("gui.sweep.values_ph"))
	var names []string
	ids := map[string]string{}
	sel := ""
	for _, n := range a.p.Nodes {
		label := nodeTitle(n) + " (" + n.ID + ")"
		names = append(names, label)
		ids[label] = n.ID
		if a.isSelected(n.ID) {
			sel = label
		}
	}
	if sel == "" {
		if sinks := engine.Sinks(a.p); len(sinks) > 0 {
			for l, id := range ids {
				if id == sinks[len(sinks)-1] {
					sel = l
				}
			}
		}
	}
	node := widget.NewSelect(names, nil)
	node.SetSelected(sel)
	dialog.ShowForm(i18n.T("gui.sweep.title_prefix")+v.Name+"}", i18n.T("gui.sweep.start"), i18n.T("common.cancel"), []*widget.FormItem{
		widget.NewFormItem(i18n.T("gui.sweep.values"), values),
		widget.NewFormItem(i18n.T("gui.sweep.node"), node),
	}, func(ok bool) {
		if !ok {
			return
		}
		vals, err := engine.ParseValues(values.Text)
		if err != nil {
			dialog.ShowError(err, a.win)
			return
		}
		if ids[node.Selected] == "" {
			dialog.ShowInformation(i18n.T("gui.sweep.title"), i18n.T("gui.sweep.pick_node"), a.win)
			return
		}
		a.runSweep(v.Name, vals, ids[node.Selected])
	}, a.win)
}

func fnum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func (a *App) runSweep(varName string, vals []string, nodeID string) {
	type row struct {
		value, status, lines, first, text string
		ok                                bool
	}
	// Una riga per valore, nell'ordine dei valori: gli esiti arrivano in parallelo.
	rows := make([]row, len(vals))
	for i, v := range vals {
		rows[i] = row{value: v, status: i18n.T("gui.sweep.waiting"), ok: true}
	}
	done := 0
	out := widget.NewTextGrid()
	out.Scroll = fyne.ScrollBoth
	progress := widget.NewProgressBar()
	progress.Max = float64(len(vals))
	var table *widget.Table
	table = widget.NewTable(
		func() (int, int) { return len(rows) + 1, 4 },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			if id.Row == 0 {
				l.TextStyle = fyne.TextStyle{Bold: true}
				l.SetText([]string{varName, i18n.T("gui.col.status"), i18n.T("gui.col.lines"), i18n.T("gui.sweep.first_line")}[id.Col])
				return
			}
			l.TextStyle = fyne.TextStyle{Monospace: id.Col != 1}
			r := rows[id.Row-1]
			l.Importance = widget.MediumImportance
			if id.Col == 1 && !r.ok {
				l.Importance = widget.DangerImportance
			}
			l.SetText([]string{r.value, r.status, r.lines, r.first}[id.Col])
		})
	table.SetColumnWidth(0, 110)
	table.SetColumnWidth(1, 90)
	table.SetColumnWidth(2, 70)
	table.SetColumnWidth(3, 420)
	table.OnSelected = func(id widget.TableCellID) {
		if id.Row > 0 && id.Row-1 < len(rows) {
			out.SetText(rows[id.Row-1].text)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	split := container.NewVSplit(table, out)
	split.Offset = 0.45
	content := container.NewBorder(progress, nil, nil, nil, split)
	d := dialog.NewCustom(fmt.Sprintf(i18n.T("gui.sweep.result_title"), varName, nodeTitle(a.p.NodeByID(nodeID))), i18n.T("common.close"), content, a.win)
	d.SetOnClosed(cancel)
	d.Resize(fyne.NewSize(900, 600))
	d.Show()
	p := clone(a.p)
	p.Dir = a.p.Dir
	go func() {
		engine.Sweep(ctx, p, varName, vals, a.runOptions(engine.ModeSample), func(i int, run engine.SweepRun) {
			res := run.Results[nodeID]
			rw := row{value: run.Value, status: engine.StatusText(res.Status), ok: res.Status == engine.StOK}
			if run.Err != nil {
				rw.status, rw.ok, rw.text = i18n.T("status.error"), false, run.Err.Error()
			}
			if res.Out != nil {
				rw.lines = strconv.Itoa(res.Out.Lines)
				rw.text = res.Out.Text
				for _, l := range strings.Split(res.Out.Text, "\n") {
					if strings.TrimSpace(l) != "" {
						rw.first = l
						break
					}
				}
			}
			if rw.text == "" {
				rw.text = res.Message
			}
			fyne.Do(func() {
				rows[i] = rw
				done++
				progress.SetValue(float64(done))
				table.Refresh()
				if done == 1 {
					table.Select(widget.TableCellID{Row: i + 1, Col: 0})
				}
			})
		})
	}()
}

var _ = color.Black
