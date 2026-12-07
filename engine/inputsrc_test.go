//go:build !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func inputOutcome(t *testing.T, n *Node, mode string) *Outcome {
	t.Helper()
	n.ID, n.Type = "i", TypeInput
	p := &Pipeline{Nodes: []*Node{n}}
	return run(t, p, Options{Mode: mode})["i"]
}

func TestInputCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	oc := inputOutcome(t, &Node{Source: SourceCommand, Program: "printf", Args: []string{"%s\\n", "a", "b", "c"}}, ModeFull)
	if oc.Result.Status != StOK || data(oc, "out") != "a\nb\nc\n" {
		t.Fatalf("%+v %q", oc.Result, data(oc, "out"))
	}
	// codice di uscita non accettato
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "sh", Args: []string{"-c", "echo x; exit 3"}}, ModeFull)
	if oc.Result.Status != StError {
		t.Fatalf("%+v", oc.Result)
	}
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "sh", Args: []string{"-c", "echo x; exit 3"}, OkCodes: []int{0, 3}}, ModeFull)
	if oc.Result.Status != StOK || data(oc, "out") != "x\n" {
		t.Fatalf("%+v", oc.Result)
	}
	// comando infinito fermato dal limite di righe
	t0 := time.Now()
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "yes", Args: []string{"riga"}, LimitLines: 5}, ModeFull)
	if oc.Result.Status != StOK || data(oc, "out") != strings.Repeat("riga\n", 5) || time.Since(t0) > 5*time.Second {
		t.Fatalf("%+v %q", oc.Result, data(oc, "out"))
	}
	// limite di byte
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "yes", LimitBytes: 7}, ModeFull)
	if data(oc, "out") != "y\ny\ny\ny" {
		t.Fatalf("%q", data(oc, "out"))
	}
	// limite di tempo: fine normale, non un errore
	t0 = time.Now()
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "sh", Args: []string{"-c", "echo primo; sleep 30; echo secondo"}, LimitSeconds: 0.3}, ModeFull)
	if oc.Result.Status != StOK || data(oc, "out") != "primo\n" || time.Since(t0) > 5*time.Second {
		t.Fatalf("%+v %q %v", oc.Result, data(oc, "out"), time.Since(t0))
	}
	// anteprima: il campione limita anche un comando senza fine, e il risultato è un campione
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "yes"}, ModeSample)
	if oc.Result.Status != StOK || !oc.Result.Sample || strings.Count(data(oc, "out"), "\n") != 1000 {
		t.Fatalf("%+v %d", oc.Result, len(data(oc, "out")))
	}
	// variabili negli argomenti
	p := &Pipeline{Vars: []Var{{Name: "n", Value: "2"}}, Nodes: []*Node{{ID: "i", Type: TypeInput, Source: SourceCommand, Program: "seq", Args: []string{"{var:n}"}}}}
	if got := data(run(t, p, Options{Mode: ModeFull})["i"], "out"); got != "1\n2\n" {
		t.Fatalf("%q", got)
	}
	// stderr nell'anteprima degli errori
	oc = inputOutcome(t, &Node{Source: SourceCommand, Program: "sh", Args: []string{"-c", "echo dati; echo avviso >&2"}}, ModeFull)
	if oc.Result.Err == nil || !strings.Contains(oc.Result.Err.Text, "avviso") {
		t.Fatalf("%+v", oc.Result.Err)
	}
	if !contains((&Pipeline{Nodes: []*Node{{ID: "i", Type: TypeInput, Source: SourceCommand, Program: "seq"}}}).Programs(), "seq") {
		t.Fatal("programma non elencato")
	}
}

