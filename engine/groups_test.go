// PipeNode Studio — Guido Cauli

package engine

import (
	"reflect"
	"strings"
	"testing"
)

func groupPipe() *Pipeline {
	return &Pipeline{Name: "g", Nodes: []*Node{
		{ID: "in1", Type: TypeInput, Source: "text", Text: "b\na\n"},
		{ID: "cmd1", Type: TypeCommand, Program: "sort"},
		{ID: "cmd2", Type: TypeCommand, Program: "uniq"},
		{ID: "out1", Type: TypeOutput, Path: "x.txt"},
		{ID: "out2", Type: TypeOutput, Path: "e.txt"},
	}, Edges: []Edge{{"in1.out", "cmd1.in"}, {"cmd1.out", "cmd2.in"}, {"cmd2.out", "out1.in"}, {"cmd1.err", "out2.in"}}}
}

func TestGroupsModel(t *testing.T) {
	p := groupPipe()
	g := p.AddGroup("Ordina", []string{"cmd1", "cmd2"})
	if g.ID != "group1" || g.Color == "" || p.GroupOf("cmd2") != g || p.GroupOf("in1") != nil {
		t.Fatalf("gruppo: %+v", g)
	}
	ins, outs := p.GroupPorts(g)
	if !reflect.DeepEqual(ins, []GroupPort{{"cmd1", "in"}}) {
		t.Errorf("ingressi %v", ins)
	}
	if !reflect.DeepEqual(outs, []GroupPort{{"cmd2", "out"}, {"cmd1", "err"}}) {
		t.Errorf("uscite %v", outs)
	}
	// un nodo in un solo gruppo: il nuovo gruppo lo prende
	g2 := p.AddGroup("Altro", []string{"cmd2", "out1"})
	if p.GroupOf("cmd2") != g2 || len(g.Nodes) != 1 {
		t.Fatalf("nodo in due gruppi: %v %v", g.Nodes, g2.Nodes)
	}
	// nodi eliminati: il gruppo si svuota e sparisce
	p.Nodes = p.Nodes[:2]
	p.CleanGroups()
	if len(p.Groups) != 1 || p.Groups[0] != g {
		t.Fatalf("pulizia: %+v", p.Groups)
	}
	p.RemoveGroup(g.ID)
	if p.Groups != nil {
		t.Fatal("separazione")
	}
}

func TestGroupsFileAndExports(t *testing.T) {
	p := groupPipe()
	base, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	g := p.AddGroup("Ordina", []string{"cmd1", "cmd2"})
	g.Desc, g.Collapsed = "ordina e toglie i doppioni", true
	b, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if v := RequiredFormat(p); v != 1 {
		t.Errorf("i gruppi cambiano la versione: %d", v)
	}
	if u := UnknownFields(b); len(u) > 0 {
		t.Errorf("campi sconosciuti: %v", u)
	}
	if !strings.Contains(string(b), "groups:") || !strings.Contains(string(b), "nodes: [cmd1, cmd2]") {
		t.Errorf("YAML:\n%s", b)
	}
	q, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Groups) != 1 || !reflect.DeepEqual(*q.Groups[0], *g) {
		t.Fatalf("rilettura: %+v", q.Groups)
	}
	sh, err := ExportBash(q, "t")
	if err != nil {
		t.Fatal(err)
	}
	if sh != base {
		t.Error("i gruppi cambiano l'esportazione bash")
	}
	// gruppi incoerenti nel file: ripuliti alla lettura
	bad := strings.Replace(string(b), "nodes: [cmd1, cmd2]", "nodes: [cmd1, nessuno, cmd1]", 1)
	bad = strings.Replace(bad, "groups:\n", "groups:\n  - id: vuoto\n    name: v\n    nodes: []\n", 1)
	r, err := Parse([]byte(bad))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Groups) != 1 || !reflect.DeepEqual(r.Groups[0].Nodes, []string{"cmd1"}) {
		t.Fatalf("pulizia alla lettura: %+v", r.Groups)
	}
	// un campo sconosciuto in un gruppo si segnala
	if u := UnknownFields([]byte(strings.Replace(string(b), "collapsed: true", "collapsed: true\n    colore: rosso", 1))); len(u) != 1 || !strings.Contains(u[0], "colore") {
		t.Errorf("campo sconosciuto nel gruppo: %v", u)
	}
}
