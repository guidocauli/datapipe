// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func textIn(id, text string) *Node {
	return &Node{ID: id, Type: TypeInput, Source: "text", Text: text}
}

func cmd(id, prog string, args ...string) *Node {
	return &Node{ID: id, Type: TypeCommand, Program: prog, Args: args}
}

func run(t *testing.T, p *Pipeline, opt Options) map[string]*Outcome {
	t.Helper()
	if p.Dir == "" {
		p.Dir = t.TempDir()
	}
	outs, err := Run(context.Background(), p, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	return outs
}

func data(oc *Outcome, port string) string {
	if oc.Outputs[port] == nil {
		return "<nil>"
	}
	return string(oc.Outputs[port].Data)
}

func TestLinear(t *testing.T) {
	p := &Pipeline{
		Nodes: []*Node{textIn("a", "b\na\nc\n"), cmd("s", "sort"), cmd("h", "head", "-n", "2")},
		Edges: []Edge{{"a.out", "s.in"}, {"s.out", "h.in"}},
	}
	outs := run(t, p, Options{})
	if got := data(outs["h"], "out"); got != "a\nb\n" {
		t.Fatalf("got %q", got)
	}
}

func TestFileModesAndPlaceholders(t *testing.T) {
	p := &Pipeline{
		Vars: []Var{{Name: "suf", Value: "!"}},
		Nodes: []*Node{
			textIn("a", "uno\n"),
			{ID: "c", Type: TypeCommand, Program: "sh", Args: []string{"-c", `sed "s/$/$2/" "$0" > "$1"`, "{in}", "{out}", "{var:suf}"}, Input: "file", Output: "file"},
		},
		Edges: []Edge{{"a.out", "c.in"}},
	}
	outs := run(t, p, Options{})
	if got := data(outs["c"], "out"); got != "uno!\n" {
		t.Fatalf("got %q (%s)", got, outs["c"].Result.Message)
	}
}

func TestTwoInputs(t *testing.T) {
	p := &Pipeline{
		Nodes: []*Node{textIn("a", "x\ny\n"), textIn("b", "x\nz\n"),
			{ID: "d", Type: TypeCommand, Program: "diff", Args: []string{"{in}", "{in2}"}, Inputs: 2, OkCodes: []int{0, 1}}},
		Edges: []Edge{{"a.out", "d.in"}, {"b.out", "d.in2"}},
	}
	outs := run(t, p, Options{})
	if got := data(outs["d"], "out"); !strings.Contains(got, "> z") {
		t.Fatalf("got %q", got)
	}
}

func TestConditionAndMerge(t *testing.T) {
	mk := func(text string) *Pipeline {
		return &Pipeline{
			Nodes: []*Node{textIn("a", text),
				{ID: "c", Type: TypeCondition, Test: "regex", Pattern: "ERR"},
				cmd("t", "sed", "s/^/ERRORI: /"),
				cmd("f", "sed", "s/^/ok: /"),
				{ID: "m", Type: TypeMerge, Mode: "first"}},
			Edges: []Edge{{"a.out", "c.in"}, {"c.true", "t.in"}, {"c.false", "f.in"}, {"t.out", "m.in1"}, {"f.out", "m.in2"}},
		}
	}
	outs := run(t, mk("ERR 1\n"), Options{})
	if outs["f"].Result.Status != StSkipped || data(outs["m"], "out") != "ERRORI: ERR 1\n" {
		t.Fatalf("ramo vero: f=%s m=%q", outs["f"].Result.Status, data(outs["m"], "out"))
	}
	outs = run(t, mk("tutto bene\n"), Options{})
	if outs["t"].Result.Status != StSkipped || data(outs["m"], "out") != "ok: tutto bene\n" {
		t.Fatalf("ramo falso: t=%s m=%q", outs["t"].Result.Status, data(outs["m"], "out"))
	}
}

func TestConditionTests(t *testing.T) {
	cases := []struct {
		n    *Node
		text string
		want string
	}{
		{&Node{Test: "lines", Op: ">=", Value: "{var:k}"}, "a\nb\nc", "true"},
		{&Node{Test: "lines", Op: "<", Value: "2"}, "a\nb\n", "false"},
		{&Node{Test: "empty"}, "", "true"},
		{&Node{Test: "command", Program: "grep", Args: []string{"-q", "zz"}}, "aazz", "true"},
		{&Node{Test: "command", Program: "grep", Args: []string{"-q", "zz"}}, "aa", "false"},
	}
	for i, c := range cases {
		c.n.ID, c.n.Type = "c", TypeCondition
		p := &Pipeline{Vars: []Var{{Name: "k", Value: "3"}}, Nodes: []*Node{textIn("a", c.text), c.n}, Edges: []Edge{{"a.out", "c.in"}}}
		outs := run(t, p, Options{})
		if b := outs["c"].Result.Branch; b != c.want {
			t.Errorf("caso %d: ramo %q, atteso %q (%s)", i, b, c.want, outs["c"].Result.Message)
		}
	}
}

func TestExitCodeCondition(t *testing.T) {
	p := &Pipeline{
		Nodes: []*Node{textIn("a", "abc\n"),
			{ID: "g", Type: TypeCommand, Program: "grep", Args: []string{"zzz"}, OkCodes: []int{0, 1}},
			{ID: "c", Type: TypeCondition, Test: "exitcode", Op: "=", Value: "1"}},
		Edges: []Edge{{"a.out", "g.in"}, {"g.out", "c.in"}},
	}
	outs := run(t, p, Options{})
	if outs["c"].Result.Branch != "true" {
		t.Fatalf("branch %q", outs["c"].Result.Branch)
	}
}

func TestErrorBlocksDownstream(t *testing.T) {
	p := &Pipeline{
		Nodes: []*Node{textIn("a", "x"), cmd("bad", "sh", "-c", "echo rotto >&2; exit 3"), cmd("down", "cat")},
		Edges: []Edge{{"a.out", "bad.in"}, {"bad.out", "down.in"}},
	}
	outs := run(t, p, Options{})
	if outs["bad"].Result.Status != StError || outs["bad"].Result.ExitCode != 3 || !strings.Contains(outs["bad"].Result.Err.Text, "rotto") {
		t.Fatalf("bad: %+v", outs["bad"].Result)
	}
	if outs["down"].Result.Status != StBlocked {
		t.Fatalf("down: %s", outs["down"].Result.Status)
	}
}

func TestMissingProgram(t *testing.T) {
	p := &Pipeline{Nodes: []*Node{cmd("x", "programma-che-non-esiste-123")}}
	outs := run(t, p, Options{})
	if outs["x"].Result.Status != StError || !strings.Contains(outs["x"].Result.Message, "non trovato") {
		t.Fatalf("%+v", outs["x"].Result)
	}
	if probs := Check(p); len(probs) != 1 {
		t.Fatalf("check: %v", probs)
	}
}

func TestScripts(t *testing.T) {
	for _, lang := range []string{"bash", "python"} {
		if _, err := ResolveInterpreter(&Node{Lang: lang}); err != nil {
			t.Skip(err)
		}
		code := map[string]string{"bash": "tr a-z A-Z; echo \"$1\"", "python": "import sys\nsys.stdout.write(sys.stdin.read().upper())\nprint(sys.argv[1])"}[lang]
		p := &Pipeline{
			Nodes: []*Node{textIn("a", "ciao\n"), {ID: "s", Type: TypeScript, Lang: lang, Code: code, Args: []string{"fine"}}},
			Edges: []Edge{{"a.out", "s.in"}},
		}
		outs := run(t, p, Options{})
		if got := data(outs["s"], "out"); got != "CIAO\nfine\n" {
			t.Errorf("%s: %q %s", lang, got, outs["s"].Result.Message)
		}
	}
}

func TestSampleAndPartial(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 5000; i++ {
		sb.WriteString("riga\n")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "big.txt"), []byte(sb.String()), 0o644)
	p := &Pipeline{Dir: dir, Settings: &Settings{SampleLines: 100},
		Nodes: []*Node{{ID: "a", Type: TypeInput, Path: "big.txt"}, {ID: "w", Type: TypeCommand, Program: "wc", Args: []string{"-l"}, Flags: []string{FlagFullInput}}},
		Edges: []Edge{{"a.out", "w.in"}}}
	outs := run(t, p, Options{Mode: ModeSample})
	if strings.TrimSpace(data(outs["w"], "out")) != "100" || !outs["w"].Result.Partial || !outs["w"].Result.Sample {
		t.Fatalf("sample: %q %+v", data(outs["w"], "out"), outs["w"].Result)
	}
	outs = run(t, p, Options{Mode: ModeFull})
	if strings.TrimSpace(data(outs["w"], "out")) != "5000" || outs["w"].Result.Partial {
		t.Fatalf("full: %q", data(outs["w"], "out"))
	}
}

