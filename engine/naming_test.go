// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// I file, le cartelle e le variabili di DataPipe (il nome precedente) valgono ancora.
func TestLegacyNames(t *testing.T) {
	// file con "datapipe: 2"
	p, err := Parse([]byte("datapipe: 2\nname: vecchio\nversion: 1.0.0\nnodes: []\n"))
	if err != nil || p.Name != "vecchio" || p.ModVersion != "1.0.0" {
		t.Fatalf("file di DataPipe: %v %+v", err, p)
	}
	if unk := UnknownFields([]byte("datapipe: 2\nname: x\n")); len(unk) != 0 {
		t.Fatalf("campo datapipe segnalato come sconosciuto: %v", unk)
	}
	if _, err := Parse([]byte("datapipe: 99\nname: x\n")); err == nil {
		t.Fatal("versione troppo recente accettata")
	}
	b, _ := p.Marshal()
	if !strings.HasPrefix(string(b), CommandName+": 2\n") {
		t.Fatalf("salvataggio: %s", b)
	}

	// cartella di stato: la nuova, salvo se c'è solo quella di DataPipe
	dir := t.TempDir()
	if StateDir(dir) != filepath.Join(dir, ".pipenode") {
		t.Fatal("cartella di stato nuova")
	}
	os.MkdirAll(filepath.Join(dir, ".datapipe", "runs", "r1"), 0o755)
	os.WriteFile(filepath.Join(dir, ".datapipe", "runs", "r1", "run.json"), []byte(`{"id":"r1","datapipe":"2026.12.4","nodes":[]}`), 0o644)
	if StateDir(dir) != filepath.Join(dir, ".datapipe") {
		t.Fatal("cartella di DataPipe ignorata")
	}
	os.MkdirAll(filepath.Join(dir, ".pipenode", "runs", "r2"), 0o755)
	os.WriteFile(filepath.Join(dir, ".pipenode", "runs", "r2", "run.json"), []byte(`{"id":"r2","pipenode":"2026.12.6","nodes":[]}`), 0o644)
	if StateDir(dir) != filepath.Join(dir, ".pipenode") {
		t.Fatal("con entrambe vale la nuova")
	}
	runs, err := ListRuns(dir)
	if err != nil || len(runs) != 2 {
		t.Fatalf("storico da entrambe le cartelle: %d %v", len(runs), err)
	}
	for _, r := range runs {
		if r.PipeNode == "" || r.Legacy != "" {
			t.Errorf("versione del run %s: %q %q", r.ID, r.PipeNode, r.Legacy)
		}
	}

	// cartelle di configurazione e cache
	base := t.TempDir()
	if AppDir(base) != filepath.Join(base, "pipenode") {
		t.Fatal("cartella nuova")
	}
	os.MkdirAll(filepath.Join(base, "datapipe"), 0o755)
	if AppDir(base) != filepath.Join(base, "datapipe") {
		t.Fatal("cartella di DataPipe ignorata")
	}

	// variabili d'ambiente
	t.Setenv("DATAPIPE_TESTVAR", "vecchia")
	t.Setenv("DATAPIPE_OTHERVAR", "vecchia")
	t.Setenv("PNS_OTHERVAR", "nuova")
	os.Unsetenv("PNS_TESTVAR")
	LegacyEnv()
	defer os.Unsetenv("PNS_TESTVAR")
	if os.Getenv("PNS_TESTVAR") != "vecchia" || os.Getenv("PNS_OTHERVAR") != "nuova" {
		t.Fatalf("variabili: %q %q", os.Getenv("PNS_TESTVAR"), os.Getenv("PNS_OTHERVAR"))
	}
	if env := cpusEnv(3); len(env) != 2 || env[0] != "PNS_CPUS=3" || env[1] != "DATAPIPE_CPUS=3" {
		t.Fatalf("core: %v", env)
	}

	// ambiente conda creato da DataPipe: pronto, non si ricrea
	prefix := t.TempDir()
	os.WriteFile(filepath.Join(prefix, ".datapipe-ready"), []byte("x"), 0o644)
	if !condaIsReady(prefix) {
		t.Fatal("ambiente conda di DataPipe non riconosciuto")
	}
}
