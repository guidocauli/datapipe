//go:build !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const clusterPipe = `pipenode: 1
name: cluster
nodes:
  - {id: in, type: input, pos: [0, 0], source: text, text: "b\na\nc\n"}
  - {id: sort, type: command, pos: [1, 0], program: sort, cpus: 2, mem_limit: 300}
  - id: py
    type: script
    pos: [1, 1]
    lang: sh
    input: none
    inputs: 1
    args: ["{in}"]
    code: |
      tr a-z A-Z < "$1"
  - {id: loc, type: command, pos: [1, 2], program: wc, args: ["-l"], local: true}
  - id: each
    type: foreach
    pos: [2, 0]
    split: lines
    body: command
    program: sh
    args: ["-c", "echo item-$(cat)"]
    workers: 2
edges:
  - [in.out, sort.in]
  - [in.out, py.in]
  - [in.out, loc.in]
  - [sort.out, each.in]
`

func fakeCluster(t *testing.T) string {
	t.Helper()
	bin, _ := filepath.Abs("testdata/fakecluster")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	d := t.TempDir()
	t.Setenv("FAKE_CLUSTER", d)
	old := ClusterPoll
	ClusterPoll = 100 * time.Millisecond
	t.Cleanup(func() { ClusterPoll = old })
	return d
}

func runCluster(t *testing.T, kind string) (map[string]*Outcome, []Result, string) {
	fake := fakeCluster(t)
	p, err := Parse([]byte(clusterPipe))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = t.TempDir()
	p.Settings = &Settings{Cluster: kind}
	if kind == ClusterSlurm {
		p.Settings.ClusterArgs = []string{"--partition=short"}
	} else {
		p.Settings.ClusterArgs = []string{"+ProjectName = \"dp\""}
	}
	var mu sync.Mutex
	var seen []Result
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, func(r Result) {
		mu.Lock()
		seen = append(seen, r)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	return outs, seen, fake
}

func checkClusterRun(t *testing.T, outs map[string]*Outcome, seen []Result, kind string) {
	t.Helper()
	for id, want := range map[string]string{"sort": "a\nb\nc\n", "py": "B\nA\nC\n", "each": "item-a\nitem-b\nitem-c\n"} {
		if outs[id].Result.Status != StOK || data(outs[id], "out") != want {
			t.Errorf("%s: %s %q %s", id, outs[id].Result.Status, data(outs[id], "out"), outs[id].Result.Message)
		}
	}
	if strings.TrimSpace(data(outs["loc"], "out")) != "3" {
		t.Errorf("loc: %q", data(outs["loc"], "out"))
	}
	queued, job := false, false
	for _, r := range seen {
		if r.Node == "sort" && r.Queued {
			queued = true
		}
		if r.Node == "sort" && strings.HasPrefix(r.Job, kind+" ") {
			job = true
		}
		if r.Node == "loc" && r.Job != "" {
			t.Error("il nodo local è andato sul cluster")
		}
	}
	if !queued || !job {
		t.Errorf("stato del job non inviato: in coda %v, job %v", queued, job)
	}
	if outs["sort"].Result.CPU <= 0 || outs["sort"].Result.MaxRSS <= 0 {
		t.Errorf("profilo del job: cpu %v rss %v", outs["sort"].Result.CPU, outs["sort"].Result.MaxRSS)
	}
}

func TestClusterSlurm(t *testing.T) {
	outs, seen, fake := runCluster(t, ClusterSlurm)
	checkClusterRun(t, outs, seen, ClusterSlurm)
	// opzioni passate a sbatch
	args, _ := filepath.Glob(filepath.Join(fake, "*.args"))
	found := false
	for _, f := range args {
		b, _ := os.ReadFile(f)
		s := string(b)
		if strings.Contains(s, "--job-name=dp-sort") {
			found = true
			for _, want := range []string{"--cpus-per-task=2", "--mem=300M", "--partition=short"} {
				if !strings.Contains(s, want) {
					t.Errorf("sbatch senza %s:\n%s", want, s)
				}
			}
		}
	}
	if !found {
		t.Error("job di sort non trovato")
	}
}

func TestClusterHTCondor(t *testing.T) {
	outs, seen, fake := runCluster(t, ClusterHTCondor)
	checkClusterRun(t, outs, seen, ClusterHTCondor)
	subs, _ := filepath.Glob(filepath.Join(fake, "*.sub"))
	ok := false
	for _, f := range subs {
		b, _ := os.ReadFile(f)
		s := string(b)
		if strings.Contains(s, "batch_name = dp-sort") {
			ok = strings.Contains(s, "request_cpus = 2") && strings.Contains(s, "request_memory = 300MB") && strings.Contains(s, `+ProjectName = "dp"`)
		}
	}
	if !ok {
		t.Error("file di submit di sort incompleto")
	}
}

// Un job che sparisce senza codice di uscita è un errore chiaro; l'anteprima
// non usa mai il cluster.
func TestClusterNoResultAndPreview(t *testing.T) {
	fakeCluster(t)
	t.Setenv("FAKE_NO_RC", "1")
	p, _ := Parse([]byte(clusterPipe))
	p.Dir = t.TempDir()
	p.Settings = &Settings{Cluster: ClusterSlurm}
	// il nodo va sul cluster solo nel run completo
	outs, _ := Run(context.Background(), p, Options{Mode: ModeSample}, nil)
	if outs["sort"].Result.Status != StOK {
		t.Fatalf("anteprima: %s", outs["sort"].Result.Message)
	}
	oldG := ClusterResultGrace
	ClusterResultGrace = 300 * time.Millisecond
	defer func() { ClusterResultGrace = oldG }()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p.Nodes = p.Nodes[:2]
	p.Edges = p.Edges[:1]
	outs, _ = Run(ctx, p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if r := outs["sort"].Result; r.Status != StError || !strings.Contains(r.Message, "slurm") {
		t.Fatalf("atteso errore del job: %s %q", r.Status, r.Message)
	}
	// il run da riga di comando può togliere il cluster
	outs, _ = Run(ctx, p, Options{Mode: ModeFull, RunEffects: true, Cluster: "none"}, nil)
	if outs["sort"].Result.Status != StOK {
		t.Fatalf("--cluster none: %s", outs["sort"].Result.Message)
	}
}

// Annullare il run cancella i job in coda.
func TestClusterCancel(t *testing.T) {
	fake := fakeCluster(t)
	p, _ := Parse([]byte(`pipenode: 1
