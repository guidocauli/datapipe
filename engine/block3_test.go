// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFreeze(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "count")
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "x\n"), cmd("slow", "sh", "-c", "echo . >> "+counter+"; tr x y"), cmd("up", "tr", "a-z", "A-Z")},
		Edges: []Edge{{"a.out", "slow.in"}, {"slow.out", "up.in"}}}
	outs := run(t, p, Options{})
	if err := p.Freeze(p.NodeByID("slow"), outs["slow"]); err != nil {
		t.Fatal(err)
	}
	// Anche cambiando l'input il nodo congelato non riparte.
	p.Nodes[0].Text = "zzz\n"
	outs = run(t, p, Options{Mode: ModeFull})
	b, _ := os.ReadFile(counter)
	if strings.Count(string(b), ".") != 1 || data(outs["up"], "out") != "Y\n" {
		t.Fatalf("congelato rieseguito o dati sbagliati: %q %q", b, data(outs["up"], "out"))
	}
	if !strings.Contains(outs["slow"].Result.Message, "congelato") || outs["slow"].Result.Node != "slow" {
		t.Fatal(outs["slow"].Result.Message)
	}
	// Persistente nel file della pipeline.
	path := filepath.Join(dir, "p.pipe.yaml")
	p.Save(path)
	q, _ := Load(path)
	outs = run(t, q, Options{})
	if data(outs["up"], "out") != "Y\n" {
		t.Fatal("congelamento non salvato")
	}
	p.Unfreeze(p.NodeByID("slow"))
	outs = run(t, p, Options{})
	if data(outs["up"], "out") != "ZZZ\n" {
		t.Fatalf("scongelato: %q", data(outs["up"], "out"))
	}
	if _, err := os.Stat(filepath.Join(dir, ".pipenode", "frozen", "slow.out")); err == nil {
		t.Fatal("dati congelati non rimossi")
	}
}

func TestLineDiff(t *testing.T) {
	d, _ := LineDiff("a\nb\nc\nd\n", "a\nc\nd\ne\n")
	txt, add, del := FormatDiff(d, 1)
	if add != 1 || del != 1 || !strings.Contains(txt, "- b") || !strings.Contains(txt, "+ e") {
		t.Fatalf("%d %d\n%s", add, del, txt)
	}
	d, _ = LineDiff("x\n", "x\n")
	if _, a, r := FormatDiff(d, 2); a != 0 || r != 0 {
		t.Fatal("diff su testi uguali")
	}
}

func TestSweep(t *testing.T) {
	vals, err := ParseValues("1:3:1")
	if err != nil || strings.Join(vals, ",") != "1,2,3" {
		t.Fatalf("%v %v", vals, err)
	}
	if v, _ := ParseValues("a, b ,c"); len(v) != 3 {
		t.Fatal(v)
	}
	if _, err := ParseValues("5:1:1"); err == nil {
		t.Fatal("intervallo invertito accettato")
	}
	p := &Pipeline{Dir: t.TempDir(), Vars: []Var{{Name: "n", Value: "1"}},
		Nodes: []*Node{textIn("a", "1\n2\n3\n4\n5\n"), cmd("h", "head", "-n", "{var:n}")},
		Edges: []Edge{{"a.out", "h.in"}}}
	runs := Sweep(context.Background(), p, "n", []string{"1", "3", "5"}, Options{}, nil)
	if len(runs) != 3 || runs[1].Results["h"].Out.Lines != 3 || runs[2].Results["h"].Out.Lines != 5 || !runs[2].Results["a"].Cached {
		t.Fatalf("%+v", runs)
	}
	if p.Vars[0].Value != "1" {
		t.Fatal("lo sweep ha modificato la pipeline")
	}
}

func TestDetectFormat(t *testing.T) {
	cases := map[string]string{
		`{"a": 1, "b": [1,2]}`:          "json",
		"{\"a\":1}\n{\"a\":2}\n":        "json",
		"nome,età\nAnna,30\nLuca,41\n":  "csv",
		"a\tb\n1\t2\n":                  "tsv",
		"x;y\n1;2\n":                    "csv",
		"ERROR qualcosa\nok\n":          "log",
		"testo libero\nsenza struttura": "text",
	}
	for in, want := range cases {
		if got := DetectFormat(in); got != want {
			t.Errorf("%q: %s, atteso %s", in, got, want)
		}
	}
	if tb := ParseTable("x;y\n1;2\n", "csv"); len(tb) != 2 || tb[1][1] != "2" {
		t.Fatalf("%v", tb)
	}
}

func TestExportFrozen(t *testing.T) {
	dir := t.TempDir()
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "x\n"), cmd("slow", "tr", "x", "y"), cmd("up", "tr", "a-z", "A-Z")},
		Edges: []Edge{{"a.out", "slow.in"}, {"slow.out", "up.in"}}}
	outs := run(t, p, Options{})
	p.Freeze(p.NodeByID("slow"), outs["slow"])
	p.Nodes[0].Text = "qqq\n"
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	got, err := exec.Command("bash", f).CombinedOutput()
	if err != nil || string(got) != "Y\n" {
		t.Fatalf("%v %q\n%s", err, got, sh)
	}
}