func TestEffectsNotRunInPreview(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.txt")
	p := &Pipeline{Dir: dir,
		Nodes: []*Node{textIn("a", "dati\n"), {ID: "o", Type: TypeOutput, Path: "out.txt"},
			{ID: "e", Type: TypeCommand, Program: "touch", Args: []string{"{dir}/effetto"}, Input: "none", Flags: []string{FlagEffects}}},
		Edges: []Edge{{"a.out", "o.in"}}}
	outs := run(t, p, Options{Mode: ModeSample})
	if outs["o"].Result.Status != StWaiting || outs["e"].Result.Status != StWaiting {
		t.Fatalf("stati %s %s", outs["o"].Result.Status, outs["e"].Result.Status)
	}
	if _, err := os.Stat(target); err == nil {
		t.Fatal("output scritto in anteprima")
	}
	run(t, p, Options{Mode: ModeFull, RunEffects: true})
	if b, _ := os.ReadFile(target); string(b) != "dati\n" {
		t.Fatalf("output %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "effetto")); err != nil {
		t.Fatal("effetto non eseguito nel run completo")
	}
}

func TestCacheReuseAndInvalidation(t *testing.T) {
	c := NewCache(0)
	dir := t.TempDir()
	counter := filepath.Join(dir, "count")
	mk := func(arg string) *Pipeline {
		return &Pipeline{Dir: dir,
			Nodes: []*Node{textIn("a", "x\n"),
				cmd("slow", "sh", "-c", "echo . >> "+counter+"; cat"),
				cmd("tail", "sed", "s/x/"+arg+"/")},
			Edges: []Edge{{"a.out", "slow.in"}, {"slow.out", "tail.in"}}}
	}
	run(t, mk("y"), Options{Cache: c})
	outs := run(t, mk("z"), Options{Cache: c})
	b, _ := os.ReadFile(counter)
	if strings.Count(string(b), ".") != 1 {
		t.Fatalf("il nodo a monte è stato rieseguito: %q", b)
	}
	if !outs["slow"].Result.Cached || outs["tail"].Result.Cached || data(outs["tail"], "out") != "z\n" {
		t.Fatalf("cache: slow=%v tail=%v %q", outs["slow"].Result.Cached, outs["tail"].Result.Cached, data(outs["tail"], "out"))
	}
}

func TestCancelKillsProcessTree(t *testing.T) {
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{cmd("s", "sh", "-c", "sleep 30 & sleep 30; wait")}}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(300 * time.Millisecond); cancel() }()
	t0 := time.Now()
	Run(ctx, p, Options{}, nil)
	if time.Since(t0) > 5*time.Second {
		t.Fatalf("annullamento lento: %v", time.Since(t0))
	}
}

