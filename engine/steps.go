// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export a passi: uno script per nodo, orchestrati da Makefile, Snakemake o HTCondor DAGMan.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"math"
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
	// make non ripete i passi: i tentativi restano nello script del passo;
	// Snakemake, Nextflow e DAGMan li gestiscono da sé (native).
	_, blocks, err := exportBashPlan(p, version, format != FormatMake)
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
			files["jobs/"+id] = s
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
	w("# %s\n# Pipeline: %s\n# snakemake --cores 4\n\nimport math\n\n", header, name)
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
		n := p.NodeByID(id)
		var res []string
		if n.Retries > 0 {
			if len(n.RetryCodes) > 0 {
				w("%s", i18n.T("exp.snake_retry_codes"))
			}
			w("    retries: %d\n", n.Retries)
		}
		if m := memOf(p, id); m > 0 {
			res = append(res, "mem_mb="+scaledPy(float64(m), n, "round"))
		}
		if n.Timeout > 0 && n.CanRetry() {
			// runtime in minuti, arrotondato per eccesso
			res = append(res, "runtime="+scaledPy(n.Timeout/60, n, "ceil"))
		}
		shell := "bash steps/" + id + ".sh"
		if n.Retries > 0 {
			res = append(res, "attempt=lambda wildcards, attempt: attempt")
			shell = "PNS_ATTEMPT={resources.attempt} " + shell
		}
		if len(res) > 0 {
			w("    resources:\n        %s\n", strings.Join(res, ",\n        "))
		}
		w("    shell:\n        %q\n\n", shell)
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
		n := p.NodeByID(id)
		w("JOB %s jobs/%s.sub\n", job, id)
		mem := condorMemory(p, id)
		env := ""
		if n.Retries > 0 {
			// $(RETRY) vale 0 alla prima esecuzione del nodo
			w("RETRY %s %d", job, n.Retries)
			if len(n.RetryCodes) > 0 {
				w(" UNLESS-EXIT 2\nSCRIPT POST %s jobs/%s.post.sh $RETURN", job, id)
				subs[id+".post.sh"] = dagPostScript(header, n)
			}
			w("\nVARS %s retry=\"$(RETRY)\"\n", job)
			env = "environment             = \"PNS_RETRY=$(retry)\"\n"
			if m := memOf(p, id); m > 0 && n.RetryFactor > 0 && n.RetryFactor != 1 {
				mem = fmt.Sprintf("int(%d * pow(%g, $(retry)))", m, n.RetryFactor)
			}
		}
		subs[id+".sub"] = fmt.Sprintf(`# %s
universe                = vanilla
executable              = /bin/bash
arguments               = steps/%s.sh
initialdir              = $ENV(PWD)
getenv                  = true
%sshould_transfer_files   = NO
output                  = logs/%s.out
error                   = logs/%s.err
log                     = logs/pipeline.log
request_cpus            = %d
request_memory          = %s
queue
`, header, id, env, id, id, cpusOf(p, id), mem)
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
		scaled := n.Retries > 0 && n.RetryFactor > 0 && n.RetryFactor != 1
		if m := memOf(p, id); m > 0 {
			if scaled {
				w("    memory { \"${Math.round(%d * Math.pow(%g, task.attempt - 1))} MB\" }\n", m, n.RetryFactor)
			} else {
				w("    memory '%d MB'\n", m)
			}
		}
		if n.Timeout > 0 && n.CanRetry() {
			if scaled {
				w("    time { \"${(long) Math.ceil(%g * Math.pow(%g, task.attempt - 1))}s\" }\n", n.Timeout, n.RetryFactor)
			} else {
				w("    time '%ds'\n", int(math.Ceil(n.Timeout)))
			}
		}
		if n.Retries > 0 {
			if len(n.RetryCodes) > 0 {
				var cs []string
				for _, c := range n.RetryCodes {
					cs = append(cs, fmt.Sprint(c))
				}
				if n.Timeout > 0 {
					cs = append(cs, "124")
				}
				w("    errorStrategy { task.exitStatus in [%s] ? 'retry' : 'terminate' }\n", strings.Join(cs, ", "))
			} else {
				w("    errorStrategy 'retry'\n")
			}
			w("    maxRetries %d\n", n.Retries)
		}
		if n.Local {
			w("    executor 'local'\n")
		}
		w("    input:\n        val ready\n    output:\n        val %s\n", groovyStr(id))
		att := ""
		if n.Retries > 0 {
			att = "PNS_ATTEMPT=${task.attempt} "
		}
		w("    script:\n    \"\"\"\n    mkdir -p ${params.work}\n    %sPNS_WORK=${params.work} bash ${projectDir}/steps/%s.sh\n    \"\"\"\n}\n\n", att, id)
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

// scaledPy è il valore di una risorsa di Snakemake: costante, o una funzione
// del tentativo se il nodo ha tentativi con fattore di crescita.
func scaledPy(v float64, n *Node, round string) string {
	f := n.RetryFactor
	if n.Retries == 0 || f <= 0 || f == 1 {
		if round == "ceil" {
			return fmt.Sprint(int(math.Ceil(v)))
		}
		return fmt.Sprint(int(math.Round(v)))
	}
	fn := "round"
	if round == "ceil" {
		fn = "math.ceil"
	}
	return fmt.Sprintf("lambda wildcards, attempt: int(%s(%g * %g ** (attempt - 1)))", fn, v, f)
}

// dagPostScript decide l'esito di un nodo con codici che fanno ripetere:
// 0 riuscito, 1 nuovo tentativo, 2 non riuscito (RETRY … UNLESS-EXIT 2).
func dagPostScript(header string, n *Node) string {
	var cs []string
	for _, c := range n.RetryCodes {
		cs = append(cs, fmt.Sprint(c))
	}
	if n.Timeout > 0 {
		cs = append(cs, "124")
	}
	return fmt.Sprintf("#!/bin/sh\n# %s\n%scase \"$1\" in\n  0) exit 0 ;;\n  %s) exit 1 ;;\n  *) exit 2 ;;\nesac\n",
		header, i18n.T("exp.dag_post"), strings.Join(cs, "|"))
}
