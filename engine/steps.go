// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export a passi: uno script per nodo, orchestrati da Makefile, Snakemake o HTCondor DAGMan.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Formati di export a passi.
const (
	FormatMake      = "makefile"
	FormatSnakemake = "snakemake"
	FormatDAGMan    = "dagman"
	FormatNextflow  = "nextflow"
)

// ExportSteps genera i file di un export a passi: percorso relativo -> contenuto.
// Ogni nodo diventa steps/<id>.sh; lo stato tra i passi (dati, porte attive,
// exit code) sta nella cartella work/.
func ExportSteps(p *Pipeline, version, format string) (map[string]string, error) {
	_, blocks, err := exportBashPlan(p, version)
	if err != nil {
		return nil, err
	}
	switch format {
	case FormatMake, FormatSnakemake, FormatDAGMan, FormatNextflow:
	default:
		return nil, fmt.Errorf(i18n.T("eng.err.unknown_format"), format)
	}
	files := map[string]string{}
	parents := map[string][]string{}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		if !contains(parents[tn], fn) {
			parents[tn] = append(parents[tn], fn)
		}
	}
	for _, b := range blocks {
		sort.Strings(parents[b.node.ID])
		files["steps/"+b.node.ID+".sh"] = stepScript(p, version, b, parents[b.node.ID])
	}
	var ids []string
	for _, b := range blocks {
		ids = append(ids, b.node.ID)
	}
	header := fmt.Sprintf("PipeNode Studio %s — Guido Cauli <guido.cauli@gmail.com>", version)
	name := p.Name
	if name == "" {
		name = "pipeline"
	}
	switch format {
	case FormatMake:
		files["Makefile"] = makefile(header, name, ids, parents, Sinks(p), p)
	case FormatSnakemake:
		files["Snakefile"] = snakefile(header, name, ids, parents, p)
	case FormatNextflow:
		files["main.nf"] = nextflow(header, name, ids, parents, p)
		files["nextflow.config"] = nextflowConfig(header)
	case FormatDAGMan:
		dag, subs := dagman(header, name, ids, parents, p)
		files["pipeline.dag"] = dag
		for id, s := range subs {
			files["jobs/"+id+".sub"] = s
		}
	}
	files["README.txt"] = stepsReadme(header, name, format)
	return files, nil
}

func stepScript(p *Pipeline, version string, b nodeBlock, parents []string) string {
	n := b.node
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("#!/usr/bin/env bash\n")
	w("# PipeNode Studio %s — Guido Cauli <guido.cauli@gmail.com>\n", version)
	w(i18n.T("exp.step_header"), n.ID, n.Type, p.Name)
	w("set -u\n")
	w("HERE=$(cd \"$(dirname \"$0\")/..\" && pwd)\n")
	w("T=${PNS_WORK:-$HERE/work}\nmkdir -p \"$T\" || exit 1\n")
	w("DIR=${PNS_DIR:-%s}\ncd \"$DIR\" || exit 1\n", shq(p.Dir))
	for _, v := range p.Vars {
		if v.Secret {
			w(i18n.T("exp.secret_var"), bashVar(v.Name), v.Name, v.Name)
			continue
		}
		w("%s=${%s:-%s}\n", bashVar(v.Name), v.Name, shq(v.Value))
	}
	w("%s", i18n.T("exp.fail_func"))
	if n.Conda != "" {
		w("%s", condaBashFunc)
	}
	w("%s", i18n.T("exp.upstream_state"))
	for _, up := range parents {
		un := p.NodeByID(up)
		for _, port := range un.OutPorts() {
			pv := portVar(up, port)
			w("%s=0; [ -e \"$T/%s.%s.on\" ] && %s=1\n", pv, up, port, pv)
		}
		w("RC_%s=$(cat \"$T/%s.rc\" 2>/dev/null || echo 0)\n", sanitize(up), up)
	}
	for _, port := range n.OutPorts() {
		w("%s=0\n", portVar(n.ID, port))
	}
	w("RC_%s=0\n\n", sanitize(n.ID))
	sb.WriteString(b.code)
	w("%s", i18n.T("exp.node_state"))
	for _, port := range n.OutPorts() {
		w("if [ \"$%s\" = 1 ]; then touch \"$T/%s.%s.on\"; else rm -f \"$T/%s.%s.on\"; fi\n", portVar(n.ID, port), n.ID, port, n.ID, port)
	}
	w("echo \"$RC_%s\" > \"$T/%s.rc\"\n", sanitize(n.ID), n.ID)
	w("exit 0\n")
	return sb.String()
}