func TestTimeout(t *testing.T) {
	p := &Pipeline{Settings: &Settings{Timeout: 0.3}, Nodes: []*Node{cmd("s", "sleep", "5")}}
	outs := run(t, p, Options{Mode: ModeSample})
	if outs["s"].Result.Status != StError || !strings.Contains(outs["s"].Result.Message, "timeout") {
		t.Fatalf("%+v", outs["s"].Result)
	}
}

func TestParallelBranches(t *testing.T) {
	p := &Pipeline{
		Nodes: []*Node{textIn("a", "x"), cmd("b1", "sh", "-c", "sleep 0.5; cat"), cmd("b2", "sh", "-c", "sleep 0.5; cat"), cmd("b3", "sh", "-c", "sleep 0.5; cat")},
		Edges: []Edge{{"a.out", "b1.in"}, {"a.out", "b2.in"}, {"a.out", "b3.in"}},
	}
	t0 := time.Now()
	run(t, p, Options{Parallel: 4})
	if d := time.Since(t0); d > 1200*time.Millisecond {
		t.Fatalf("rami non in parallelo: %v", d)
	}
}

func TestValidate(t *testing.T) {
	bad := []*Pipeline{
		{Nodes: []*Node{cmd("a", "cat"), cmd("b", "cat")}, Edges: []Edge{{"a.out", "b.in"}, {"b.out", "a.in"}}},
		{Nodes: []*Node{cmd("a", "cat")}, Edges: []Edge{{"a.out", "z.in"}}},
		{Nodes: []*Node{cmd("a", "cat"), cmd("b", "cat")}, Edges: []Edge{{"a.zzz", "b.in"}}},
		{Nodes: []*Node{cmd("a", "cat"), cmd("a", "cat")}},
		{Nodes: []*Node{textIn("a", ""), textIn("b", ""), cmd("c", "cat")}, Edges: []Edge{{"a.out", "c.in"}, {"b.out", "c.in"}}},
	}
	for i, p := range bad {
		if _, err := p.Validate(); err == nil {
			t.Errorf("caso %d: atteso errore", i)
		}
	}
}

