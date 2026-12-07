// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func needPython(t *testing.T) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 assente")
	}
	return py
}

// pyRun esporta la pipeline in Python, esegue lo script e ne restituisce lo stdout.
func pyRun(t *testing.T, p *Pipeline, args ...string) (string, error) {
	t.Helper()
	py := needPython(t)
	src, err := ExportPython(p, "test")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "pipeline.py")
	os.WriteFile(f, []byte(src), 0o755)
	cmd := exec.Command(py, append([]string{f}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			err = fmt.Errorf("%w: %s", err, ee.Stderr)
		}
	}
	return string(out), err
}

func TestPythonExportCompiles(t *testing.T) {
	py := needPython(t)
	p := &Pipeline{Name: "prova \"virgolette\"\nnuova riga", Vars: []Var{{Name: "x", Value: "a\\b\"c"}, {Name: "s", Secret: true}},
		Nodes: []*Node{textIn("a", "riga con \"\"\" e \\ e tab\t\n"), {ID: "c", Type: TypeScript, Lang: "python",
			Code: "print('''x''')\nprint(\"\\\\\")\n"}}, Edges: []Edge{{"a.out", "c.in"}}}
	src, err := ExportPython(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "x.py")
	os.WriteFile(f, []byte(src), 0o644)
	if b, err := exec.Command(py, "-m", "py_compile", f).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, b, src)
	}
	// i dati del nodo arrivano intatti
	b, err := exec.Command(py, "-c", "import runpy,sys; sys.argv=['x']; g=runpy.run_path('"+f+"', run_name='m'); "+
		"n=[n for n in g['PIPELINE']['nodes'] if n['id']=='a'][0]; sys.stdout.write(n['text']); "+
		"sys.stdout.write([n for n in g['PIPELINE']['nodes'] if n['id']=='c'][0]['code'])").Output()
	if err != nil || string(b) != "riga con \"\"\" e \\ e tab\t\nprint('''x''')\nprint(\"\\\\\")\n" {
		t.Fatalf("%v %q", err, b)
	}
}

