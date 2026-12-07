//go:build !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const memPipe = `pipenode: 1
name: mem
nodes:
  - id: in
    type: input
    pos: [0, 0]
    source: text
    text: "x\n"
  - id: hog
    type: script
    pos: [1, 0]
    lang: python
    mem_limit: 60
    code: |
      import time
      b = bytearray(300 << 20)
      for i in range(0, len(b), 4096):
          b[i] = 1
      time.sleep(3)
      print("done")
  - id: light
    type: script
    pos: [1, 1]
    lang: sh
    mem_limit: 200
    code: |
      sleep 0.3; cat
edges:
  - [in.out, hog.in]
  - [in.out, light.in]
`

// Un nodo oltre il limite di memoria si ferma con un errore chiaro; uno
// entro il limite gira normalmente.
func TestMemLimit(t *testing.T) {
	p, err := Parse([]byte(memPipe))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = t.TempDir()
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	hog := outs["hog"].Result
	if hog.Status != StError || !strings.Contains(hog.Message, "60 MB") {
		t.Fatalf("hog: %s %q", hog.Status, hog.Message)
	}
	if hog.Duration > 2500 {
		t.Errorf("fermato troppo tardi: %.0f ms", hog.Duration)
	}
	if l := outs["light"].Result; l.Status != StOK {
		t.Fatalf("light: %s %s", l.Status, l.Message)
	}
	if !errors.Is(ErrMemLimit, ErrMemLimit) {
		t.Fatal()
	}
}

// Il profilo registra inizio, CPU e memoria dei nodi.
func TestProfile(t *testing.T) {
	p, err := Parse([]byte(`pipenode: 1
name: prof
nodes:
  - {id: in, type: input, pos: [0, 0], source: text, text: "x\n"}
  - id: busy
    type: script
    pos: [1, 0]
    lang: python
    code: |
      s = 0
      for i in range(3000000):
          s += i
      b = bytearray(40 << 20)
      print(s)
  - {id: after, type: command, pos: [2, 0], program: cat}
edges:
  - [in.out, busy.in]
  - [busy.out, after.in]
`))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = t.TempDir()
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	b := outs["busy"].Result
	if b.CPU < 50 || b.MaxRSS < 40<<20 || b.Cores != 1 {
		t.Fatalf("profilo di busy: cpu %.0f ms, rss %d, core %d", b.CPU, b.MaxRSS, b.Cores)
	}
	a := outs["after"].Result
	if a.Start < b.Start+b.Duration-5 {
		t.Errorf("after inizia (%.1f) prima della fine di busy (%.1f)", a.Start, b.Start+b.Duration)
	}
	txt := FormatProfile(Profile(p, outs), 30)
	if !strings.Contains(txt, "busy") || !strings.Contains(txt, "█") {
		t.Errorf("profilo:\n%s", txt)
	}
	t.Log("\n" + txt)
}
