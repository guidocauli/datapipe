//go:build !windows

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Nodo con ambiente conda: l'ambiente si crea dal .yml, il lockfile compare
// accanto, e un secondo run (o un'altra macchina) usa il lockfile.
func TestCondaNode(t *testing.T) {
	if _, err := exec.LookPath("micromamba"); err != nil {
		t.Skip("micromamba non disponibile")
	}
	if os.Getenv("DATAPIPE_TEST_CONDA") == "" {
		t.Skip("DATAPIPE_TEST_CONDA non impostata (serve la rete per creare l'ambiente)")
	}
	dir := t.TempDir()
	t.Setenv("DATAPIPE_CONDA_DIR", filepath.Join(dir, "envs-cache"))
	os.MkdirAll(filepath.Join(dir, "envs"), 0o755)
	os.WriteFile(filepath.Join(dir, "envs", "jq.yml"), []byte("channels: [conda-forge]\ndependencies: [jq=1.7]\n"), 0o644)
	p, err := Parse([]byte(`datapipe: 1
name: conda
nodes:
  - {id: in, type: input, pos: [0, 0], source: text, text: '{"b": [2, 3]}'}
  - {id: q, type: command, pos: [1, 0], program: jq, args: ["-c", ".b"], conda: envs/jq.yml}
edges:
  - [in.out, q.in]
`))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = dir
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if r := outs["q"].Result; r.Status != StOK || data(outs["q"], "out") != "[2,3]\n" {
		t.Fatalf("q: %s %s %q", r.Status, r.Message, data(outs["q"], "out"))
	}
	lock := filepath.Join(dir, "envs", "jq."+CondaPlatform()+".lock")
	b, err := os.ReadFile(lock)
	if err != nil || !strings.Contains(string(b), "@EXPLICIT") || !strings.Contains(string(b), "/jq-1.7") {
		t.Fatalf("lockfile: %v\n%s", err, b)
	}
	// un'altra macchina: cache degli ambienti vuota, l'ambiente si ricrea dal lockfile
	t.Setenv("DATAPIPE_CONDA_DIR", filepath.Join(dir, "other-machine"))
	outs, _ = Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if data(outs["q"], "out") != "[2,3]\n" {
		t.Fatalf("dal lockfile: %s", outs["q"].Result.Message)
	}
	ready, _ := filepath.Glob(filepath.Join(dir, "other-machine", "*", condaReady))
	if len(ready) != 1 {
		t.Fatalf("ambienti: %v", ready)
	}
	if b, _ := os.ReadFile(ready[0]); !strings.HasSuffix(strings.TrimSpace(string(b)), ".lock") {
		t.Errorf("ambiente non creato dal lockfile: %s", b)
	}
}

func TestCondaPaths(t *testing.T) {
	if got := CondaLockPath("/x/envs/align.yml"); !strings.HasPrefix(got, "/x/envs/align.") || !strings.HasSuffix(got, ".lock") {
		t.Errorf("lock: %s", got)
	}
	p, _ := Parse([]byte("datapipe: 1\nname: x\nnodes:\n  - {id: c, type: command, pos: [0, 0], program: ls, conda: e.yml, container: alpine}\nedges: []\n"))
	p.Dir = t.TempDir()
	outs, _ := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if !strings.Contains(outs["c"].Result.Message, "conda") {
		t.Errorf("conda + container: %q", outs["c"].Result.Message)
	}
}

// "lock" fissa il digest delle immagini (runtime finto).
func TestPinImage(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
case "$1" in
pull) echo pulled ;;
image) echo "docker.io/library/alpine@sha256:0123456789abcdef" ;;
esac
`), 0o755)
	p, _ := Parse([]byte("datapipe: 1\nname: x\nnodes:\n  - {id: c, type: command, pos: [0, 0], program: ls, container: 'alpine:3.20', runtime: " + filepath.Join(bin, "docker") + "}\n  - {id: d, type: command, pos: [0, 1], program: ls, container: 'alpine@sha256:aa'}\nedges: []\n"))
	res := LockPipeline(context.Background(), p, nil)
	if len(res.Errors) > 0 {
		t.Fatal(res.Errors)
	}
	if got := p.NodeByID("c").Container; got != "alpine:3.20@sha256:0123456789abcdef" {
		t.Errorf("immagine fissata: %s", got)
	}
	if _, ok := res.Pinned["d"]; ok {
		t.Error("immagine già fissata toccata")
	}
}