func makefile(header, name string, ids []string, parents map[string][]string, sinks []string, p *Pipeline) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w(i18n.T("exp.make_header"), header, name)
	w("W := work\n\n")
	var all []string
	for _, id := range ids {
		used := false
		for _, e := range p.Edges {
			if fn, _ := splitRef(e.From); fn == id {
				used = true
			}
		}
		if !used {
			all = append(all, "$(W)/"+id+".done")
		}
	}
	w(".PHONY: all clean\nall: %s\n\n", strings.Join(all, " "))
	for _, id := range ids {
		var deps []string
		for _, up := range parents[id] {
			deps = append(deps, "$(W)/"+up+".done")
		}
		w("$(W)/%s.done: steps/%s.sh %s\n", id, id, strings.Join(deps, " "))
		w("\t@mkdir -p $(W)\n\t@echo '== %s'\n\t@bash steps/%s.sh\n\t@touch $@\n\n", id, id)
	}
	w("clean:\n\trm -rf $(W)\n")
	return sb.String()
}

func snakefile(header, name string, ids []string, parents map[string][]string, p *Pipeline) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("# %s\n# Pipeline: %s\n# snakemake --cores 4\n\n", header, name)
	var all []string
	for _, id := range ids {
		used := false
		for _, e := range p.Edges {
			if fn, _ := splitRef(e.From); fn == id {
				used = true
			}
		}
		if !used {
			all = append(all, fmt.Sprintf("%q", "work/"+id+".done"))
		}
	}
	w("rule all:\n    input:\n        %s\n\n", strings.Join(all, ",\n        "))
	for _, id := range ids {
		w("rule %s:\n", ruleName(id))
		w("    input:\n        %q", "steps/"+id+".sh")
		for _, up := range parents[id] {
			w(",\n        %q", "work/"+up+".done")
		}
		w("\n    output:\n        touch(%q)\n", "work/"+id+".done")
		if c := cpusOf(p, id); c > 1 {
			w("    threads: %d\n", c)
		}
		if m := memOf(p, id); m > 0 {
			w("    resources:\n        mem_mb=%d\n", m)
		}
		w("    shell:\n        %q\n\n", "bash steps/"+id+".sh")
	}
	return sb.String()
}

func ruleName(id string) string {
	r := sanitize(id)
	if r == "" || (r[0] >= '0' && r[0] <= '9') {
		r = "n_" + r
	}
	if r == "all" {
		r = "n_all"
	}
	return r
}

// memOf è il limite di memoria del nodo in MB (0 = nessuno).
func memOf(p *Pipeline, id string) int {
	if n := p.NodeByID(id); n != nil && n.MemLimit > 0 {
		return n.MemLimit
	}
	return 0
}

// condorMemory è la memoria richiesta a HTCondor: il limite del nodo o 1 GB.
func condorMemory(p *Pipeline, id string) string {
	if m := memOf(p, id); m > 0 {
		return fmt.Sprintf("%dMB", m)
	}
	return "1GB"
}

func cpusOf(p *Pipeline, id string) int {
	if n := p.NodeByID(id); n != nil && n.CPUs > 1 {
		return n.CPUs
	}
	return 1
}

