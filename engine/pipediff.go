// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Confronto tra due versioni di una pipeline: nodi aggiunti, tolti e
// modificati (campo per campo), archi, variabili, impostazioni e intestazione.
// I nodi si riconoscono dall'id; lo spostamento nel canvas conta a parte.
package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Tipi di cambiamento.
const (
	DiffAdded   = "added"
	DiffRemoved = "removed"
	DiffChanged = "changed"
	DiffMoved   = "moved" // solo la posizione nel canvas
)

// FieldChange è un campo cambiato, con i valori in forma leggibile.
type FieldChange struct {
	Field string `json:"field"`
	Old   string `json:"old,omitempty"`
	New   string `json:"new,omitempty"`
}

// ItemChange è un nodo, una variabile o un arco cambiato.
type ItemChange struct {
	Kind   string        `json:"kind"`
	ID     string        `json:"id"`
	Label  string        `json:"label,omitempty"`
	Type   string        `json:"type,omitempty"`
	Fields []FieldChange `json:"fields,omitempty"`
}

// PipelineDiff è il confronto tra una pipeline A (prima) e B (dopo).
type PipelineDiff struct {
	Meta     []FieldChange `json:"meta,omitempty"`
	Settings []FieldChange `json:"settings,omitempty"`
	Vars     []ItemChange  `json:"vars,omitempty"`
	Nodes    []ItemChange  `json:"nodes,omitempty"`
	Edges    []ItemChange  `json:"edges,omitempty"`
}

// Empty indica che le due pipeline sono uguali (posizioni comprese).
func (d *PipelineDiff) Empty() bool {
	return len(d.Meta) == 0 && len(d.Settings) == 0 && len(d.Vars) == 0 && len(d.Nodes) == 0 && len(d.Edges) == 0
}

// Count conta i cambiamenti che contano (gli spostamenti esclusi).
func (d *PipelineDiff) Count() int {
	n := len(d.Meta) + len(d.Settings) + len(d.Vars) + len(d.Edges)
	for _, c := range d.Nodes {
		if c.Kind != DiffMoved {
			n++
		}
	}
	return n
}

// NodeKinds mappa id del nodo -> tipo di cambiamento (per evidenziare il canvas).
func (d *PipelineDiff) NodeKinds() map[string]string {
	m := map[string]string{}
	for _, c := range d.Nodes {
		m[c.ID] = c.Kind
	}
	return m
}

// fields trasforma un valore in una mappa campo -> testo leggibile (JSON
// compatto per liste e mappe, il testo così com'è per le stringhe).
func fields(v interface{}, skip ...string) map[string]string {
	b, _ := json.Marshal(v)
	var m map[string]interface{}
	json.Unmarshal(b, &m)
	out := map[string]string{}
	for k, val := range m {
		if contains(skip, k) || isZeroJSON(val) {
			continue
		}
		out[k] = showJSON(val)
	}
	return out
}

func isZeroJSON(v interface{}) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case float64:
		return x == 0
	case []interface{}:
		return len(x) == 0
	case map[string]interface{}:
		return len(x) == 0
	}
	return false
}