func TestInputStream(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	dir := t.TempDir()
	// FIFO con chi scrive
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skip(err)
	}
	go func() {
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err == nil {
			f.WriteString("uno\ndue\ntre\n")
			f.Close()
		}
	}()
	oc := inputOutcome(t, &Node{Source: SourceStream, Path: fifo}, ModeFull)
	if oc.Result.Status != StOK || data(oc, "out") != "uno\ndue\ntre\n" {
		t.Fatalf("%+v %q", oc.Result, data(oc, "out"))
	}
	// FIFO senza chi scrive: il limite di tempo sblocca l'apertura
	t0 := time.Now()
	oc = inputOutcome(t, &Node{Source: SourceStream, Path: fifo, LimitSeconds: 0.3}, ModeFull)
	if oc.Result.Status != StOK || data(oc, "out") != "" || time.Since(t0) > 5*time.Second {
		t.Fatalf("%+v %v", oc.Result, time.Since(t0))
	}
	// FIFO che scrive piano: il tempo ferma la lettura a metà
	go func() {
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err == nil {
			f.WriteString("subito\n")
			time.Sleep(3 * time.Second)
			f.WriteString("tardi\n")
			f.Close()
		}
	}()
	oc = inputOutcome(t, &Node{Source: SourceStream, Path: fifo, LimitSeconds: 0.5}, ModeFull)
	if data(oc, "out") != "subito\n" || !strings.Contains(oc.Result.Message, "tempo") && !strings.Contains(oc.Result.Message, "time") {
		t.Fatalf("%+v %q", oc.Result, data(oc, "out"))
	}
	// device a caratteri: senza limiti è un errore, con un limite di byte va
	if _, err := os.Stat("/dev/zero"); err == nil {
		oc = inputOutcome(t, &Node{Source: SourceStream, Path: "/dev/zero"}, ModeFull)
		if oc.Result.Status != StError {
			t.Fatalf("%+v", oc.Result)
		}
		oc = inputOutcome(t, &Node{Source: SourceStream, Path: "/dev/zero", LimitBytes: 4096}, ModeFull)
		if oc.Result.Status != StOK || len(data(oc, "out")) != 4096 {
			t.Fatalf("%+v %d", oc.Result, len(data(oc, "out")))
		}
		// nell'anteprima bastano i limiti del campione
		oc = inputOutcome(t, &Node{Source: SourceStream, Path: "/dev/urandom"}, ModeSample)
		if oc.Result.Status != StOK || !oc.Result.Sample {
			t.Fatalf("%+v", oc.Result)
		}
	}
	// un file normale si legge fino alla fine
	f := filepath.Join(dir, "f.txt")
	os.WriteFile(f, []byte("x\ny\n"), 0o644)
	oc = inputOutcome(t, &Node{Source: SourceStream, Path: f, LimitLines: 1}, ModeFull)
	if data(oc, "out") != "x\n" {
		t.Fatalf("%q", data(oc, "out"))
	}
}

func TestInputSourceExport(t *testing.T) {
	if _, err := exec.LookPath("timeout"); err != nil {
		t.Skip()
	}
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{
		{ID: "i", Type: TypeInput, Source: SourceCommand, Program: "yes", Args: []string{"z"}, LimitLines: 3},
		{ID: "j", Type: TypeInput, Source: SourceCommand, Program: "sh", Args: []string{"-c", "echo a; sleep 20"}, LimitSeconds: 0.5},
		{ID: "k", Type: TypeInput, Source: SourceStream, Path: "/dev/zero", LimitBytes: 10},
		{ID: "m", Type: TypeMerge, Mode: "concat", Inputs: 2},
		{ID: "w", Type: TypeCommand, Program: "wc", Args: []string{"-c"}},
		{ID: "m2", Type: TypeMerge, Mode: "concat", Inputs: 2},
	}, Edges: []Edge{{"i.out", "m.in1"}, {"j.out", "m.in2"}, {"k.out", "w.in"}, {"m.out", "m2.in1"}, {"w.out", "m2.in2"}}}
	want := data(run(t, p, Options{Mode: ModeFull})["m2"], "out")
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(p.Dir, "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	out, err := exec.Command("bash", f).CombinedOutput()
	got := strings.ReplaceAll(string(out), " ", "")
	if err != nil || got != strings.ReplaceAll(want, " ", "") {
		t.Fatalf("%v\n%q\n%q", err, got, want)
	}
}

// Stop durante l'attesa di chi scrive su una FIFO.
func TestInputStreamCancel(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skip(err)
	}
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{{ID: "i", Type: TypeInput, Source: SourceStream, Path: fifo}}}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	t0 := time.Now()
	outs, _ := Run(ctx, p, Options{Mode: ModeFull}, nil)
	if time.Since(t0) > 5*time.Second || outs["i"] == nil || outs["i"].Result.Status != StCancelled {
		t.Fatalf("%v %+v", time.Since(t0), outs["i"])
	}
	// anche per un comando
	p = &Pipeline{Dir: t.TempDir(), Nodes: []*Node{{ID: "i", Type: TypeInput, Source: SourceCommand, Program: "sleep", Args: []string{"30"}}}}
	ctx, cancel = context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	t0 = time.Now()
	outs, _ = Run(ctx, p, Options{Mode: ModeFull}, nil)
	if time.Since(t0) > 5*time.Second || outs["i"].Result.Status != StCancelled {
		t.Fatalf("%v %+v", time.Since(t0), outs["i"].Result)
	}
}