func TestPythonExportMatchesRun(t *testing.T) {
	needPython(t)
	dir := t.TempDir()
	cases := []struct {
		name string
		p    func() *Pipeline
		sink string
	}{
		{"linear", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "b\na\nc\n"), cmd("s", "sort"), cmd("h", "head", "-n", "2")},
				Edges: []Edge{{"a.out", "s.in"}, {"s.out", "h.in"}}}
		}, "h"},
		{"files", func() *Pipeline {
			return &Pipeline{Vars: []Var{{Name: "suf", Value: "!"}}, Nodes: []*Node{textIn("a", "uno\n"),
				{ID: "c", Type: TypeCommand, Program: "sh", Args: []string{"-c", `sed "s/$/$2/" "$0" > "$1"`, "{in}", "{out}", "{var:suf}"}, Input: "file", Output: "file"}},
				Edges: []Edge{{"a.out", "c.in"}}}
		}, "c"},
		{"cond-merge", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "x\nERROR y\n"), {ID: "c", Type: TypeCondition, Test: "regex", Pattern: "ERROR"},
				cmd("t", "tr", "a-z", "A-Z"), cmd("f", "rev"), {ID: "m", Type: TypeMerge, Mode: "first", Inputs: 2}},
				Edges: []Edge{{"a.out", "c.in"}, {"c.true", "t.in"}, {"c.false", "f.in"}, {"t.out", "m.in1"}, {"f.out", "m.in2"}}}
		}, "m"},
		{"lines-concat", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "1\n2\n3\n"), {ID: "c", Type: TypeCondition, Test: "lines", Op: ">", Value: "5"},
				cmd("t", "cat"), cmd("f", "tac"), {ID: "m", Type: TypeMerge, Mode: "concat", Inputs: 2}},
				Edges: []Edge{{"a.out", "c.in"}, {"c.true", "t.in"}, {"c.false", "f.in"}, {"t.out", "m.in1"}, {"f.out", "m.in2"}}}
		}, "m"},
		{"logic", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "Alfa,1\nbeta,2\n gamma ,3\nbeta,9\n"), textIn("b", "ALFA,x\ngamma,y\n"),
				{ID: "l", Type: TypeLogic, LogicOp: LogicDiff, Inputs: 2, Key: "fields", KeyFields: "1", KeySep: ",", IgnoreCase: true, TrimSpace: true}},
				Edges: []Edge{{"a.out", "l.in1"}, {"b.out", "l.in2"}}}
		}, "l"},
		{"logic-regex", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "ip 10.0.0.1 ok\nip 10.0.0.2 ko\nnone\n"), textIn("b", "10.0.0.2\n"),
				{ID: "l", Type: TypeLogic, LogicOp: LogicIntersect, Inputs: 2, Key: "regex", KeyRegex: "[0-9]+(\\.[0-9]+){3}"}},
				Edges: []Edge{{"a.out", "l.in1"}, {"b.out", "l.in2"}}}
		}, "l"},
		{"foreach", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "uno\n\ndue\ntre\n"),
				{ID: "f", Type: TypeForEach, Split: "lines", Body: "command", Program: "echo", Args: []string{"{index}:{item}"}, Input: "none", Workers: 3}},
				Edges: []Edge{{"a.out", "f.in"}}}
		}, "f"},
		{"foreach-blocks-script", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "a\nb\n\nc\n"),
				{ID: "f", Type: TypeForEach, Split: "blocks", Body: "script", Lang: "python", Code: "import sys\nprint(len(sys.stdin.read().split()))\n"}},
				Edges: []Edge{{"a.out", "f.in"}}}
		}, "f"},
		{"two-inputs", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{textIn("a", "x\ny\n"), textIn("b", "x\nz\n"),
				{ID: "d", Type: TypeCommand, Program: "diff", Args: []string{"{in}", "{in2}"}, Inputs: 2, OkCodes: []int{0, 1}}},
				Edges: []Edge{{"a.out", "d.in"}, {"b.out", "d.in2"}}}
		}, "d"},
		{"repeat-converged", func() *Pipeline { n := rep("sed", "s/aa/a/g"); n.Test = TestConverged; return repPipe("aaaaaaaa\n", n) }, "r"},
		{"repeat-while", func() *Pipeline {
			n := rep("sed", "1d")
			n.Check, n.Test, n.Negate = CheckBefore, "empty", true
			return repPipe("1\n2\n3\n", n)
		}, "r"},
		{"repeat-iter-command", func() *Pipeline {
			n := &Node{ID: "r", Type: TypeRepeat, Body: "script", Lang: "sh", Code: "cat; echo \"giro $1\"\n", Args: []string{"{iter}"}}
			n.Test, n.TestProgram, n.TestArgs = "command", "grep", []string{"-q", "giro 3"}
			return repPipe("inizio\n", n)
		}, "r"},
		{"repeat-limit", func() *Pipeline {
			n := rep("sed", "s/$/x/")
			n.Test, n.Pattern, n.MaxIter = "regex", "never", 4
			return repPipe("x\n", n)
		}, "r"},
		{"crlf-timeout", func() *Pipeline {
			return &Pipeline{Nodes: []*Node{{ID: "c", Type: TypeCommand, Program: "printf", Args: []string{"a\\r\\nb\\r\\n"}, Input: "none", CRLFToLF: true, Timeout: 5}}}
		}, "c"},
	}
	for _, c := range cases {
		p := c.p()
		p.Dir = dir
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs[c.sink], "out")
		if outs[c.sink].Outputs["out"] == nil {
			want = ""
		}
		got, err := pyRun(t, p)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != want {
			t.Fatalf("%s: python %q, motore %q", c.name, got, want)
		}
	}
}