func showJSON(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func diffFields(a, b map[string]string) []FieldChange {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	var out []FieldChange
	for k := range keys {
		if a[k] != b[k] {
			out = append(out, FieldChange{Field: k, Old: a[k], New: b[k]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Field < out[j].Field })
	return out
}

// DiffPipelines confronta a (prima) con b (dopo).
func DiffPipelines(a, b *Pipeline) *PipelineDiff {
	d := &PipelineDiff{}
	meta := func(p *Pipeline) map[string]string {
		return map[string]string{"name": p.Name, "version": p.ModVersion, "description": p.Description}
	}
	d.Meta = diffFields(meta(a), meta(b))
	sa, sb := a.Settings, b.Settings
	if sa == nil {
		sa = &Settings{}
	}
	if sb == nil {
		sb = &Settings{}
	}
	d.Settings = diffFields(fields(sa), fields(sb))

	// variabili
	va, vb := map[string]Var{}, map[string]Var{}
	var vnames []string
	for _, v := range a.Vars {
		va[v.Name] = v
		vnames = append(vnames, v.Name)
	}
	for _, v := range b.Vars {
		vb[v.Name] = v
		if _, ok := va[v.Name]; !ok {
			vnames = append(vnames, v.Name)
		}
	}
	for _, name := range vnames {
		x, inA := va[name]
		y, inB := vb[name]
		switch {
		case !inB:
			d.Vars = append(d.Vars, ItemChange{Kind: DiffRemoved, ID: name, Fields: diffFields(fields(x, "name"), nil)})
		case !inA:
			d.Vars = append(d.Vars, ItemChange{Kind: DiffAdded, ID: name, Fields: diffFields(nil, fields(y, "name"))})
		case !reflect.DeepEqual(x, y):
			d.Vars = append(d.Vars, ItemChange{Kind: DiffChanged, ID: name, Fields: diffFields(fields(x, "name"), fields(y, "name"))})
		}
	}

	// nodi, nell'ordine di b seguito dai tolti nell'ordine di a
	na := map[string]*Node{}
	for _, n := range a.Nodes {
		na[n.ID] = n
	}
	inB := map[string]bool{}
	for _, n := range b.Nodes {
		inB[n.ID] = true
		o, ok := na[n.ID]
		if !ok {
			d.Nodes = append(d.Nodes, ItemChange{Kind: DiffAdded, ID: n.ID, Label: n.Name(), Type: n.Type,
				Fields: diffFields(nil, fields(n, "id", "pos"))})
			continue
		}
		fc := diffFields(fields(o, "id", "pos"), fields(n, "id", "pos"))
		switch {
		case len(fc) > 0:
			d.Nodes = append(d.Nodes, ItemChange{Kind: DiffChanged, ID: n.ID, Label: n.Name(), Type: n.Type, Fields: fc})
		case o.Pos != n.Pos:
			d.Nodes = append(d.Nodes, ItemChange{Kind: DiffMoved, ID: n.ID, Label: n.Name(), Type: n.Type})
		}
	}
	for _, n := range a.Nodes {
		if !inB[n.ID] {
			d.Nodes = append(d.Nodes, ItemChange{Kind: DiffRemoved, ID: n.ID, Label: n.Name(), Type: n.Type,
				Fields: diffFields(fields(n, "id", "pos"), nil)})
		}
	}

	// archi
	ea, eb := map[string]bool{}, map[string]bool{}
	for _, e := range a.Edges {
		ea[e.From+" → "+e.To] = true
	}
	for _, e := range b.Edges {
		k := e.From + " → " + e.To
		eb[k] = true
		if !ea[k] {
			d.Edges = append(d.Edges, ItemChange{Kind: DiffAdded, ID: k})
		}
	}
	for _, e := range a.Edges {
		if k := e.From + " → " + e.To; !eb[k] {
			d.Edges = append(d.Edges, ItemChange{Kind: DiffRemoved, ID: k})
		}
	}
	return d
}

func clip(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", "⏎")
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// FormatFieldChange descrive un campo cambiato su una riga.
func FormatFieldChange(f FieldChange) string {
	switch {
	case f.Old == "":
		return fmt.Sprintf("%s: + %s", f.Field, clip(f.New, 100))
	case f.New == "":
		return fmt.Sprintf("%s: − %s", f.Field, clip(f.Old, 100))
	}
	return fmt.Sprintf("%s: %s → %s", f.Field, clip(f.Old, 60), clip(f.New, 60))
}

func diffSign(kind string) string {
	switch kind {
	case DiffAdded:
		return "+"
	case DiffRemoved:
		return "−"
	case DiffMoved:
		return "↔"
	}
	return "~"
}

// FormatPipelineDiff descrive il confronto in testo, una riga per cambiamento.
// Con moved=false gli spostamenti nel canvas non compaiono.
func FormatPipelineDiff(d *PipelineDiff, labelA, labelB string, moved bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ %s\n", labelA, labelB)
	if d.Count() == 0 {
		b.WriteString(i18n.T("eng.diff.same") + "\n")
		if !moved {
			return b.String()
		}
	}
	section := func(title string) { fmt.Fprintf(&b, "\n%s\n", title) }
	if len(d.Meta) > 0 {
		section(i18n.T("eng.diff.meta"))
		for _, f := range d.Meta {
			fmt.Fprintf(&b, "  ~ %s\n", FormatFieldChange(f))
		}
	}
	if len(d.Settings) > 0 {
		section(i18n.T("eng.diff.settings"))
		for _, f := range d.Settings {
			fmt.Fprintf(&b, "  ~ %s\n", FormatFieldChange(f))
		}
	}
	if len(d.Vars) > 0 {
		section(i18n.T("eng.diff.vars"))
		for _, c := range d.Vars {
			fmt.Fprintf(&b, "  %s %s\n", diffSign(c.Kind), c.ID)
			if c.Kind == DiffChanged {
				for _, f := range c.Fields {
					fmt.Fprintf(&b, "      %s\n", FormatFieldChange(f))
				}
			}
		}
	}
	var nodes []ItemChange
	for _, c := range d.Nodes {
		if moved || c.Kind != DiffMoved {
			nodes = append(nodes, c)
		}
	}
	if len(nodes) > 0 {
		section(i18n.T("eng.diff.nodes"))
		for _, c := range nodes {
			fmt.Fprintf(&b, "  %s %s (%s, %s)\n", diffSign(c.Kind), c.ID, c.Label, c.Type)
			if c.Kind == DiffChanged {
				for _, f := range c.Fields {
					fmt.Fprintf(&b, "      %s\n", FormatFieldChange(f))
				}
			}
		}
	}
	if len(d.Edges) > 0 {
		section(i18n.T("eng.diff.edges"))
		for _, c := range d.Edges {
			fmt.Fprintf(&b, "  %s %s\n", diffSign(c.Kind), c.ID)
		}
	}
	return b.String()
}
