// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Test delle versioni del formato, delle migrazioni e dei campi sconosciuti.

package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestFormatVersionOnSave(t *testing.T) {
	p := &Pipeline{Name: "x", Nodes: []*Node{textIn("a", "1")}}
	b, _ := p.Marshal()
	if !strings.HasPrefix(string(b), "pipenode: 1\n") {
		t.Fatalf("una pipeline semplice resta al formato 1:\n%s", b)
	}
	for name, mod := range map[string]func(*Pipeline){
		"conda":    func(p *Pipeline) { p.Nodes[0].Conda = "env.yml" },
		"type":     func(p *Pipeline) { p.Vars = []Var{{Name: "n", Type: VarInt, Value: "1"}} },
		"module":   func(p *Pipeline) { p.Nodes = append(p.Nodes, &Node{ID: "s", Type: TypeSub, Pipeline: "module:x@^1"}) },
		"version":  func(p *Pipeline) { p.ModVersion = "1.0.0" },
		"cluster":  func(p *Pipeline) { p.Settings = &Settings{Cluster: ClusterSlurm} },
		"memlimit": func(p *Pipeline) { p.Nodes[0].MemLimit = 100 },
	} {
		q := clonePipeline(p)
		mod(q)
		b, _ := q.Marshal()
		if !strings.HasPrefix(string(b), "pipenode: 2\n") {
			t.Errorf("%s: formato 2 atteso:\n%s", name, b)
		}
		// e si rilegge
		if _, err := Parse(b); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func clonePipeline(p *Pipeline) *Pipeline {
	b, _ := p.Marshal()
	q, _ := Parse(b)
	return q
}

func TestFormatTooNewAndMigrations(t *testing.T) {
	_, err := Parse([]byte("pipenode: 9\nname: x\nnodes: []\n"))
	if err == nil || !strings.Contains(err.Error(), "9") {
		t.Fatalf("versione troppo nuova: %v", err)
	}
	if _, err := Parse([]byte("pipenode: abc\n")); err == nil {
		t.Error("versione non numerica accettata")
	}
	if p, err := Parse([]byte("name: senza versione\nnodes: []\n")); err != nil || p.Name != "senza versione" {
		t.Errorf("file senza versione: %v", err)
	}
	// catena di migrazioni: da 1 si applicano in ordine fino all'ultima
	saved := migrations
	defer func() { migrations = saved }()
	var order []int
	migrations = []migration{
		{from: 1, run: func(r *yaml.Node) error {
			order = append(order, 1)
			// rinomina un campo, come farebbe una migrazione vera
			if n := mapGet(r, "titolo"); n != nil {
				for i := 0; i+1 < len(r.Content); i += 2 {
					if r.Content[i].Value == "titolo" {
						r.Content[i].Value = "name"
					}
				}
			}
			return nil
		}},
		{from: 2, run: func(*yaml.Node) error { order = append(order, 2); return nil }},
	}
	p, err := Parse([]byte("pipenode: 1\ntitolo: vecchio\nnodes: []\n"))
	if err != nil || p.Name != "vecchio" || len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("migrazioni: %v %v %v", p, err, order)
	}
	order = nil
	if _, err := Parse([]byte("pipenode: 2\nnodes: []\n")); err != nil || len(order) != 1 || order[0] != 2 {
		t.Fatalf("dalla 2: %v %v", err, order)
	}
	migrations = []migration{{from: 1, run: func(*yaml.Node) error { return errors.New("rotta") }}}
	if _, err := Parse([]byte("pipenode: 1\nnodes: []\n")); err == nil || !strings.Contains(err.Error(), "rotta") {
		t.Errorf("errore di migrazione: %v", err)
	}
}

func TestUnknownFields(t *testing.T) {
	src := `pipenode: 2
name: x
nmae: typo
settings: {sample_lines: 5, sampel_kb: 3}
vars:
  - {name: a, value: "1", tipe: int}
nodes:
  - id: n1
    type: command
    program: sort
    argz: [-r]
edges:
  - {from: n1.out, too: x.in}
  - [n1.out, x.in]
`
	got := UnknownFields([]byte(src))
	want := []string{"nmae", "sampel_kb", "tipe", "argz", "too"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i, w := range want {
		if !strings.Contains(got[i], `"`+w+`"`) {
			t.Errorf("%d: %s, atteso %s", i, got[i], w)
		}
	}
	if !strings.Contains(got[3], "n1") || !strings.Contains(got[0], "3") {
		t.Errorf("posizione: %v", got)
	}
	// tutti i campi scritti da Marshal sono conosciuti
	p := &Pipeline{Name: "x", ModVersion: "1.0.0", Description: "d", Settings: &Settings{Cluster: ClusterSlurm, ClusterArgs: []string{"a"}},
		Vars:  []Var{{Name: "v", Type: VarChoice, Choices: []string{"a"}, Value: "a", Desc: "d", Required: true}},
		Nodes: []*Node{{ID: "c", Type: TypeCommand, Program: "x", Conda: "e.yml", MemLimit: 5, Local: true, Env: map[string]string{"A": "1"}}}}
	b, _ := p.Marshal()
	if u := UnknownFields(b); len(u) != 0 {
		t.Errorf("campi di Marshal sconosciuti: %v", u)
	}
}

// Gli esempi distribuiti non hanno campi sconosciuti e dichiarano il formato giusto.
func TestExamplesFormat(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "examples", "*", "*.pipe.yaml"))
	more, _ := filepath.Glob(filepath.Join("..", "examples", "*", "*", "*.pipe.yaml"))
	files = append(files, more...)
	if len(files) < 10 {
		t.Fatalf("esempi non trovati: %v", files)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if u := UnknownFields(b); len(u) > 0 {
			t.Errorf("%s: %v", f, u)
		}
		p, err := Parse(b)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		// su Windows git può riportare i file con \r\n
		if want := fmt.Sprintf("pipenode: %d\n", RequiredFormat(p)); !strings.Contains(strings.ReplaceAll(string(b), "\r\n", "\n"), want) {
			t.Errorf("%s: atteso %q", f, strings.TrimSpace(want))
		}
	}
}