func dagman(header, name string, ids []string, parents map[string][]string, p *Pipeline) (string, map[string]string) {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w(i18n.T("exp.dag_header"), header, name)
	subs := map[string]string{}
	for _, id := range ids {
		job := sanitize(id)
		w("JOB %s jobs/%s.sub\n", job, id)
		subs[id] = fmt.Sprintf(`# %s
universe                = vanilla
executable              = /bin/bash
arguments               = steps/%s.sh
initialdir              = $ENV(PWD)
getenv                  = true
should_transfer_files   = NO
output                  = logs/%s.out
error                   = logs/%s.err
log                     = logs/pipeline.log
request_cpus            = %d
request_memory          = %s
queue
`, header, id, id, id, cpusOf(p, id), condorMemory(p, id))
	}
	w("\n")
	for _, id := range ids {
		for _, up := range parents[id] {
			w("PARENT %s CHILD %s\n", sanitize(up), sanitize(id))
		}
	}
	return sb.String(), subs
}

func stepsReadme(header, name, format string) string {
	run := map[string]string{
		FormatMake:      "make -j4",
		FormatSnakemake: "snakemake --cores 4",
		FormatDAGMan:    "mkdir -p logs && condor_submit_dag pipeline.dag",
		FormatNextflow:  "nextflow run main.nf   (-profile slurm | -profile htcondor)",
	}[format]
	return fmt.Sprintf(i18n.T("exp.readme"), header, name, run)
}

// WriteSteps scrive i file di un export a passi nella cartella dir.
func WriteSteps(files map[string]string, dir string) error {
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(rel, ".sh") {
			mode = 0o755
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			return err
		}
	}
	return os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
}

// nextflow genera main.nf (DSL2): un processo per nodo che esegue il suo passo;
// le dipendenze passano come valori, i dati restano nella cartella di lavoro
// condivisa (params.work), come per make, Snakemake e DAGMan.
func nextflow(header, name string, ids []string, parents map[string][]string, p *Pipeline) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("// %s\n// Pipeline: %s\n// nextflow run main.nf\n\nnextflow.enable.dsl = 2\n\n", header, name)
	w("params.work = \"${launchDir}/work-pipenode\"\n\n")
	for _, id := range ids {
		n := p.NodeByID(id)
		w("process %s {\n", nfName(id))
		w("    tag %s\n", groovyStr(n.Name()))
		if c := cpusOf(p, id); c > 1 {
			w("    cpus %d\n", c)
		}
		if m := memOf(p, id); m > 0 {
			w("    memory '%d MB'\n", m)
		}
		if n.Local {
			w("    executor 'local'\n")
		}
		w("    input:\n        val ready\n    output:\n        val %s\n", groovyStr(id))
		w("    script:\n    \"\"\"\n    mkdir -p ${params.work}\n    PNS_WORK=${params.work} bash ${projectDir}/steps/%s.sh\n    \"\"\"\n}\n\n", id)
	}
	w("workflow {\n    start = Channel.value('start')\n")
	for _, id := range ids {
		ps := parents[id]
		switch len(ps) {
		case 0:
			w("    %s = %s(start)\n", nfVar(id), nfName(id))
		case 1:
			w("    %s = %s(%s)\n", nfVar(id), nfName(id), nfVar(ps[0]))
		default:
			var ch []string
			for _, up := range ps {
				ch = append(ch, nfVar(up))
			}
			w("    %s = %s(%s.mix(%s).collect())\n", nfVar(id), nfName(id), ch[0], strings.Join(ch[1:], ", "))
		}
	}
	w("}\n")
	return sb.String()
}

func nextflowConfig(header string) string {
	return fmt.Sprintf(`// %s
// Profili / profiles: nextflow run main.nf -profile slurm (o htcondor)
process.shell = ['/bin/bash', '-u']
profiles {
    standard { process.executor = 'local' }
    slurm    { process.executor = 'slurm' }
    htcondor { process.executor = 'condor' }
}
`, header)
}

func nfName(id string) string { return "N_" + sanitize(id) }
func nfVar(id string) string  { return "n_" + sanitize(id) }

func groovyStr(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`, "$", `\$`).Replace(s) + "'"
}
