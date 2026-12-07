// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runAll esegue la pipeline e restituisce gli output (letti per intero) di ogni porta.
func runAll(t *testing.T, p *Pipeline, opt Options) map[string]string {
	t.Helper()
	outs := run(t, p, opt)
	m := map[string]string{}
	for id, oc := range outs {
		m[id+"#status"] = oc.Result.Status
		for port, pk := range oc.Outputs {
			b, err := pk.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			m[id+"."+port] = string(b)
		}
	}
	return m
}

func TestSpoolEquivalence(t *testing.T) {
	dir := copyExamples(t, "accessi-falliti.pipe.yaml", "auth-esempio.log", "confronto-config.pipe.yaml",
		"riepilogo-log.pipe.yaml", "estrai-ip.pipe.yaml")
	for _, name := range []string{"accessi-falliti.pipe.yaml", "confronto-config.pipe.yaml", "riepilogo-log.pipe.yaml"} {
		p, _ := Load(filepath.Join(dir, name))
		want := runAll(t, p, Options{Mode: ModeFull, RunEffects: true})
		wantFile, _ := os.ReadFile(filepath.Join(dir, "rapporto-attacchi.txt"))
		old := SpoolThreshold
		SpoolThreshold = 512
		p, _ = Load(filepath.Join(dir, name))
		got := runAll(t, p, Options{Mode: ModeFull, RunEffects: true})
		gotFile, _ := os.ReadFile(filepath.Join(dir, "rapporto-attacchi.txt"))
		SpoolThreshold = old
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s %s: su disco %d byte, in memoria %d byte", name, k, len(got[k]), len(v))
			}
		}
		if string(gotFile) != string(wantFile) {
			t.Errorf("%s: rapporto diverso", name)
		}
	}
	d, _ := SpoolDir()
	if files, _ := os.ReadDir(d); len(files) == 0 {
		t.Fatal("nessun dato finito su disco: la soglia non ha avuto effetto")
	}
}

func TestBigOutputNotTruncated(t *testing.T) {
	old := SpoolThreshold
	SpoolThreshold = 1 << 20
	defer func() { SpoolThreshold = old }()
	// 300 MB passano oltre il vecchio limite in memoria di 256 MB.
	p := &Pipeline{Dir: t.TempDir(),
		Nodes: []*Node{{ID: "g", Type: TypeCommand, Program: "head", Args: []string{"-c", "314572800", "/dev/zero"}, Input: "none"}, cmd("w", "wc", "-c")},
		Edges: []Edge{{"g.out", "w.in"}}}
	outs := run(t, p, Options{Mode: ModeFull})
	if got := strings.TrimSpace(data(outs["w"], "out")); got != "314572800" {
		t.Fatalf("wc: %q", got)
	}
	if pk := outs["g"].Outputs["out"]; pk.File == "" || pk.Len() != 314572800 {
		t.Fatalf("pacchetto: %+v", pk)
	}
	if pv := outs["g"].Result.Out; !pv.Truncated || pv.Size != 314572800 {
		t.Fatalf("anteprima: %+v", pv)
	}
	CleanupSpool()
}

func TestStreamingChains(t *testing.T) {
	dir := copyExamples(t, "accessi-falliti.pipe.yaml", "auth-esempio.log", "confronto-config.pipe.yaml")
	for _, name := range []string{"accessi-falliti.pipe.yaml", "confronto-config.pipe.yaml"} {
		p, _ := Load(filepath.Join(dir, name))
		want := runAll(t, p, Options{Mode: ModeFull, RunEffects: true})
		p, _ = Load(filepath.Join(dir, name))
		r := &Runner{p: p, opt: Options{Mode: ModeFull, RunEffects: true, Stream: true}}
		order, _ := p.Validate()
		r.findChains(order)
		if len(r.chains) == 0 && name == "accessi-falliti.pipe.yaml" {
			t.Fatalf("%s: nessuna catena trovata", name)
		}
		got := runAll(t, p, Options{Mode: ModeFull, RunEffects: true, Stream: true})
		for k, v := range want {
			if strings.HasSuffix(k, "#status") && got[k] != v {
				t.Errorf("%s %s: %s, atteso %s", name, k, got[k], v)
			}
		}
		// Gli output dei nodi finali delle catene coincidono.
		for head, chain := range r.chains {
			last := chain[len(chain)-1].ID
			if got[last+".out"] != want[last+".out"] {
				t.Errorf("%s catena %s: output finale diverso", name, head)
			}
		}
	}
}

func TestStreamingEarlyExitAndFailure(t *testing.T) {
	// yes non finisce mai: head -n 3 chiude la pipe e la catena deve terminare con successo.
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{textIn("a", ""),
		{ID: "y", Type: TypeCommand, Program: "yes", Args: []string{"riga"}},
		cmd("h", "head", "-n", "3"), cmd("t", "tr", "a-z", "A-Z")},
		Edges: []Edge{{"a.out", "y.in"}, {"y.out", "h.in"}, {"h.out", "t.in"}}}
	outs := run(t, p, Options{Mode: ModeFull, Stream: true})
	if data(outs["t"], "out") != "RIGA\nRIGA\nRIGA\n" || outs["y"].Result.Status != StOK {
		t.Fatalf("uscita anticipata: %q y=%+v", data(outs["t"], "out"), outs["y"].Result)
	}
	if !strings.Contains(outs["h"].Result.Message, "streaming") {
		t.Fatalf("%+v", outs["h"].Result)
	}
	// Un errore in mezzo blocca i nodi successivi della catena.
	p.Nodes[2] = cmd("h", "sh", "-c", "head -n 1; exit 5")
	outs = run(t, p, Options{Mode: ModeFull, Stream: true})
	if outs["h"].Result.Status != StError || outs["t"].Result.Status != StBlocked {
		t.Fatalf("h=%s t=%s", outs["h"].Result.Status, outs["t"].Result.Status)
	}
}

func TestStreamingBigData(t *testing.T) {
	p := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{
		{ID: "g", Type: TypeCommand, Program: "head", Args: []string{"-c", "209715200", "/dev/zero"}, Input: "none"},
		cmd("c", "tr", "\\000", "x"), cmd("w", "wc", "-c")},
		Edges: []Edge{{"g.out", "c.in"}, {"c.out", "w.in"}}}
	outs := run(t, p, Options{Mode: ModeFull, Stream: true})
	if got := strings.TrimSpace(data(outs["w"], "out")); got != "209715200" {
		t.Fatalf("wc %q", got)
	}
	if outs["c"].Result.Out.Size != 209715200 || !strings.HasPrefix(outs["c"].Result.Out.Text, "xxxx") {
		t.Fatalf("anteprima intermedia: %+v", outs["c"].Result.Out.Size)
	}
}
