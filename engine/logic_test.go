// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func logicGo(t *testing.T, n *Node, ins []string) string {
	t.Helper()
	rs := make([]io.Reader, len(ins))
	for i, s := range ins {
		rs[i] = strings.NewReader(s)
	}
	var b bytes.Buffer
	if _, err := RunLogic(n, rs, func(s string) string { return s }, &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func logicAwk(t *testing.T, awk string, n *Node, ins []string) string {
	t.Helper()
	prog, err := LogicAwk(n, func(s string) string { return s })
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pf := filepath.Join(dir, "p.awk")
	os.WriteFile(pf, []byte(prog), 0o644)
	args := []string{"-v", fmt.Sprintf("N=%d", len(ins)), "-f", pf}
	for i, s := range ins {
		f := filepath.Join(dir, fmt.Sprintf("in%d", i))
		os.WriteFile(f, []byte(s), 0o644)
		args = append(args, fmt.Sprintf("fi=%d", i+1), f)
	}
	cmd := exec.Command(awk, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s\n%s", awk, err, out, prog)
	}
	return string(out)
}

func TestLogicOps(t *testing.T) {
	a := "apple 1\nbanana 2\ncherry 3\napple 4\n"
	b := "banana 9\ndate 5\nAPPLE 7\n"
	c := "cherry 1\nbanana 0\n"
	cases := []struct {
		name string
		n    Node
		ins  []string
		want string
	}{
		{"union line", Node{LogicOp: LogicUnion}, []string{"x\ny\n", "y\nz\n"}, "x\ny\nz\n"},
		{"union keep", Node{LogicOp: LogicUnion, KeepDups: true}, []string{"x\ny\n", "y\nz"}, "x\ny\ny\nz\n"},
		{"intersect field", Node{LogicOp: LogicIntersect, Key: "fields", KeyFields: "1"}, []string{a, b, c}, "banana 2\n"},
		{"intersect ic", Node{LogicOp: LogicIntersect, Key: "fields", KeyFields: "1", IgnoreCase: true}, []string{a, b}, "apple 1\nbanana 2\n"},
		{"intersect ic keep", Node{LogicOp: LogicIntersect, Key: "fields", KeyFields: "1", IgnoreCase: true, KeepDups: true}, []string{a, b}, "apple 1\nbanana 2\napple 4\n"},
		{"diff", Node{LogicOp: LogicDiff, Key: "fields", KeyFields: "1"}, []string{a, b, c}, "apple 1\n"},
		{"xor", Node{LogicOp: LogicXor, Key: "fields", KeyFields: "1"}, []string{a, b, c}, "apple 1\ndate 5\nAPPLE 7\n"},
		{"atleast 2", Node{LogicOp: LogicAtLeast, MinCount: 2, Key: "fields", KeyFields: "1"}, []string{a, b, c}, "banana 2\ncherry 3\n"},
		{"regex", Node{LogicOp: LogicIntersect, Key: "regex", KeyRegex: "[0-9]+\\.[0-9]+\\.[0-9]+\\.[0-9]+"},
			[]string{"login from 10.0.0.1 ok\nlogin from 10.0.0.2 ok\nno ip\n", "ban 10.0.0.2\n"}, "login from 10.0.0.2 ok\n"},
		{"sep multi", Node{LogicOp: LogicIntersect, Key: "fields", KeyFields: "1,3", KeySep: ";"},
			[]string{"a;x;1\nb;y;2\n", "a;q;1\nb;q;3\n"}, "a;x;1\n"},
		{"trim", Node{LogicOp: LogicIntersect, Key: "fields", KeyFields: "2", KeySep: ",", TrimSpace: true},
			[]string{"1, foo\n2,bar\n", "x,foo \n"}, "1, foo\n"},
		{"crlf", Node{LogicOp: LogicIntersect}, []string{"a\r\nb\r\n", "b\n"}, "b\r\n"},
		{"inactive empty", Node{LogicOp: LogicIntersect}, []string{"a\n", ""}, ""},
	}
	awks := []string{}
	for _, aw := range []string{"gawk", "mawk"} {
		if _, err := exec.LookPath(aw); err == nil {
			awks = append(awks, aw)
		}
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := logicGo(t, &c.n, c.ins); got != c.want {
				t.Errorf("Go: %q, attesi %q", got, c.want)
			}
			for _, aw := range awks {
				if got := logicAwk(t, aw, &c.n, c.ins); got != c.want {
					t.Errorf("%s: %q, attesi %q", aw, got, c.want)
				}
			}
		})
	}
}

