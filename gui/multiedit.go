//go:build !nogui

// PipeNode Studio — Guido Cauli
//
// Modifica multipla: con più nodi selezionati l'ispettore mostra le sole
// opzioni comuni alla selezione. I campi agiscono su un nodo «delegato»;
// a ogni modifica i campi cambiati del delegato si copiano su tutti i nodi
// selezionati (un solo passo di annullamento).

package gui

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"fyne.io/fyne/v2"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// multiProxy è il nodo delegato della selezione multipla.
type multiProxy struct {
	key    string       // identificativi della selezione, ordinati
	ids    []string     // nodi selezionati
	n      *engine.Node // delegato modificato dai campi
	base   *engine.Node // stato del delegato all'ultima applicazione
	differ []string     // campi con valori diversi tra i nodi
	same   bool         // tutti i nodi sono dello stesso tipo
}

// campi mai copiati: identità, posizione, congelamento
var multiSkip = map[string]bool{"ID": true, "Type": true, "Label": true, "Pos": true, "Frozen": true, "FrozenFile": true}

// campi confrontati con tipi diversi (i soli che i campi comuni modificano)
var multiCommon = map[string]bool{"Timeout": true, "Env": true, "Flags": true, "CRLFToLF": true, "Input": true, "Output": true,
	"OkCodes": true, "Inputs": true, "CPUs": true, "MemLimit": true, "Parallel": true, "Reduce": true, "Conda": true,
	"Host": true, "SSHCommand": true, "Container": true, "Runtime": true, "ContainerNet": true, "Local": true,
	"RunAs": true, "Retries": true, "RetryCodes": true, "RetryFactor": true}

// nodeFieldName è il nome del campo nel file (chiave yaml).
func nodeFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("yaml")
	if i := strings.IndexByte(tag, ','); i >= 0 {
		tag = tag[:i]
	}
	if tag == "" {
		return strings.ToLower(f.Name)
	}
	return tag
}

// newMultiProxy crea il delegato: i valori uguali in tutti i nodi restano,
// quelli diversi si azzerano e si elencano.
func newMultiProxy(ns []*engine.Node, key string) *multiProxy {
	m := &multiProxy{key: key, same: true}
	for _, n := range ns {
		m.ids = append(m.ids, n.ID)
		if n.Type != ns[0].Type {
			m.same = false
		}
	}
	m.n = clone(ns[0])
	pv := reflect.ValueOf(m.n).Elem()
	t := pv.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if multiSkip[f.Name] || (!m.same && !multiCommon[f.Name]) {
			continue
		}
		for _, n := range ns[1:] {
			if !reflect.DeepEqual(reflect.ValueOf(n).Elem().Field(i).Interface(), reflect.ValueOf(ns[0]).Elem().Field(i).Interface()) {
				pv.Field(i).Set(reflect.Zero(f.Type))
				m.differ = append(m.differ, nodeFieldName(f))
				break
			}
		}
	}
	m.base = clone(m.n)
	return m
}

// changed: campi del delegato modificati dall'ultima applicazione.
func (m *multiProxy) changed() []int {
	var out []int
	pv, bv := reflect.ValueOf(m.n).Elem(), reflect.ValueOf(m.base).Elem()
	for i := 0; i < pv.NumField(); i++ {
		name := pv.Type().Field(i).Name
		if multiSkip[name] || (!m.same && !multiCommon[name]) {
			continue
		}
		if !reflect.DeepEqual(pv.Field(i).Interface(), bv.Field(i).Interface()) {
			out = append(out, i)
		}
	}
	return out
}

// applyMulti copia sui nodi selezionati i campi cambiati nel delegato.
func (a *App) applyMulti() {
	m := a.mproxy
	if m == nil || a.applyingMulti {
		return
	}
	idx := m.changed()
	if len(idx) == 0 {
		return
	}
	a.applyingMulti = true
	defer func() { a.applyingMulti = false }()
	prune := false
	for _, id := range m.ids {
		n := a.p.NodeByID(id)
		if n == nil {
			continue
		}
		src := reflect.ValueOf(clone(m.n)).Elem() // copia propria: mappe e puntatori non condivisi
		dst := reflect.ValueOf(n).Elem()
		for _, i := range idx {
			dst.Field(i).Set(src.Field(i))
		}
	}
	t := reflect.TypeOf(*m.n)
	for _, i := range idx {
		name := nodeFieldName(t.Field(i))
		if t.Field(i).Name == "Inputs" {
			prune = true
		}
		for j, d := range m.differ {
			if d == name {
				m.differ = append(m.differ[:j], m.differ[j+1:]...)
				break
			}
		}
	}
	m.base = clone(m.n)
	if prune {
		a.pruneEdges()
	}
}

// multiFields aggiunge all'ispettore le opzioni comuni ai nodi selezionati.
func (a *App) multiFields(box *fyne.Container, ids []string) {
	var ns []*engine.Node
	for _, id := range ids {
		if n := a.p.NodeByID(id); n != nil {
			ns = append(ns, n)
		}
	}
	if len(ns) < 2 {
		return
	}
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	key := strings.Join(sorted, "\x00")
	if a.mproxy == nil || a.mproxy.key != key {
		a.mproxy = newMultiProxy(ns, key)
	}
	m := a.mproxy
	px := m.n
	all := func(ok func(*engine.Node) bool) bool {
		for _, n := range ns {
			if !ok(n) {
				return false
			}
		}
		return true
	}
	start := len(box.Objects)
	switch {
	case m.same:
		box.Add(sectionLabel(i18n.T("gui.sec.general")))
		a.typeFields(box, px)
	case all(func(n *engine.Node) bool { return n.Type == engine.TypeCommand || n.Type == engine.TypeScript }):
		box.Add(sectionLabel(i18n.T("gui.sec.exec")))
		a.execFields(box, px)
		a.coreFields(box, px, true)
		for _, o := range a.ioFields(px) {
			box.Add(o)
		}
	}
	if all((*engine.Node).CanRetry) {
		a.retryFields(box, px)
	}
	if all((*engine.Node).RunsProgram) {
		a.nodeRunAs(box, px)
	}
	if len(box.Objects) == start {
		box.Add(help(i18n.T("gui.multi.no_common")))
		return
	}
	if len(m.differ) > 0 {
		box.Objects = append(box.Objects[:start], append([]fyne.CanvasObject{
			help(fmt.Sprintf(i18n.T("gui.multi.differ"), strings.Join(m.differ, ", ")))}, box.Objects[start:]...)...)
	}
	box.Add(endSections())
}
