// DataPipe — Guido Cauli <guido.cauli@gmail.com>
// Test degli export Nextflow e CWL: struttura sempre, esecuzione reale
// con nextflow/cwltool solo se richiesta (DATAPIPE_TEST_NEXTFLOW, DATAPIPE_TEST_CWL).

package engine

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func examplesEN(t *testing.T) (string, []string) {
	t.Helper()
	src := filepath.Join("..", "examples", "en")
	dir := t.TempDir()
	ents, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	var pipes []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(src, e.Name()))
		os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644)
		if strings.HasSuffix(e.Name(), ".pipe.yaml") {
			pipes = append(pipes, e.Name())
		}
	}
	return dir, pipes
}

func TestExportNextflow(t *testing.T) {
	dir, pipes := examplesEN(t)
	for _, name := range pipes {
		p, err := Load(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files, err := ExportFiles(p, "t", FormatNextflow)
		if err != nil {
			t.Fatal(err)
		}
		nf, cfg := files["main.nf"], files["nextflow.config"]
		if !strings.Contains(nf, "nextflow.enable.dsl=2") && !strings.Contains(nf, "nextflow.enable.dsl = 2") {
			t.Errorf("%s: DSL2 mancante\n%s", name, nf)
		}
		for _, prof := range []string{"standard", "slurm", "htcondor"} {
			if !strings.Contains(cfg, prof) {
				t.Errorf("%s: profilo %s mancante", name, prof)
			}
		}
		order, _ := p.Validate()
		for _, n := range order {
			if _, ok := files["steps/"+n.ID+".sh"]; !ok {
				t.Errorf("%s: steps/%s.sh mancante", name, n.ID)
			}
			if !strings.Contains(nf, "steps/"+n.ID+".sh") {
				t.Errorf("%s: il processo del nodo %s non esegue il suo passo", name, n.ID)
			}
		}
		if os.Getenv("DATAPIPE_TEST_NEXTFLOW") == "" {
			continue
		}
		if _, err := exec.LookPath("nextflow"); err != nil {
			t.Skip("nextflow non disponibile")
		}
		withDataPipeBinary(t)
		outs := run(t, p, Options{Mode: ModeFull, RunEffects: true})
		out := t.TempDir()
		if err := WriteSteps(files, out); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("nextflow", "-q", "run", "main.nf")
		cmd.Dir = out
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: nextflow: %v\n%s", name, err, b)
		}
		compareWork(t, name, p, outs, filepath.Join(out, "work-datapipe"))
	}
}

func compareWork(t *testing.T, name string, p *Pipeline, outs map[string]*Outcome, work string) {
	t.Helper()
	order, _ := p.Validate()
	for _, n := range order {
		oc := outs[n.ID]
		if oc == nil || oc.Outputs == nil || oc.Outputs["out"] == nil || n.Type == TypeCondition {
			continue
		}
		got, _ := os.ReadFile(filepath.Join(work, n.ID+".out"))
		if string(got) != string(oc.Outputs["out"].Data) {
			t.Errorf("%s nodo %s: %q, motore %q", name, n.ID, got, oc.Outputs["out"].Data)
		}
	}
}

// withDataPipeBinary compila datapipe e lo mette nel PATH: i passi dei nodi
// "for each" e delle sotto-pipeline lo richiamano.
var dpBin string

func withDataPipeBinary(t *testing.T) {
	t.Helper()
	if dpBin == "" {
		d, err := os.MkdirTemp("", "dpbin")
		if err != nil {
			t.Fatal(err)
		}
		if b, err := exec.Command("go", "build", "-o", filepath.Join(d, "datapipe"), "..").CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, b)
		}
		dpBin = d
	}
	t.Setenv("PATH", dpBin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestExportCWL(t *testing.T) {
	dir, pipes := examplesEN(t)
	for _, name := range pipes {
		p, err := Load(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files, err := ExportFiles(p, "t", FormatCWL)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Version string                   `yaml:"cwlVersion"`
			Graph   []map[string]interface{} `yaml:"$graph"`
		}
		if err := yaml.Unmarshal([]byte(files["workflow.cwl"]), &doc); err != nil {
			t.Fatalf("%s: workflow.cwl non è YAML valido: %v", name, err)
		}
		if doc.Version != "v1.2" {
			t.Errorf("%s: cwlVersion %q", name, doc.Version)
		}
		var main map[string]interface{}
		ids := map[string]bool{}
		for _, g := range doc.Graph {
			id, _ := g["id"].(string)
			if ids[id] {
				t.Errorf("%s: id duplicato %s nel $graph", name, id)
			}
			ids[id] = true
			if id == "main" || id == "#main" {
				main = g
			}
		}
		if main == nil || main["class"] != "Workflow" {
			t.Fatalf("%s: workflow main mancante", name)
		}
		if len(main["outputs"].(map[string]interface{})) == 0 {
			t.Errorf("%s: nessuna uscita del workflow", name)
		}
		var job map[string]interface{}
		if err := yaml.Unmarshal([]byte(files["inputs.yml"]), &job); err != nil {
			t.Errorf("%s: inputs.yml: %v", name, err)
		}
		if os.Getenv("DATAPIPE_TEST_CWL") == "" {
			continue
		}
		if _, err := exec.LookPath("cwltool"); err != nil {
			t.Skip("cwltool non disponibile")
		}
		outs := run(t, p, Options{Mode: ModeFull})
		wd := t.TempDir()
		for k, v := range files {
			os.WriteFile(filepath.Join(wd, k), []byte(v), 0o644)
		}
		cmd := exec.Command("cwltool", "--quiet", "--outdir", filepath.Join(wd, "out"), "workflow.cwl", "inputs.yml")
		cmd.Dir = wd
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: cwltool: %v\n%s", name, err, b)
		}
		var res map[string]struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(b, &res); err != nil {
			t.Fatalf("%s: uscita di cwltool: %v\n%s", name, err, b)
		}
		checked := 0
		for _, n := range p.Nodes {
			r, ok := res[cwlID(n.ID)]
			if !ok || r.Path == "" {
				continue
			}
			got, _ := os.ReadFile(r.Path)
			var want []byte
			if n.Type == TypeOutput {
				// il nodo Output salva il dato che riceve
				for _, e := range p.Edges {
					if strings.HasPrefix(e.To, n.ID+".") {
						src := strings.SplitN(e.From, ".", 2)
						want = outs[src[0]].Outputs[src[1]].Data
					}
				}
			} else if oc := outs[n.ID]; oc != nil && oc.Outputs["out"] != nil {
				want = oc.Outputs["out"].Data
			}
			if string(got) != string(want) {
				t.Errorf("%s: uscita %s: %q, motore %q", name, n.ID, got, want)
			}
			checked++
		}
		if checked == 0 {
			t.Errorf("%s: nessuna uscita confrontata: %s", name, b)
		}
	}
}
