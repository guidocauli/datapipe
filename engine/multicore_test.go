// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCPUPoolPriorityAndLimit(t *testing.T) {
	p := NewCPUPool(4)
	ctx := context.Background()
	a, _ := p.Acquire(ctx, 3, 1)
	order := make(chan string, 3)
	go func() {
		n, _ := p.Acquire(ctx, 3, 1)
		order <- "bassa"
		time.Sleep(10 * time.Millisecond)
		p.Release(n)
	}()
	time.Sleep(20 * time.Millisecond)
	go func() { n, _ := p.Acquire(ctx, 3, 9); order <- "alta"; time.Sleep(10 * time.Millisecond); p.Release(n) }()
	time.Sleep(20 * time.Millisecond)
	if p.InUse() != 3 {
		t.Fatalf("in uso %d", p.InUse())
	}
	p.Release(a)
	if first := <-order; first != "alta" {
		t.Fatalf("prima è partita la richiesta %s", first)
	}
	<-order
	// Una richiesta più grande del pool viene ridotta, non bloccata per sempre.
	n, err := p.Acquire(ctx, 99, 0)
	if err != nil || n != 4 {
		t.Fatal(n, err)
	}
	cctx, cancel := context.WithCancel(ctx)
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	if _, err := p.Acquire(cctx, 1, 0); err == nil {
		t.Fatal("annullamento ignorato")
	}
	p.Release(n)
	if p.InUse() != 0 {
		t.Fatalf("core non restituiti: %d", p.InUse())
	}
}

func TestSchedulerRespectsCPUs(t *testing.T) {
	// Tre nodi da 2 core su un pool da 4: al massimo due insieme.
	dir := t.TempDir()
	mk := func(id string) *Node {
		return &Node{ID: id, Type: TypeCommand, Program: "sh", CPUs: 2, Input: "none",
			Args: []string{"-c", fmt.Sprintf("echo start >> %s/log; sleep 0.3; echo end >> %s/log", dir, dir)}}
	}
	p := &Pipeline{Dir: dir, Settings: &Settings{MaxCPUs: 4}, Nodes: []*Node{mk("a"), mk("b"), mk("c")}}
	t0 := time.Now()
	run(t, p, Options{})
	d := time.Since(t0)
	if d < 550*time.Millisecond || d > 1500*time.Millisecond {
		t.Fatalf("durata %v: attese due ondate", d)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "log"))
	depth, max := 0, 0
	for _, l := range strings.Fields(string(b)) {
		if l == "start" {
			depth++
		} else {
			depth--
		}
		if depth > max {
			max = depth
		}
	}
	if max != 2 {
		t.Fatalf("concorrenza massima %d", max)
	}
}

func bigLines(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "riga %07d %s\n", (i*7919)%n, map[bool]string{true: "ERRORE", false: "ok"}[i%13 == 0])
	}
	return sb.String()
}

func TestParallelSplitEquivalence(t *testing.T) {
	text := bigLines(200000) // circa 4 MB
	cases := []*Node{
		{ID: "x", Type: TypeCommand, Program: "grep", Args: []string{"ERRORE"}, OkCodes: []int{0, 1}},
		{ID: "x", Type: TypeCommand, Program: "tr", Args: []string{"a-z", "A-Z"}},
		{ID: "x", Type: TypeScript, Lang: "sh", Code: "awk '{print $2}'\n"},
		{ID: "x", Type: TypeCommand, Program: "sort", Flags: []string{FlagFullInput}, Reduce: "sort -m {parts}"},
		{ID: "x", Type: TypeCommand, Program: "wc", Args: []string{"-l"}, Flags: []string{FlagFullInput}, Reduce: "awk '{s+=$1} END {print s}'"},
	}
	for _, spool := range []bool{false, true} {
		for i, n := range cases {
			mk := func(par int) *Pipeline {
				c := *n
				c.Parallel = par
				return &Pipeline{Dir: t.TempDir(), Nodes: []*Node{textIn("a", text), &c}, Edges: []Edge{{"a.out", "x.in"}}}
			}
			old := SpoolThreshold
			if spool {
				SpoolThreshold = 64 << 10
			}
			seq := run(t, mk(0), Options{Mode: ModeFull})
			par := run(t, mk(-1), Options{Mode: ModeFull, Parallel: 8})
			SpoolThreshold = old
			a, _ := seq["x"].Outputs["out"].Bytes()
			b, _ := par["x"].Outputs["out"].Bytes()
			if string(a) != string(b) {
				t.Errorf("caso %d (spool %v): output parallelo diverso (%d vs %d byte) %s", i, spool, len(b), len(a), par["x"].Result.Message)
			}
			if !strings.Contains(par["x"].Result.Message, "parallelo") {
				t.Errorf("caso %d: non eseguito in parallelo: %+v", i, par["x"].Result)
			}
		}
	}
	// Senza riduzione, un nodo che ha bisogno dell'input intero non si divide.
	n := &Node{ID: "x", Type: TypeCommand, Program: "sort", Flags: []string{FlagFullInput}, Parallel: -1}
	if parallelizable(n) {
		t.Fatal("sort senza riduzione diviso in parti")
	}
	// grep che non trova nulla in nessuna parte esce con 1, se trova in una parte con 0.
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{textIn("a", text),
		{ID: "x", Type: TypeCommand, Program: "grep", Args: []string{"riga 0000000 ERRORE"}, OkCodes: []int{0, 1}, Parallel: 4}},
		Edges: []Edge{{"a.out", "x.in"}}}
	outs := run(t, p, Options{Mode: ModeFull, Parallel: 8})
	if outs["x"].Result.ExitCode != 0 || strings.Count(data(outs["x"], "out"), "\n") != 1 {
		t.Fatalf("exit %d %q", outs["x"].Result.ExitCode, data(outs["x"], "out"))
	}
	p.Nodes[1].Args = []string{"non-esiste"}
	outs = run(t, p, Options{Mode: ModeFull, Parallel: 8})
	if outs["x"].Result.ExitCode != 1 {
		t.Fatalf("exit %d", outs["x"].Result.ExitCode)
	}
}

