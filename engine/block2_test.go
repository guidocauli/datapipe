// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportShell(t *testing.T) {
	p, err := ImportShell(`cat /var/log/auth.log | grep -i 'failed password' | sort | uniq -c > out.txt`, "i", 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	types := []string{}
	for _, n := range p.Nodes {
		types = append(types, n.Type)
	}
	if strings.Join(types, ",") != "input,command,command,command,output" {
		t.Fatalf("tipi %v", types)
	}
	g := p.Nodes[1]
	if g.Program != "grep" || strings.Join(g.Args, "|") != "-i|failed password" || len(g.OkCodes) != 2 {
		t.Fatalf("grep: %+v", g)
	}
	if !p.Nodes[2].HasFlag(FlagFullInput) || len(p.Edges) != 4 || p.Nodes[4].Path != "out.txt" {
		t.Fatalf("sort/archi/output: %+v %v", p.Nodes[2], p.Edges)
	}
	if _, err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	// Variabili e glob vanno in uno Script; && rende tutto un unico Script.
	p, _ = ImportShell(`ls *.log | xargs wc -l`, "i", 0, 0, false)
	if p.Nodes[0].Type != TypeScript || p.Nodes[0].Input != "none" || p.Nodes[1].Type != TypeCommand {
		t.Fatalf("glob: %+v", p.Nodes[0])
	}
	p, _ = ImportShell(`make && make install`, "i", 0, 0, false)
	if len(p.Nodes) != 1 || p.Nodes[0].Type != TypeScript {
		t.Fatalf("&&: %+v", p.Nodes)
	}
	p, _ = ImportShell(`sort < dati.txt | head -3`, "i", 0, 0, false)
	if p.Nodes[0].Type != TypeInput || p.Nodes[0].Path != "dati.txt" || p.Nodes[1].Program != "sort" {
		t.Fatalf("<: %+v", p.Nodes)
	}
	p, _ = ImportShell(`echo "a|b" | tr '|' '-'`, "i", 0, 0, false)
	if len(p.Nodes) != 2 || p.Nodes[0].Args[0] != "a|b" {
		t.Fatalf("pipe tra apici: %+v", p.Nodes)
	}
	// Eseguibile così com'è.
	p, _ = ImportShell(`printf 'b\na\nb\n' | sort | uniq -c`, "i", 0, 0, false)
	outs := run(t, p, Options{})
	if got := strings.Join(strings.Fields(data(outs["i3"], "out")), " "); got != "1 a 2 b" {
		t.Fatalf("esecuzione: %q", got)
	}
}