func TestPythonExportFailures(t *testing.T) {
	needPython(t)
	// codice di uscita del nodo non riuscito
	p := &Pipeline{Nodes: []*Node{{ID: "c", Type: TypeCommand, Program: "sh", Args: []string{"-c", "echo no >&2; exit 7"}, Input: "none"}}}
	_, err := pyRun(t, p)
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 7 || !strings.Contains(err.Error(), "no") {
		t.Fatalf("%v", err)
	}
	// limite dei giri con max_fail
	n := rep("cat")
	n.Test, n.Pattern, n.MaxIter, n.MaxFail = "regex", "never", 3, true
	if _, err := pyRun(t, repPipe("x\n", n)); err == nil {
		t.Fatal("max_fail ignorato")
	}
	// timeout
	s := &Node{ID: "s", Type: TypeCommand, Program: "sleep", Args: []string{"3"}, Input: "none", Timeout: 0.3}
	if _, err := pyRun(t, &Pipeline{Nodes: []*Node{s}}); !errors.As(err, &ee) || ee.ExitCode() != 124 {
		t.Fatalf("timeout: %v", err)
	}
	// variabile segreta mancante
	q := &Pipeline{Vars: []Var{{Name: "token", Secret: true}}, Nodes: []*Node{cmd("c", "echo", "{var:token}")}}
	if _, err := pyRun(t, q); err == nil {
		t.Fatal("segreto mancante accettato")
	}
	t.Setenv("PNS_SECRET_TOKEN", "abc")
	q.Nodes[0].Input = "none"
	if out, err := pyRun(t, q); err != nil || out != "abc\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestPythonExportRetries(t *testing.T) {
	needPython(t)
	dir := t.TempDir()
	code := "n=$(cat count 2>/dev/null || echo 0); n=$((n+1)); echo $n > count; [ $n -ge 3 ] || exit 75; echo ok\n"
	mk := func(retries int, codes []int) *Pipeline {
		os.Remove(filepath.Join(dir, "count"))
		return &Pipeline{Dir: dir, Nodes: []*Node{{ID: "c", Type: TypeScript, Lang: "sh", Code: code, Input: "none", Retries: retries, RetryCodes: codes}}}
	}
	if out, err := pyRun(t, mk(3, []int{75})); err != nil || out != "ok\n" {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := pyRun(t, mk(3, []int{1})); err == nil {
		t.Fatal("codice non previsto ripetuto")
	}
	if _, err := pyRun(t, mk(1, nil)); err == nil {
		t.Fatal("tentativi insufficienti")
	}
	// timeout che cresce a ogni tentativo
	s := &Node{ID: "s", Type: TypeCommand, Program: "sh", Args: []string{"-c", "sleep 0.5; echo fatto"}, Input: "none",
		Timeout: 0.2, Retries: 2, RetryFactor: 4, RetryCodes: []int{99}}
	if out, err := pyRun(t, &Pipeline{Dir: dir, Nodes: []*Node{s}}); err != nil || out != "fatto\n" {
		t.Fatalf("%q %v", out, err)
	}
	// --set e --jobs
	v := &Pipeline{Vars: []Var{{Name: "x", Value: "1"}}, Nodes: []*Node{
		{ID: "a", Type: TypeCommand, Program: "echo", Args: []string{"a{var:x}"}, Input: "none"},
		{ID: "b", Type: TypeCommand, Program: "echo", Args: []string{"b{var:x}"}, Input: "none"}}}
	if out, err := pyRun(t, v, "--set", "x=7", "-j", "4"); err != nil || out != "a7\nb7\n" {
		t.Fatalf("%q %v", out, err)
	}
}

// Gli esempi di base e avanzati: lo script Python scrive gli stessi file
// del run completo.
func TestPythonExportExamples(t *testing.T) {
	needPython(t)
	for _, group := range []string{"it", "advanced"} {
		root := copyTree(t, filepath.Join("../examples", group))
		dirs := []string{root}
		if group == "advanced" {
			dirs = []string{filepath.Join(root, "it"), filepath.Join(root, "en")}
		}
		for _, d := range dirs {
			ents, _ := os.ReadDir(d)
			for _, e := range ents {
				if !strings.HasSuffix(e.Name(), ".pipe.yaml") {
					continue
				}
				p, err := Load(filepath.Join(d, e.Name()))
				if err != nil {
					t.Fatal(err)
				}
				if hasSub(p) || nondet(p) {
					continue
				}
				outs := run(t, p, Options{Mode: ModeFull, RunEffects: true})
				want := snapshotOutputs(t, p, outs)
				clearOutputs(p)
				got, err := pyRun(t, p)
				if err != nil {
					t.Fatalf("%s: %v", e.Name(), err)
				}
				for path, w := range want {
					b, _ := os.ReadFile(path)
					if string(b) != w {
						t.Errorf("%s: %s: python %q, motore %q", e.Name(), filepath.Base(path), b, w)
					}
				}
				if len(want) == 0 {
					_ = got
				}
			}
		}
	}
}

func hasSub(p *Pipeline) bool {
	for _, n := range p.Nodes {
		if n.Type == TypeSub || n.BodyIsPipeline() {
			return true
		}
	}
	return false
}

func nondet(p *Pipeline) bool {
	for _, n := range p.Nodes {
		if n.HasFlag(FlagNondeterministic) {
			return true
		}
	}
	return false
}

func snapshotOutputs(t *testing.T, p *Pipeline, outs map[string]*Outcome) map[string]string {
	r := &Runner{p: p, vars: map[string]string{}}
	for _, v := range p.Vars {
		r.vars[v.Name] = v.Value
	}
	m := map[string]string{}
	for _, n := range p.Nodes {
		if n.Type == TypeOutput && outs[n.ID] != nil && outs[n.ID].Result.Status == StOK {
			path := r.resolvePath(r.subst(n.Path, nil))
			b, _ := os.ReadFile(path)
			m[path] = string(b)
		}
	}
	return m
}

func clearOutputs(p *Pipeline) {
	r := &Runner{p: p, vars: map[string]string{}}
	for _, v := range p.Vars {
		r.vars[v.Name] = v.Value
	}
	for _, n := range p.Nodes {
		if n.Type == TypeOutput {
			os.Remove(r.resolvePath(r.subst(n.Path, nil)))
		}
	}
}

// Nodi SSH con un client finto, che esegue in locale il comando remoto.
func TestPythonExportSSH(t *testing.T) {
	needPython(t)
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nwhile [ \"$1\" != \"--\" ]; do shift; done\nshift\nexec sh -c \"$1\"\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, n := range []*Node{
		{ID: "r", Type: TypeCommand, Program: "tr", Args: []string{"a-z", "A-Z"}, Host: "server", Env: map[string]string{"X": "1"}},
		{ID: "r", Type: TypeScript, Lang: "sh", Code: "tr a-z A-Z; echo \"$PNS_CPUS\"\n", Host: "server"},
		{ID: "r", Type: TypeCommand, Program: "sh", Args: []string{"-c", `tr a-z A-Z < "$0" > "$1"`, "{in}", "{out}"}, Input: "file", Output: "file", Host: "server"},
		{ID: "r", Type: TypeScript, Lang: "sh", Code: "cat \"$1\"; tr a-z A-Z\n", Args: []string{"{in2}"}, Inputs: 2, Host: "server"},
	} {
		p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{textIn("a", "ciao\n"), n}, Edges: []Edge{{"a.out", "r.in"}}}
		if n.Inputs == 2 {
			p.Nodes = append(p.Nodes, textIn("b", "costante\n"))
			p.Edges = append(p.Edges, Edge{"b.out", "r.in2"})
		}
		outs := run(t, p, Options{Mode: ModeFull})
		want := data(outs["r"], "out")
		if outs["r"].Result.Status != StOK {
			t.Fatalf("motore: %s", outs["r"].Result.Message)
		}
		got, err := pyRun(t, p)
		if err != nil || got != want {
			t.Fatalf("%s: python %q (%v), motore %q", n.Program+n.Code, got, err, want)
		}
	}
}

