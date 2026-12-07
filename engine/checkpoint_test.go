//go:build !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ckptPipe = `pipenode: 1
name: ckpt
vars:
  - name: fail
    value: "1"
nodes:
  - id: in
    type: input
    pos: [0, 0]
    path: data.txt
  - id: slow
    type: script
    pos: [1, 0]
    lang: sh
    code: |
      echo x >> counter
      tr a-z A-Z
  - id: side
    type: script
    pos: [1, 1]
    lang: sh
    code: |
      echo y >> counter2
      wc -l
  - id: bad
    type: script
    pos: [2, 0]
    lang: sh
    args: ["{var:fail}"]
    code: |
      [ "$1" = 1 ] && { echo boom >&2; exit 3; }
      sed 's/^/ok /'
  - id: out
    type: output
    pos: [3, 0]
    path: result.txt
edges:
  - [in.out, slow.in]
  - [in.out, side.in]
  - [slow.out, bad.in]
  - [bad.out, out.in]
`

func ckptSetup(t *testing.T) (string, *Pipeline, *Checkpoint) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte("alpha\nbeta\n"), 0o644)
	p, err := Parse([]byte(ckptPipe))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = dir
	c, err := OpenCheckpointDir(filepath.Join(dir, "ckpt"))
	if err != nil {
		t.Fatal(err)
	}
	return dir, p, c
}

func setVar(p *Pipeline, k, v string) {
	for i := range p.Vars {
		if p.Vars[i].Name == k {
			p.Vars[i].Value = v
		}
	}
}

func count(t *testing.T, path string) int {
	b, _ := os.ReadFile(path)
	return strings.Count(string(b), "\n")
}

// Un run fallito lascia il checkpoint; la ripresa riusa i nodi completati,
// riesegue quello fallito e alla fine cancella il checkpoint.
func TestCheckpointResume(t *testing.T) {
	dir, p, c := ckptSetup(t)
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	if outs["bad"].Result.Status != StError || outs["out"].Result.Status != StBlocked {
		t.Fatalf("primo run: %v %v", outs["bad"].Result.Status, outs["out"].Result.Status)
	}
	if n, _ := c.Info(); n != 3 { // in, slow, side
		t.Fatalf("nodi salvati: %d", n)
	}
	setVar(p, "fail", "0")
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c, Resume: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"in", "slow", "side"} {
		if !outs[id].Result.Resumed {
			t.Errorf("%s non ripreso", id)
		}
	}
	if outs["bad"].Result.Resumed || outs["bad"].Result.Status != StOK {
		t.Fatalf("bad: %+v", outs["bad"].Result)
	}
	if got := count(t, filepath.Join(dir, "counter")); got != 1 {
		t.Errorf("slow eseguito %d volte", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "result.txt")); string(b) != "ok ALPHA\nok BETA\n" {
		t.Errorf("risultato %q", b)
	}
	if n, _ := c.Info(); n != 0 {
		t.Errorf("checkpoint non cancellato: %d nodi", n)
	}
}

// Un input cambiato invalida il nodo e tutto ciò che sta a valle.
func TestCheckpointInputChanged(t *testing.T) {
	dir, p, c := ckptSetup(t)
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte("gamma\n"), 0o644)
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c, Resume: true}, nil)
	for _, id := range []string{"in", "slow", "side"} {
		if outs[id].Result.Resumed {
			t.Errorf("%s ripreso con un input diverso", id)
		}
	}
	if got := count(t, filepath.Join(dir, "counter")); got != 2 {
		t.Errorf("slow eseguito %d volte", got)
	}
}

// Senza Resume il checkpoint si scrive ma non si usa; un run riuscito lo cancella.
func TestCheckpointNoResume(t *testing.T) {
	dir, p, c := ckptSetup(t)
	setVar(p, "fail", "0")
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	if n, _ := c.Info(); n != 0 {
		t.Errorf("checkpoint rimasto dopo un run riuscito: %d", n)
	}
	setVar(p, "fail", "1")
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	if got := count(t, filepath.Join(dir, "counter")); got != 3 {
		t.Errorf("senza Resume slow eseguito %d volte invece di 3", got)
	}
	// l'anteprima non scrive il checkpoint
	c.Clear()
	Run(context.Background(), p, Options{Mode: ModeSample, Checkpoint: c}, nil)
	if n, _ := c.Info(); n != 0 {
		t.Errorf("l'anteprima ha scritto il checkpoint")
	}
}

// Un file grande (su disco) ripreso resta leggibile dopo la cancellazione
// del checkpoint.
func TestCheckpointLargeFile(t *testing.T) {
	old := SpoolThreshold
	SpoolThreshold = 64
	defer func() { SpoolThreshold = old }()
	dir, p, c := ckptSetup(t)
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte(strings.Repeat("line of text\n", 50)), 0o644)
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	setVar(p, "fail", "0")
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c, Resume: true}, nil)
	if !outs["slow"].Result.Resumed {
		t.Fatal("slow non ripreso")
	}
	pk := outs["slow"].Outputs["out"]
	if pk.File == "" {
		t.Fatal("atteso un pacchetto su disco")
	}
	b, err := pk.Bytes()
	if err != nil || !strings.HasPrefix(string(b), "LINE OF TEXT") {
		t.Fatalf("dati ripresi illeggibili: %v %q", err, b[:min(20, len(b))])
	}
}

// Un file citato negli argomenti cambiato invalida il nodo; dopo un run
// fallito restano solo le voci di quel run.
func TestCheckpointArgFilesAndPrune(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte("a\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "words.txt"), []byte("a\n"), 0o644)
	p, err := Parse([]byte(`pipenode: 1
name: argfiles
nodes:
  - {id: in, type: input, pos: [0, 0], path: data.txt}
  - {id: g, type: command, pos: [1, 0], program: grep, args: ["-f", "{dir}/words.txt"], ok_codes: [0, 1]}
  - {id: bad, type: command, pos: [2, 0], program: "false"}
edges:
  - [in.out, g.in]
  - [g.out, bad.in]
`))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = dir
	c, _ := OpenCheckpointDir(filepath.Join(dir, "ckpt"))
	Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c}, nil)
	if n, _ := c.Info(); n != 2 {
		t.Fatalf("salvati %d", n)
	}
	os.WriteFile(filepath.Join(dir, "words.txt"), []byte("zzz\n"), 0o644)
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true, Checkpoint: c, Resume: true}, nil)
	if !outs["in"].Result.Resumed || outs["g"].Result.Resumed {
		t.Fatalf("in ripreso %v, g ripreso %v", outs["in"].Result.Resumed, outs["g"].Result.Resumed)
	}
	// la voce vecchia di g è stata tolta: restano in e il nuovo g
	if n, _ := c.Info(); n != 2 {
		t.Fatalf("dopo la potatura: %d voci", n)
	}
}