func TestMergeRenames(t *testing.T) {
	p := &Pipeline{Nodes: []*Node{textIn("i1", "x")}}
	frag, _ := ImportShell(`sort | head`, "i", 0, 0, true)
	ren := p.Merge(frag)
	if ren["i1"] == "i1" || len(p.Nodes) != 3 {
		t.Fatalf("%v", ren)
	}
	if _, err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestForEachLinesBlocks(t *testing.T) {
	p := &Pipeline{
		Nodes: []*Node{textIn("a", "uno\n\ndue\ntre\n"),
			{ID: "f", Type: TypeForEach, Split: "lines", Body: "command", Program: "echo", Args: []string{"{index}={item}"}, Input: "none", Workers: 3}},
		Edges: []Edge{{"a.out", "f.in"}},
	}
	outs := run(t, p, Options{})
	if got := data(outs["f"], "out"); got != "1=uno\n2=due\n3=tre\n" {
		t.Fatalf("righe: %q", got)
	}
	p.Nodes[1].Split = "blocks"
	p.Nodes[1].Body, p.Nodes[1].Lang, p.Nodes[1].Code, p.Nodes[1].Input = "script", "sh", "wc -l | tr -d ' '\n", "stdin"
	p.Nodes[1].Args = nil
	outs = run(t, p, Options{})
	if got := data(outs["f"], "out"); got != "1\n2\n" {
		t.Fatalf("blocchi: %q", got)
	}
}

func TestForEachFilesAndFailure(t *testing.T) {
	dir := t.TempDir()
	for i, s := range []string{"a\n", "b\nb\n", "c\nc\nc\n"} {
		os.WriteFile(filepath.Join(dir, string(rune('x'+i))+".log"), []byte(s), 0o644)
	}
	p := &Pipeline{Dir: dir, Nodes: []*Node{{ID: "f", Type: TypeForEach, Split: "files", Glob: "*.log", Body: "command",
		Program: "sh", Args: []string{"-c", `printf '%s %s\n' "$(basename "$0")" "$(wc -l < "$0" | tr -d ' ')"`, "{file}"}, Input: "none", Workers: 2}}}
	outs := run(t, p, Options{})
	if got := data(outs["f"], "out"); got != "x.log 1\ny.log 2\nz.log 3\n" {
		t.Fatalf("file: %q %s", got, outs["f"].Result.Message)
	}
	p.Nodes[0].Args = []string{"-c", `[ "$(basename "$0")" != y.log ]`, "{file}"}
	outs = run(t, p, Options{})
	if outs["f"].Result.Status != StError || !strings.Contains(outs["f"].Result.Message, "y.log") {
		t.Fatalf("errore: %+v", outs["f"].Result)
	}
}

func writeSub(t *testing.T, dir string) string {
	sub := `pipenode: 1
name: maiuscolo
vars:
  - name: pre
    value: "-"
nodes:
  - id: i
    type: input
    source: text
    text: "non usato\n"
  - id: up
    type: command
    program: tr
    args: [a-z, A-Z]
  - id: pre
    type: command
    program: sed
    args: ["s/^/{var:pre}/"]
edges:
  - [i.out, up.in]
  - [up.out, pre.in]
`
	path := filepath.Join(dir, "maiuscolo.pipe.yaml")
	os.WriteFile(path, []byte(sub), 0o644)
	return path
}

func TestSubPipeline(t *testing.T) {
	dir := t.TempDir()
	writeSub(t, dir)
	p := &Pipeline{Dir: dir,
		Nodes: []*Node{textIn("a", "ciao\nmondo\n"), {ID: "s", Type: TypeSub, Pipeline: "maiuscolo.pipe.yaml", SetVars: map[string]string{"pre": "> "}}},
		Edges: []Edge{{"a.out", "s.in"}}}
	outs := run(t, p, Options{Cache: NewCache(0)})
	if got := data(outs["s"], "out"); got != "> CIAO\n> MONDO\n" {
		t.Fatalf("sub: %q %s", got, outs["s"].Result.Message)
	}
	p.Nodes[1].OutputNode = "up"
	outs = run(t, p, Options{})
	if got := data(outs["s"], "out"); got != "CIAO\nMONDO\n" {
		t.Fatalf("output_node: %q", got)
	}
	// Per ogni con corpo pipeline.
	p.Nodes[1] = &Node{ID: "s", Type: TypeForEach, Split: "lines", Body: "pipeline", Pipeline: "maiuscolo.pipe.yaml", SetVars: map[string]string{"pre": "{index}:"}}
	outs = run(t, p, Options{})
	if got := data(outs["s"], "out"); got != "1:CIAO\n2:MONDO\n" {
		t.Fatalf("foreach pipeline: %q %s", got, outs["s"].Result.Message)
	}
	if probs := Check(p); len(probs) != 0 {
		t.Fatalf("check: %v", probs)
	}
}

func TestSubPipelineRecursionGuard(t *testing.T) {
	dir := t.TempDir()
	self := `pipenode: 1
nodes:
  - id: i
    type: input
    source: text
  - id: s
    type: subpipeline
    pipeline: self.pipe.yaml
edges:
  - [i.out, s.in]
`
	os.WriteFile(filepath.Join(dir, "self.pipe.yaml"), []byte(self), 0o644)
	p, _ := Load(filepath.Join(dir, "self.pipe.yaml"))
	outs := run(t, p, Options{})
	if outs["s"].Result.Status != StError {
		t.Fatalf("ricorsione: %+v", outs["s"].Result)
	}
	if len(Check(p)) == 0 {
		t.Fatal("check non segnala la ricorsione")
	}
}

func TestExportForEach(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip()
	}
	dir := t.TempDir()
	for i, s := range []string{"a\n", "b\nb\n"} {
		os.WriteFile(filepath.Join(dir, string(rune('x'+i))+".log"), []byte(s), 0o644)
	}
	cases := []*Pipeline{
		{Dir: dir, Nodes: []*Node{textIn("a", "uno\n\ndue\n"),
			{ID: "f", Type: TypeForEach, Split: "lines", Body: "command", Program: "echo", Args: []string{"{index}={item}"}, Input: "none"}},
			Edges: []Edge{{"a.out", "f.in"}}},
		{Dir: dir, Nodes: []*Node{textIn("a", "p1 a\np1 b\n\np2 c\n"),
			{ID: "f", Type: TypeForEach, Split: "blocks", Body: "script", Lang: "sh", Code: "wc -l | tr -d ' '\n", Input: "stdin"}},
			Edges: []Edge{{"a.out", "f.in"}}},
		{Dir: dir, Nodes: []*Node{{ID: "f", Type: TypeForEach, Split: "files", Glob: "{dir}/*.log", Body: "command", Program: "wc", Args: []string{"-l"}, Input: "stdin"}}},
	}
	for i, p := range cases {
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs["f"], "out")
		sh, err := ExportBash(p, "test")
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "x.sh")
		os.WriteFile(f, []byte(sh), 0o755)
		got, err := exec.Command("bash", f).CombinedOutput()
		if err != nil || string(got) != want {
			t.Fatalf("caso %d: %v\nscript %q\nmotore %q\n%s", i, err, got, want, sh)
		}
	}
}

func TestTemplatesValid(t *testing.T) {
	for _, tpl := range BuiltinTemplates() {
		n := tpl.Node
		n.ID = "x"
		p := &Pipeline{Nodes: []*Node{&n}}
		if _, err := p.Validate(); err != nil {
			t.Errorf("%s: %v", tpl.Name, err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	n := &Node{ID: "q", Type: TypeCommand, Program: "jq", Args: []string{".a"}, Pos: [2]float64{5, 5}}
	if _, err := SaveTemplate("Campo A", "estrae a", n); err != nil {
		t.Fatal(err)
	}
	all := LoadTemplates()
	last := all[len(all)-1]
	if !last.User || last.Name != "Campo A" || last.Node.Program != "jq" || last.Node.ID != "" {
		t.Fatalf("%+v", last)
	}
}
