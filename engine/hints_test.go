// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Test dei messaggi d'errore guidati, su run veri.

package engine

import (
	"strings"
	"testing"
)

func hintsFor(t *testing.T, n *Node, mode string) ([]Hint, *Outcome) {
	t.Helper()
	p := &Pipeline{Nodes: []*Node{textIn("in", "alfa\nbeta\n"), n}, Edges: []Edge{{"in.out", n.ID + ".in"}}}
	if n.Type == TypeInput {
		p = &Pipeline{Nodes: []*Node{n}}
	}
	outs := run(t, p, Options{Mode: mode})
	oc := outs[n.ID]
	stderr := ""
	if oc.Result.Err != nil {
		stderr = oc.Result.Err.Text
	}
	return Explain(n, oc.Result, stderr, 10), oc
}

func hasFix(hs []Hint, fix string) *Hint {
	for i := range hs {
		if hs[i].Fix == fix {
			return &hs[i]
		}
	}
	return nil
}

func TestHintGrepNoMatch(t *testing.T) {
	n := cmd("g", "grep", "zeta")
	hs, oc := hintsFor(t, n, ModeFull)
	h := hasFix(hs, FixOkCode)
	if oc.Result.Status != StError || h == nil || h.Arg != "1" {
		t.Fatalf("%+v %+v", oc.Result, hs)
	}
	if !ApplyFix(n, h.Fix, h.Arg) || len(n.OkCodes) != 2 {
		t.Fatalf("correzione: %v", n.OkCodes)
	}
	if _, oc := hintsFor(t, n, ModeFull); oc.Result.Status != StOK {
		t.Errorf("dopo la correzione: %+v", oc.Result)
	}
}

func TestHintMissingProgram(t *testing.T) {
	hs, _ := hintsFor(t, cmd("x", "programma-che-non-esiste-dp"), ModeFull)
	if len(hs) == 0 || !strings.Contains(hs[0].Text, "programma-che-non-esiste-dp") {
		t.Fatalf("%+v", hs)
	}
	sc := &Node{ID: "s", Type: TypeScript, Lang: "bash", Code: "comando-che-non-esiste-dp --x\n"}
	hs, _ = hintsFor(t, sc, ModeFull)
	if len(hs) == 0 || !strings.Contains(hs[0].Text, "comando-che-non-esiste-dp") {
		t.Fatalf("script: %+v", hs)
	}
}

func TestHintScriptCRLF(t *testing.T) {
	sc := &Node{ID: "s", Type: TypeScript, Lang: "bash", Code: "x=1\r\necho $x\r\nfalse\r\n"}
	hs, oc := hintsFor(t, sc, ModeFull)
	h := hasFix(hs, FixScriptLF)
	if h == nil {
		t.Fatalf("%+v\n%s", hs, oc.Result.Err.Text)
	}
	ApplyFix(sc, h.Fix, h.Arg)
	if strings.Contains(sc.Code, "\r") {
		t.Error("a capo non convertiti")
	}
}

func TestHintTimeoutAndPython(t *testing.T) {
	n := cmd("s", "sleep", "5")
	n.Timeout = 0.3
	hs, _ := hintsFor(t, n, ModeSample)
	h := hasFix(hs, FixTimeout)
	if h == nil || h.Arg != "60" {
		t.Fatalf("timeout: %+v", hs)
	}
	ApplyFix(n, h.Fix, h.Arg)
	if n.Timeout != 60 {
		t.Error(n.Timeout)
	}
	py := cmd("p", "python3", "-c", "import modulo_che_non_esiste_dp")
	hs, _ = hintsFor(t, py, ModeFull)
	if len(hs) == 0 || !strings.Contains(hs[len(hs)-1].Text, "modulo_che_non_esiste_dp") {
		t.Fatalf("python: %+v", hs)
	}
}

func TestHintInputFileAndMessages(t *testing.T) {
	in := &Node{ID: "f", Type: TypeInput, Source: SourceFile, Path: "non-esiste-dp.txt"}
	hs, _ := hintsFor(t, in, ModeFull)
	if len(hs) == 0 || !strings.Contains(hs[0].Text, "non-esiste-dp.txt") {
		t.Fatalf("input: %+v", hs)
	}
	// casi riconosciuti dallo stderr
	for _, c := range []struct {
		n      *Node
		stderr string
		want   string
	}{
		{&Node{ID: "a", Type: TypeCommand, Program: "x", Host: "srv"}, "Permission denied (publickey,password).", "ssh-copy-id"},
		{&Node{ID: "a", Type: TypeCommand, Program: "x", Host: "srv"}, "Host key verification failed.", "ssh host"},
		{&Node{ID: "a", Type: TypeCommand, Program: "x", Container: "quay.io/x:1"}, "Error: initializing source: reading manifest 1 in quay.io/x: manifest unknown", "podman pull"},
		{&Node{ID: "a", Type: TypeCommand, Program: "awk"}, "awk: cmd. line:1: {print $1\nawk: cmd. line:1: ^ syntax error", "'{print $1}'"},
		{&Node{ID: "a", Type: TypeCommand, Program: "jq"}, "jq: error (at <stdin>:0): parse error: Invalid numeric literal at line 1", "JSON"},
		{&Node{ID: "a", Type: TypeCommand, Program: "sort"}, "sort: cannot read: dati.txt: No such file or directory", "dati.txt"},
		{&Node{ID: "a", Type: TypeCommand, Program: "x", Conda: "env.yml"}, "PackagesNotFoundError: The following packages are not available", "bioconda"},
	} {
		hs := Explain(c.n, Result{Status: StError, ExitCode: 1}, c.stderr, 10)
		if len(hs) == 0 || !strings.Contains(hs[0].Text, c.want) {
			t.Errorf("%q: %+v", c.stderr, hs)
		}
	}
	if hs := Explain(cmd("ok", "true"), Result{Status: StOK}, "", 10); hs != nil {
		t.Error("spiegazione per un nodo riuscito")
	}
	if hs := Explain(cmd("b", "x"), Result{Status: StBlocked}, "", 10); len(hs) != 1 {
		t.Error("nodo bloccato")
	}
}
