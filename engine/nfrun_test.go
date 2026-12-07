// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Test del motore Nextflow del run completo: confronto con il motore interno
// (solo con PNS_TEST_NEXTFLOW e nextflow nel PATH).

package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func needNextflow(t *testing.T) {
	t.Helper()
	if os.Getenv("PNS_TEST_NEXTFLOW") == "" {
		t.Skip("PNS_TEST_NEXTFLOW non impostata")
	}
	if _, err := exec.LookPath("nextflow"); err != nil {
		t.Skip("nextflow non disponibile")
	}
}

func pktText(pk *Packet) string {
	if pk == nil {
		return "<nil>"
	}
	b, _ := pk.Bytes()
	return string(b)
}

func TestExecutorDefault(t *testing.T) {
	p := &Pipeline{Settings: &Settings{Executor: ExecNextflow}}
	if executor(p, Options{}) != ExecNextflow || executor(p, Options{Executor: "local"}) != "" {
		t.Error("precedenza di Options.Executor")
	}
	if executor(&Pipeline{}, Options{Executor: ExecNextflow}) != ExecNextflow {
		t.Error("Options.Executor senza impostazioni")
	}
}

func TestSyncDirKeepsUnchanged(t *testing.T) {
	dir := t.TempDir()
	if err := syncDir(map[string]string{"a.nf": "x", "bin/s.sh": "y"}, dir); err != nil {
		t.Fatal(err)
	}
	st1, _ := os.Stat(filepath.Join(dir, "bin/s.sh"))
	os.Chtimes(filepath.Join(dir, "bin/s.sh"), st1.ModTime().Add(-3600e9), st1.ModTime().Add(-3600e9))
	st1, _ = os.Stat(filepath.Join(dir, "bin/s.sh"))
	if err := syncDir(map[string]string{"bin/s.sh": "y"}, dir); err != nil {
		t.Fatal(err)
	}
	st2, err := os.Stat(filepath.Join(dir, "bin/s.sh"))
	if err != nil || !st2.ModTime().Equal(st1.ModTime()) || st2.Mode().Perm() != 0o755 {
		t.Errorf("script riscritto o permessi errati: %v %v", err, st2)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.nf")); err == nil {
		t.Error("file non più esportato rimasto")
	}
}

func TestNextflowExecutorMatchesEngine(t *testing.T) {
	needNextflow(t)
	withPipeNodeBinary(t)
	dir, pipes := examplesEN(t)
	var paths []string
	for _, name := range pipes {
		paths = append(paths, filepath.Join(dir, name))
	}
	// con PNS_TEST_NEXTFLOW=all anche gli esempi avanzati e di bioinformatica
	// (ambienti conda: lento), copiati con i loro dati
	if os.Getenv("PNS_TEST_NEXTFLOW") == "all" {
		root := t.TempDir()
		for _, g := range []string{"advanced", "bio"} {
			if err := exec.Command("cp", "-r", filepath.Join("..", "examples", g), root).Run(); err != nil {
				t.Fatal(err)
			}
			m, _ := filepath.Glob(filepath.Join(root, g, "en", "*.pipe.yaml"))
			paths = append(paths, m...)
		}
	}
	for _, path := range paths {
		name := filepath.Base(path)
		p, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		local := run(t, p, Options{Mode: ModeFull, RunEffects: true})
		p2, _ := Load(path)
		var running bool
		nf, err := Run(context.Background(), p2, Options{Mode: ModeFull, RunEffects: true, Executor: ExecNextflow}, func(r Result) {
			if r.Status == StRunning {
				running = true
			}
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !running {
			t.Errorf("%s: nessuno stato in corso", name)
		}
		for _, n := range p.Nodes {
			a, b := local[n.ID], nf[n.ID]
			if b == nil {
				t.Errorf("%s %s: risultato mancante", name, n.ID)
				continue
			}
			if a.Result.Status != b.Result.Status || a.Result.Branch != b.Result.Branch {
				t.Errorf("%s %s: stato %s/%s ramo %q/%q", name, n.ID, a.Result.Status, b.Result.Status, a.Result.Branch, b.Result.Branch)
			}
			for port := range a.Outputs {
				if port == "err" {
					continue
				}
				if n.Program == "df" {
					continue // spazio libero: cambia tra un run e l'altro
				}
				if x, y := stable(pktText(a.Outputs[port])), stable(pktText(b.Outputs[port])); x != y {
					t.Errorf("%s %s.%s: diversi\n%s", name, n.ID, port, firstDiff(x, y))
				}
			}
		}
		// secondo run: tutto dalla cache di Nextflow (-resume)
		cached := 0
		_, err = Run(context.Background(), p2, Options{Mode: ModeFull, RunEffects: true, Executor: ExecNextflow}, func(r Result) {
			if r.Cached {
				cached++
			}
		})
		if err != nil || cached != len(p.Nodes) {
			t.Errorf("%s: resume %d nodi su %d (%v)", name, cached, len(p.Nodes), err)
		}
	}
}

func TestNextflowExecutorFailure(t *testing.T) {
	needNextflow(t)
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{
		{ID: "a", Type: TypeCommand, Program: "sh", Args: []string{"-c", "echo boom >&2; exit 3"}},
		{ID: "b", Type: TypeCommand, Program: "cat"},
	}, Edges: []Edge{{"a.out", "b.in"}}}
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, Executor: ExecNextflow}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := outs["a"], outs["b"]
	if a.Result.Status != StError || a.Result.ExitCode != 3 || a.Result.Err == nil || !strings.Contains(a.Result.Err.Text, "boom") {
		t.Errorf("a: %+v %+v", a.Result, a.Result.Err)
	}
	if b.Result.Status != StBlocked || b.FailedAt == "" {
		t.Errorf("b: %+v %q", b.Result, b.FailedAt)
	}
}

var dateLine = regexp.MustCompile(`(?m)^.*Date=.*$`)

// stable toglie le righe con la data di esecuzione (bcftools la scrive nell'intestazione).
func stable(s string) string { return dateLine.ReplaceAllString(s, "") }

func firstDiff(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(la) || i < len(lb); i++ {
		var x, y string
		if i < len(la) {
			x = la[i]
		}
		if i < len(lb) {
			y = lb[i]
		}
		if x != y {
			return fmt.Sprintf("riga %d: %q / %q", i+1, x, y)
		}
	}
	return ""
}

// globFeed (export bash del Per ogni sui file) deve dare gli stessi percorsi
// del motore: assoluti e normalizzati.
func TestGlobFeedMatchesEngine(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "x", "sub"), 0o755)
	os.MkdirAll(filepath.Join(root, "y"), 0o755)
	for _, f := range []string{"y/a.txt", "y/b.txt", "x/c.txt", "x/sub/d.txt", "y/e.log"} {
		os.WriteFile(filepath.Join(root, f), nil, 0o644)
	}
	dir := filepath.Join(root, "x")
	p := &Pipeline{Dir: dir}
	r := &Runner{p: p, vars: map[string]string{}}
	for _, pat := range []string{"../y/*.txt", "*.txt", "sub/*.txt", filepath.Join(root, "y", "*.txt"), "{dir}/../y/*.txt", "nessuna/*.txt"} {
		want, _ := r.globFiles(&Node{Glob: pat})
		script := "DIR=" + shq(dir) + "; cd \"$DIR\"; { " + globFeed(pat) + "; } | tr '\\0' '\\n'"
		out, _ := exec.Command("bash", "-c", script).Output()
		got := strings.Fields(string(out))
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: %v, motore %v", pat, got, want)
		}
	}
}
