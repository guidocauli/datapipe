// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// slowProg crea un programma che conta le sue esecuzioni e impiega 300 ms.
func slowProg(t *testing.T, dir string) string {
	t.Helper()
	f := filepath.Join(dir, "lento")
	os.WriteFile(f, []byte("#!/bin/sh\necho x >> \"$0.runs\"\nsleep 0.3\ntr a-z A-Z\n[ -n \"$1\" ] && cat \"$1\"\nexit 0\n"), 0o755)
	return f
}

func runs(prog string) int {
	b, _ := os.ReadFile(prog + ".runs")
	return strings.Count(string(b), "x")
}

func TestDiskCacheAcrossSessions(t *testing.T) {
	tmp := t.TempDir()
	prog := slowProg(t, tmp)
	dc, err := OpenDiskCache(filepath.Join(tmp, "cache"), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := &Pipeline{Dir: tmp, Nodes: []*Node{textIn("a", "abc\n"), cmd("s", prog), cmd("q", "cat")},
		Edges: []Edge{{"a.out", "s.in"}, {"s.out", "q.in"}}}
	session := func() (map[string]*Outcome, *Cache) {
		c := NewCache(0)
		c.SetDisk(dc)
		return run(t, p, Options{Cache: c}), c
	}
	outs, _ := session()
	if data(outs["s"], "out") != "ABC\n" || runs(prog) != 1 {
		t.Fatalf("%q %d", data(outs["s"], "out"), runs(prog))
	}
	// "Riavvio": cache in memoria nuova, stesso disco.
	outs, c := session()
	if r := outs["s"].Result; !r.Cached || runs(prog) != 1 || data(outs["s"], "out") != "ABC\n" || c.DiskHits() != 1 {
		t.Fatalf("cached=%v runs=%d hits=%d %q", r.Cached, runs(prog), c.DiskHits(), data(outs["s"], "out"))
	}
	// Il nodo veloce (cat) non va su disco.
	if _, n := dc.Stats(); n != 1 {
		t.Fatalf("voci: %d", n)
	}
	// Programma aggiornato: l'impronta cambia e il nodo rigira.
	later := time.Now().Add(time.Minute)
	os.Chtimes(prog, later, later)
	session()
	if runs(prog) != 2 {
		t.Fatalf("dopo l'aggiornamento: %d", runs(prog))
	}
	// File citato negli argomenti: se cambia, anche la cache in memoria si invalida.
	cfg := filepath.Join(tmp, "conf.txt")
	os.WriteFile(cfg, []byte("uno\n"), 0o644)
	p.Nodes[1].Args = []string{"conf.txt"}
	mem := NewCache(0)
	outs = run(t, p, Options{Cache: mem})
	os.WriteFile(cfg, []byte("due\n"), 0o644)
	os.Chtimes(cfg, later, later)
	outs = run(t, p, Options{Cache: mem})
	if got := data(outs["s"], "out"); got != "ABC\ndue\n" || outs["s"].Result.Cached {
		t.Fatalf("file d'argomento: %q", got)
	}
}

func TestDiskCacheLargeAndRules(t *testing.T) {
	tmp := t.TempDir()
	dc, _ := OpenDiskCache(filepath.Join(tmp, "cache"), 0, 0)
	big := strings.Repeat("riga di prova\n", (SpoolThreshold/14)+1000)
	sh := &Node{ID: "s", Type: TypeScript, Lang: "sh", Code: "sleep 0.3; cat\n"}
	p := &Pipeline{Dir: tmp, Nodes: []*Node{textIn("a", big), sh}, Edges: []Edge{{"a.out", "s.in"}}}
	c := NewCache(0)
	c.SetDisk(dc)
	run(t, p, Options{Mode: ModeFull, Cache: c})
	c = NewCache(0)
	c.SetDisk(dc)
	outs := run(t, p, Options{Mode: ModeFull, Cache: c})
	pk := outs["s"].Outputs["out"]
	if !outs["s"].Result.Cached || pk.File == "" || !strings.HasPrefix(pk.File, dc.Dir()) || pk.Len() != int64(len(big)) {
		t.Fatalf("cached=%v file=%q len=%d", outs["s"].Result.Cached, pk.File, pk.Len())
	}
	if b, _ := pk.Bytes(); string(b) != big {
		t.Fatal("contenuto diverso")
	}

	// Variabili segrete e nodi non deterministici non vanno su disco.
	dc.Clear()
	p2 := &Pipeline{Dir: tmp, Vars: []Var{{Name: "pw", Value: "s3gr3t0", Secret: true}},
		Nodes: []*Node{textIn("a", "x\n"),
			{ID: "s", Type: TypeScript, Lang: "sh", Code: "sleep 0.3; echo \"$1\"\n", Args: []string{"{var:pw}"}},
			{ID: "n", Type: TypeScript, Lang: "sh", Code: "sleep 0.3; date +%N\n", Flags: []string{FlagNondeterministic}}},
		Edges: []Edge{{"a.out", "s.in"}, {"a.out", "n.in"}}}
	c = NewCache(0)
	c.SetDisk(dc)
	run(t, p2, Options{Cache: c})
	if _, n := dc.Stats(); n != 0 {
		t.Fatalf("voci salvate: %d", n)
	}
}

func TestDiskCachePrune(t *testing.T) {
	dc, _ := OpenDiskCache(t.TempDir(), 10<<10, time.Hour)
	mk := func(i int) string {
		k := hashString(string(rune('a' + i)))
		if err := dc.Put(k, &Outcome{Result: Result{Status: StOK}, Outputs: map[string]*Packet{"out": {Data: make([]byte, 4<<10)}, "x": nil}}); err != nil {
			t.Fatal(err)
		}
		return k
	}
	var keys []string
	for i := 0; i < 5; i++ {
		keys = append(keys, mk(i))
	}
	// Rende "vecchie" le prime tre voci: sono le prime a sparire oltre il tetto.
	old := time.Now().Add(-time.Hour)
	for _, k := range keys[:3] {
		os.Chtimes(filepath.Join(dc.entry(k), "meta.json"), old, old)
	}
	dc.Prune()
	if b, n := dc.Stats(); b > 10<<10 || n < 2 {
		t.Fatalf("dopo la pulizia: %d byte, %d voci", b, n)
	}
	if dc.Get(keys[4]) == nil {
		t.Fatal("la voce recente è sparita")
	}
	oc := dc.Get(keys[3])
	if oc == nil || oc.Outputs["x"] != nil || len(oc.Outputs["out"].Data) != 4<<10 {
		t.Fatalf("%+v", oc)
	}
	// Scadenza (dopo la pulizia in background avviata da Put, che legge ttl).
	for i := 0; i < 500; i++ {
		dc.mu.Lock()
		busy := dc.busy
		dc.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	dc.ttl = time.Nanosecond
	if dc.Get(keys[4]) != nil {
		t.Fatal("voce scaduta servita")
	}
	dc.ttl = time.Hour
	if err := dc.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, n := dc.Stats(); n != 0 {
		t.Fatal("non svuotata")
	}
}