func TestPythonExportMemLimit(t *testing.T) {
	needPython(t)
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("senza /proc")
	}
	alloc := "import time\nx = b'x' * (300 << 20)\ntime.sleep(1.5)\nprint('ok')\n"
	n := &Node{ID: "m", Type: TypeScript, Lang: "python", Code: alloc, Input: "none", MemLimit: 100}
	_, err := pyRun(t, &Pipeline{Nodes: []*Node{n}})
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 137 {
		t.Fatalf("limite di memoria ignorato: %v", err)
	}
	// il secondo tentativo ha 400 MB
	n.Retries, n.RetryFactor, n.RetryCodes = 1, 4, []int{99}
	if out, err := pyRun(t, &Pipeline{Nodes: []*Node{n}}); err != nil || out != "ok\n" {
		t.Fatalf("%q %v", out, err)
	}
}

// La misura con ps (macOS e altri sistemi POSIX) dà lo stesso valore di /proc.
func TestPythonGroupRSSWithPs(t *testing.T) {
	py := needPython(t)
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("senza /proc")
	}
	if _, err := exec.LookPath("ps"); err != nil {
		t.Skip("ps assente")
	}
	code := "PIPELINE = {}\nMSG = {}\n" + strings.Replace(pyRuntime, "if __name__ == \"__main__\":", "if False:", 1) + `
import os, sys
g = os.getpgid(0)
a = group_rss(g)
sys.platform = "darwin"
b = group_rss(g)
print(a > 0, b > 0, abs(a - b) < max(a, b) / 2)
`
	f := filepath.Join(t.TempDir(), "rss.py")
	os.WriteFile(f, []byte(code), 0o644)
	out, err := exec.Command(py, f).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "True True True" {
		t.Fatalf("%v %s", err, out)
	}
}