// Go e awk danno lo stesso risultato su dati casuali.
func TestLogicAwkMatchesGo(t *testing.T) {
	var awks []string
	for _, aw := range []string{"gawk", "mawk"} {
		if _, err := exec.LookPath(aw); err == nil {
			awks = append(awks, aw)
		}
	}
	if len(awks) == 0 {
		t.Skip("awk non disponibile")
	}
	rng := rand.New(rand.NewSource(7))
	words := []string{"a", "B", "c", "a ", " d", "e;f", "x\tY", "", "10.1.2.3", "Z"}
	line := func() string {
		k := rng.Intn(4) + 1
		var parts []string
		for i := 0; i < k; i++ {
			parts = append(parts, words[rng.Intn(len(words))])
		}
		sep := []string{" ", ";", "\t", "  "}[rng.Intn(4)]
		return strings.Join(parts, sep)
	}
	ops := []string{LogicUnion, LogicIntersect, LogicDiff, LogicXor, LogicAtLeast}
	keys := []Node{{Key: "line"}, {Key: "fields", KeyFields: "1"}, {Key: "fields", KeyFields: "2-"}, {Key: "fields", KeyFields: "1,3", KeySep: ";"},
		{Key: "regex", KeyRegex: "[a-z]+"}, {Key: "regex", KeyRegex: "[0-9.]+"}}
	for iter := 0; iter < 300; iter++ {
		k := keys[rng.Intn(len(keys))]
		n := k
		n.LogicOp = ops[rng.Intn(len(ops))]
		n.IgnoreCase, n.TrimSpace, n.KeepDups = rng.Intn(2) == 0, rng.Intn(2) == 0, rng.Intn(2) == 0
		n.MinCount = rng.Intn(3) + 1
		ins := make([]string, rng.Intn(3)+2)
		for i := range ins {
			var b strings.Builder
			for j := rng.Intn(6); j > 0; j-- {
				b.WriteString(line() + "\n")
			}
			ins[i] = b.String()
		}
		want := logicGo(t, &n, ins)
		for _, aw := range awks {
			if got := logicAwk(t, aw, &n, ins); got != want {
				t.Fatalf("%s, nodo %+v\ningressi %q\nGo  %q\nawk %q", aw, n, ins, want, got)
			}
		}
	}
}

// Porta logica in una pipeline, anche con un ramo non attivo, e nell'export bash.
func TestLogicPipeline(t *testing.T) {
	mk := func() *Pipeline {
		return &Pipeline{Nodes: []*Node{
			{ID: "a", Type: TypeInput, Source: "text", Text: "u1 ok\nu2 ok\nu3 ok\n"},
			{ID: "b", Type: TypeInput, Source: "text", Text: "u2\nu3\nu9\n"},
			{ID: "c", Type: TypeCondition, Test: "empty"},
			{ID: "g", Type: TypeLogic, LogicOp: LogicDiff, Key: "fields", KeyFields: "1", Inputs: 3},
		}, Edges: []Edge{{"a.out", "g.in1"}, {"b.out", "c.in"}, {"c.false", "g.in2"}, {"c.true", "g.in3"}}}
	}
	outs := run(t, mk(), Options{Mode: ModeFull})
	if got := data(outs["g"], "out"); got != "u1 ok\n" {
		t.Fatalf("%q %+v", got, outs["g"].Result)
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip()
	}
	p := mk()
	p.Dir = t.TempDir()
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	sh += "\ncat \"$T/g.out\"\n"
	f := filepath.Join(p.Dir, "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	out, err := exec.Command("bash", f).CombinedOutput()
	if err != nil || !strings.HasSuffix(string(out), "u1 ok\n") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestLogicValidate(t *testing.T) {
	for _, n := range []Node{{LogicOp: "nand"}, {Key: "fields", KeyFields: "0"}, {Key: "fields", KeyFields: ","}, {Key: "fields", KeyFields: "3-1"}, {Key: "regex"}, {Key: "col"}} {
		n.ID, n.Type = "g", TypeLogic
		p := &Pipeline{Nodes: []*Node{&n}}
		if _, err := p.Validate(); err == nil {
			t.Errorf("%+v: errore atteso", n)
		}
	}
	n := &Node{ID: "g", Type: TypeLogic, Key: "fields", KeyFields: "1, 3-5,7-"}
	if _, err := (&Pipeline{Nodes: []*Node{n}}).Validate(); err != nil {
		t.Fatal(err)
	}
}

// Il separatore scritto come \t vale come tabulazione, anche nell'export awk.
func TestLogicSepEscape(t *testing.T) {
	if SepFromText(`\t`) != "\t" || SepFromText(`a\\tb`) != `a\tb` || SepToText("\t") != `\t` {
		t.Fatal("conversione del separatore")
	}
	for _, sep := range []string{"\t", `\t`} {
		n := &Node{ID: "g", Type: TypeLogic, LogicOp: LogicIntersect, Inputs: 2, Key: "fields", KeyFields: "1", KeySep: sep}
		var out bytes.Buffer
		_, err := RunLogic(n, []io.Reader{strings.NewReader("a b\t1\nc\t2\n"), strings.NewReader("a b\t9\n")}, func(s string) string { return s }, &out)
		if err != nil || out.String() != "a b\t1\n" {
			t.Fatalf("sep %q: %q %v", sep, out.String(), err)
		}
	}
}
