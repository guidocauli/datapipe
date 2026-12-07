//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/pipenode-studio/engine"
)

// Ripresa dalla GUI: dopo un run completo fallito compare "Riprendi"; la
// ripresa non riesegue i nodi già riusciti e, finita bene, il pulsante sparisce.
func TestGUIResumeAndProfile(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte("a\nb\n"), 0o644)
	src := `pipenode: 1
name: resume
vars:
  - {name: fail, value: "1"}
nodes:
  - {id: in, type: input, pos: [0, 0], path: data.txt}
  - id: slow
    type: script
    pos: [300, 0]
    lang: sh
    code: |
      echo x >> counter
      cat
  - id: bad
    type: script
    pos: [600, 0]
    lang: sh
    args: ["{var:fail}"]
    mem_limit: 512
    code: |
      [ "$1" = 1 ] && exit 3
      cat
edges:
  - [in.out, slow.in]
  - [slow.out, bad.in]
`
	path := filepath.Join(dir, "r.pipe.yaml")
	os.WriteFile(path, []byte(src), 0o644)
	p, err := engine.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	a.load(p, path)
	if a.resumeBtn.Visible() {
		t.Fatal("Riprendi visibile senza checkpoint")
	}
	a.run(engine.ModeFull)
	waitRun(t, a)
	if !a.resumeBtn.Visible() {
		t.Fatal("Riprendi non visibile dopo un run fallito")
	}
	a.p.Vars[0].Value = "0"
	a.resume = true
	a.run(engine.ModeFull)
	waitRun(t, a)
	if !a.results["slow"].Resumed || a.results["bad"].Status != engine.StOK {
		t.Fatalf("ripresa: slow %+v, bad %s", a.results["slow"], a.results["bad"].Status)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "counter")); string(b) != "x\n" {
		t.Errorf("slow rieseguito: %q", b)
	}
	if a.resumeBtn.Visible() {
		t.Error("Riprendi ancora visibile dopo un run riuscito")
	}
	if rows := a.currentProfile(); len(rows) != 3 {
		t.Errorf("profilo: %d righe", len(rows))
	}
	a.profileDialog()
	if len(a.win.Canvas().Overlays().List()) == 0 {
		t.Error("finestra del profilo non aperta")
	}
}

// Run completo su un cluster (Slurm finto): i nodi "local" restano qui, il job
// compare nell'anteprima, le impostazioni del cluster si vedono.
func TestGUICluster(t *testing.T) {
	bin, _ := filepath.Abs("../engine/testdata/fakecluster")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_CLUSTER", t.TempDir())
	old := engine.ClusterPoll
	engine.ClusterPoll = 50 * time.Millisecond
	defer func() { engine.ClusterPoll = old }()
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	p, err := engine.Parse([]byte(`pipenode: 1
name: cl
settings:
  cluster: slurm
  cluster_args: ["--partition=short"]
nodes:
  - {id: in, type: input, pos: [0, 0], source: text, text: "b\na\n"}
  - {id: s, type: command, pos: [300, 0], program: sort}
  - {id: w, type: command, pos: [300, 150], program: wc, args: ["-l"], local: true}
edges:
  - [in.out, s.in]
  - [in.out, w.in]
`))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = t.TempDir()
	a.load(p, "")
	a.run(engine.ModeFull)
	waitRun(t, a)
	if r := a.results["s"]; r.Status != engine.StOK || !strings.HasPrefix(r.Job, "slurm ") {
		t.Fatalf("s: %s job %q %s", r.Status, r.Job, r.Message)
	}
	if r := a.results["w"]; r.Job != "" {
		t.Error("il nodo local è andato sul cluster")
	}
	a.selectNode("")
	a.renderInspector()
	a.selectNode("w")
	// lo stato "in coda" nel canvas
	a.results["s"] = engine.Result{Node: "s", Status: engine.StRunning, Queued: true, Job: "slurm 7"}
	a.graph.Refresh()
	a.selectNode("s")
}