name: c
nodes:
  - {id: in, type: input, pos: [0, 0], source: text, text: "x\n"}
  - {id: s, type: command, pos: [1, 0], program: sleep, args: ["30"], input: none}
edges:
  - [in.out, s.in]
`))
	p.Dir = t.TempDir()
	p.Settings = &Settings{Cluster: ClusterSlurm}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(700 * time.Millisecond); cancel() }()
	t0 := time.Now()
	Run(ctx, p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if time.Since(t0) > 10*time.Second {
		t.Fatal("annullamento lento")
	}
	time.Sleep(200 * time.Millisecond)
	if c, _ := filepath.Glob(filepath.Join(fake, "*.cancel")); len(c) == 0 {
		t.Error("scancel non chiamato")
	}
}

func TestParseSlurm(t *testing.T) {
	if d := parseSlurmTime("1-02:03:04.5"); d != (26*time.Hour + 3*time.Minute + 4500*time.Millisecond) {
		t.Errorf("tempo: %v", d)
	}
	if d := parseSlurmTime("00:01.500"); d != 1500*time.Millisecond {
		t.Errorf("tempo: %v", d)
	}
	if m := parseSlurmMem("2048K"); m != 2048<<10 {
		t.Errorf("mem %d", m)
	}
	if m := parseSlurmMem("1.5G"); m != 3<<29 {
		t.Errorf("mem %d", m)
	}
}

// La cache condivisa scrive voci leggibili e scrivibili dal gruppo.
func TestSharedDiskCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	d, err := OpenSharedDiskCache(dir, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("ab", 32)
	oc := &Outcome{Result: Result{Status: StOK}, Outputs: map[string]*Packet{"out": {Data: []byte("hello\n")}}}
	if err := d.Put(key, oc); err != nil {
		t.Fatal(err)
	}
	entry := d.entry(key)
	for _, f := range []string{filepath.Dir(entry), entry} {
		st, _ := os.Stat(f)
		if st.Mode().Perm()&0o070 != 0o070 {
			t.Errorf("%s: permessi %v", f, st.Mode())
		}
	}
	for _, f := range []string{"meta.json", portFile("out")} {
		st, _ := os.Stat(filepath.Join(entry, f))
		if st.Mode().Perm() != 0o664 {
			t.Errorf("%s: permessi %v", f, st.Mode().Perm())
		}
	}
	got := d.Get(key)
	if got == nil || string(got.Outputs["out"].Data) != "hello\n" {
		t.Fatal("voce non riletta")
	}
}
