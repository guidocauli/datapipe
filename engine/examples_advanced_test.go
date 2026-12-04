// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// copyTree copia ricorsivamente una cartella (esempi con data/ e scripts/ accanto).
func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			if d.Name() == ".datapipe" || d.Name() == "results" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

type exampleIndex map[string][]struct {
	It, En string
	Final  *string
}

// runExampleGroup esegue gli esempi di un gruppo nelle due lingue: tutti i nodi
// devono riuscire, le porte logiche (che non contengono testi tradotti) devono
// dare gli stessi dati e il rapporto finale lo stesso numero di righe.
func runExampleGroup(t *testing.T, group string, vars map[string]string) {
	b, err := os.ReadFile("../examples/index.json")
	if err != nil {
		t.Fatal(err)
	}
	var idx exampleIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		t.Fatal(err)
	}
	root := copyTree(t, filepath.Join("../examples", group))
	for _, ex := range idx[group] {
		t.Run(ex.En, func(t *testing.T) {
			var logic [2]map[string]string
			var final [2]int
			for i, f := range []string{filepath.Join(root, "it", ex.It), filepath.Join(root, "en", ex.En)} {
				p, err := Load(f)
				if err != nil {
					t.Fatal(err)
				}
				for k, v := range vars {
					for j := range p.Vars {
						if p.Vars[j].Name == k {
							p.Vars[j].Value = v
						}
					}
				}
				outs := run(t, p, Options{Mode: ModeFull, RunEffects: true})
				logic[i] = map[string]string{}
				for _, n := range p.Nodes {
					oc := outs[n.ID]
					if oc == nil {
						t.Fatalf("%s: nodo %s senza esito", f, n.ID)
					}
					if oc.Result.Status != StOK && oc.Result.Status != StSkipped {
						t.Fatalf("%s: nodo %s: %v %s", f, n.ID, oc.Result.Status, oc.Result.Message)
					}
					if n.Type == TypeLogic {
						logic[i][n.ID] = data(oc, "out")
					}
				}
				if ex.Final != nil {
					s := data(outs[*ex.Final], "out")
					if strings.TrimSpace(s) == "" {
						t.Fatalf("%s: rapporto vuoto", f)
					}
					final[i] = strings.Count(s, "\n")
				}
			}
			for id, v := range logic[0] {
				if logic[1][id] != v {
					t.Errorf("porta %s: risultati diversi tra it ed en\n%q\n%q", id, v, logic[1][id])
				}
			}
			if final[0] != final[1] {
				t.Errorf("rapporto: %d righe in italiano, %d in inglese", final[0], final[1])
			}
		})
	}
}

func TestExamplesAdvanced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("gli esempi usano sh, awk e sed")
	}
	for _, prog := range []string{"awk", "sed", "grep", "python3", "df"} {
		if _, err := exec.LookPath(prog); err != nil {
			t.Skip(prog + " non disponibile")
		}
	}
	runExampleGroup(t, "advanced", nil)
}

// Gli esempi bioinformatici richiedono micromamba e l'ambiente di
// examples/bio/environment.yml (nome in DATAPIPE_BIO_ENV, default datapipe-bio).
func TestExamplesBio(t *testing.T) {
	mm, err := exec.LookPath("micromamba")
	if err != nil {
		t.Skip("micromamba non disponibile")
	}
	env := os.Getenv("DATAPIPE_BIO_ENV")
	if env == "" {
		env = "datapipe-bio"
	}
	for _, tool := range [][]string{{"seqkit", "version"}, {"samtools", "--version"}, {"bcftools", "--version"}, {"python", "-c", "import pandas"}} {
		args := append([]string{"run", "-n", env}, tool...)
		if out, err := exec.Command(mm, args...).CombinedOutput(); err != nil {
			t.Skipf("ambiente %s incompleto (%s): %s", env, tool[0], strings.TrimSpace(string(out)))
		}
	}
	runExampleGroup(t, "bio", map[string]string{"env": env})
}