func TestYAMLRoundTrip(t *testing.T) {
	p, err := Load("../examples/it/accessi-falliti.pipe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	q, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Nodes) != len(p.Nodes) || len(q.Edges) != len(p.Edges) || q.Nodes[2].Code != p.Nodes[2].Code || q.Edges[4] != p.Edges[4] {
		t.Fatalf("round trip diverso:\n%s", b)
	}
}

func TestBinaryPreview(t *testing.T) {
	pv := makePreview([]byte{0x1f, 0x8b, 0, 1, 2})
	if !pv.Binary || !strings.Contains(pv.Text, "1f 8b") {
		t.Fatalf("%+v", pv)
	}
	if pv := makePreview([]byte("àèì")); pv.Binary {
		t.Fatal("UTF-8 scambiato per binario")
	}
}

// TestExportMatchesEngine esegue l'esempio con il motore e con lo script bash esportato.
func TestExportMatchesEngine(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash assente")
	}
	src, _ := filepath.Abs("../examples/it")
	for _, soglia := range []string{"20", "100000"} {
		dir := t.TempDir()
		for _, f := range []string{"auth-esempio.log", "accessi-falliti.pipe.yaml"} {
			b, _ := os.ReadFile(filepath.Join(src, f))
			os.WriteFile(filepath.Join(dir, f), b, 0o644)
		}
		p, err := Load(filepath.Join(dir, "accessi-falliti.pipe.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		p.Vars[0].Value = soglia
		run(t, p, Options{Mode: ModeFull, RunEffects: true})
		want, _ := os.ReadFile(filepath.Join(dir, "rapporto-attacchi.txt"))
		os.Remove(filepath.Join(dir, "rapporto-attacchi.txt"))

		sh, err := ExportBash(p, "test")
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, "x.sh"), []byte(sh), 0o755)
		out, err := exec.Command("bash", filepath.Join(dir, "x.sh")).CombinedOutput()
		if err != nil {
			t.Fatalf("script: %v\n%s\n%s", err, out, sh)
		}
		got, _ := os.ReadFile(filepath.Join(dir, "rapporto-attacchi.txt"))
		if string(got) != string(want) {
			t.Fatalf("soglia %s: script %q, motore %q", soglia, got, want)
		}
	}
}

func TestConcurrentRunsShareCache(t *testing.T) {
	c := NewCache(0)
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{textIn("a", "x\n"), cmd("b", "cat")}, Edges: []Edge{{"a.out", "b.in"}}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); Run(context.Background(), p, Options{Cache: c}, nil) }()
	}
	wg.Wait()
}

func TestExportStdoutMatchesRun(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash assente")
	}
	for _, same := range []bool{false, true} {
		p, err := Load("../examples/it/confronto-config.pipe.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if same {
			p.NodeByID("b").Text = p.NodeByID("a").Text
		}
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs["m"], "out")
		sh, err := ExportBash(p, "test")
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "x.sh")
		os.WriteFile(f, []byte(sh), 0o755)
		got, err := exec.Command("bash", f).Output()
		if err != nil {
			t.Fatalf("%v\n%s", err, sh)
		}
		if string(got) != want {
			t.Fatalf("same=%v: script %q, motore %q", same, got, want)
		}
	}
}

func TestShellWords(t *testing.T) {
	cases := map[string][]string{
		`-i 'failed password'`: {"-i", "failed password"},
		`a "b c" d\ e ''`:      {"a", "b c", "d e", ""},
		`"x\"y" 'it'\''s'`:     {`x"y`, "it's"},
	}
	for in, want := range cases {
		got := SplitArgs(in)
		if strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
			t.Errorf("%q -> %q", in, got)
		}
		if back := SplitArgs(JoinArgs(got)); strings.Join(back, "|") != strings.Join(got, "|") {
			t.Errorf("round trip %q", got)
		}
	}
}