func TestSweepParallelSingleFlight(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "count")
	p := &Pipeline{Dir: dir, Vars: []Var{{Name: "n", Value: "1"}},
		Nodes: []*Node{textIn("a", "1\n2\n3\n4\n5\n"),
			cmd("lento", "sh", "-c", "echo . >> "+counter+"; sleep 0.4; cat"),
			cmd("h", "head", "-n", "{var:n}")},
		Edges: []Edge{{"a.out", "lento.in"}, {"lento.out", "h.in"}}}
	t0 := time.Now()
	var got int32
	runs := Sweep(context.Background(), p, "n", []string{"1", "2", "3", "4", "5", "6"}, Options{Parallel: 8}, func(int, SweepRun) { atomic.AddInt32(&got, 1) })
	if len(runs) != 6 || got != 6 || runs[3].Results["h"].Out.Lines != 4 {
		t.Fatalf("%d %d %+v", len(runs), got, runs[3].Results["h"].Out)
	}
	b, _ := os.ReadFile(counter)
	if c := strings.Count(string(b), "."); c != 1 {
		t.Fatalf("il nodo comune è stato eseguito %d volte", c)
	}
	if d := time.Since(t0); d > 1500*time.Millisecond {
		t.Fatalf("sweep lento: %v", d)
	}
}

func TestCountLinesFileParallel(t *testing.T) {
	f := filepath.Join(t.TempDir(), "big")
	fh, _ := os.Create(f)
	line := strings.Repeat("x", 99) + "\n"
	for i := 0; i < 1500000; i++ { // 150 MB
		fh.WriteString(line)
	}
	fh.WriteString("ultima senza a capo")
	fh.Close()
	st, _ := os.Stat(f)
	if n := countLinesFile(&Packet{File: f, Size: st.Size()}); n != 1500001 {
		t.Fatalf("righe %d", n)
	}
	h1 := (&Packet{File: f, Size: st.Size()}).Hash()
	t0 := time.Now()
	h2 := (&Packet{File: f, Size: st.Size()}).Hash()
	if h1 != h2 || time.Since(t0) > 50*time.Millisecond {
		t.Fatal("hash non memorizzato")
	}
}

func TestParallelFileSlices(t *testing.T) {
	// Input grande letto da disco: le parti non devono sovrapporsi.
	dir := t.TempDir()
	text := bigLines(100000)
	os.WriteFile(filepath.Join(dir, "in.txt"), []byte(text), 0o644)
	old := SpoolThreshold
	SpoolThreshold = 64 << 10
	defer func() { SpoolThreshold = old }()
	p := &Pipeline{Dir: dir, Nodes: []*Node{{ID: "a", Type: TypeInput, Path: "in.txt"},
		{ID: "x", Type: TypeCommand, Program: "wc", Args: []string{"-l"}, Flags: []string{FlagFullInput}, Reduce: "awk '{s+=$1} END {print s}'", Parallel: 4}},
		Edges: []Edge{{"a.out", "x.in"}}}
	outs := run(t, p, Options{Mode: ModeFull, Parallel: 4})
	if got := strings.TrimSpace(data(outs["x"], "out")); got != "100000" || outs["a"].Outputs["out"].File == "" {
		t.Fatalf("righe %q (%s)", got, outs["x"].Result.Message)
	}
}
