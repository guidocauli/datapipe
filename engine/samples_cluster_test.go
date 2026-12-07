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

// Sul cluster un lotto è un solo job: 5 elementi con lotti da 2 = 3 job.
func TestForEachBatchCluster(t *testing.T) {
	fake := fakeCluster(t)
	p := sheetPipe(SplitSamplesheet, &Node{Program: "sh", Args: []string{"-c", `echo "$0/$1:$(cat)"; [ "$0" != C ] || exit 4`, "{item}", "{col:n}"}, Batch: 2, Workers: 3},
		"id,n\nA,1\nB,2\nC,3\nD,4\nE,5\n")
	p.Dir = t.TempDir()
	p.Settings = &Settings{Cluster: ClusterSlurm}
	p.Nodes[0].Local = true
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull}, nil)
	if err != nil {
		t.Fatal(err)
	}
	oc := outs["each"]
	if oc.Result.Status != StError || !strings.Contains(oc.Result.Message, "1/5") && !strings.Contains(oc.Result.Message, "C") {
		t.Errorf("elemento C non riuscito non segnalato: %s %q", oc.Result.Status, oc.Result.Message)
	}
	args, _ := filepath.Glob(filepath.Join(fake, "*.args"))
	if len(args) != 3 {
		t.Errorf("job sottomessi: %d, attesi 3", len(args))
	}
	// senza errori l'output è quello degli elementi, in ordine
	p.Nodes[1].Args = []string{"-c", `echo "$0/$1:$(cat)"`, "{item}", "{col:n}"}
	outs, err = Run(context.Background(), p, Options{Mode: ModeFull}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "A/1:A,1\nB/2:B,2\nC/3:C,3\nD/4:D,4\nE/5:E,5\n"
	if got := data(outs["each"], "out"); got != want {
		t.Errorf("%q, atteso %q (%s)", got, want, outs["each"].Result.Message)
	}
	os.RemoveAll(fake)
}
