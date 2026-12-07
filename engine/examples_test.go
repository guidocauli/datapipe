// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func copyDir(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(src, e.Name()))
		os.WriteFile(filepath.Join(dst, e.Name()), b, 0o644)
	}
	return dst
}

// Gli esempi inglesi danno gli stessi risultati di quelli italiani.
func TestExamplesBothLanguages(t *testing.T) {
	it, en := copyDir(t, "../examples/it"), copyDir(t, "../examples/en")
	pairs := []struct{ it, en, node string }{
		{"accessi-falliti.pipe.yaml", "failed-logins.pipe.yaml", "n4"},
		{"confronto-config.pipe.yaml", "compare-configs.pipe.yaml", "d"},
		{"riepilogo-log.pipe.yaml", "log-summary.pipe.yaml", "top"},
		{"estrai-ip.pipe.yaml", "extract-ips.pipe.yaml", "ip"},
	}
	for _, pr := range pairs {
		var got [2]string
		for i, f := range []string{filepath.Join(it, pr.it), filepath.Join(en, pr.en)} {
			p, err := Load(f)
			if err != nil {
				t.Fatal(err)
			}
			outs := run(t, p, Options{Mode: ModeFull})
			oc := outs[pr.node]
			if oc == nil || oc.Result.Status != StOK {
				t.Fatalf("%s: nodo %s: %+v", f, pr.node, oc)
			}
			b, _ := oc.Outputs["out"].Bytes()
			got[i] = string(b)
		}
		if got[0] != got[1] || got[0] == "" {
			t.Errorf("%s / %s: risultati diversi\n%q\n%q", pr.it, pr.en, got[0], got[1])
		}
	}
}
