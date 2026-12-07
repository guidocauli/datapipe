// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export Nextflow nello stile di nf-core: un modulo per nodo in
// modules/local/<nodo>/main.nf, gli script dei passi in bin/ (Nextflow li
// mette nel PATH dei task e li carica anche per gli esecutori cloud), i
// parametri in nextflow.config e nextflow_schema.json. I dati passano tra i
// processi come file: ogni processo riceve i file dei nodi a monte, che
// Nextflow copia o collega nella cartella del task, e produce i propri
// (<nodo>.*), quindi non serve una cartella di lavoro condivisa e il resume
// di Nextflow (-resume) vale per ogni nodo. La sintassi è quella stretta
// (strict syntax), senza record né tipi, per restare compatibile con
// Nextflow 24.04 e successivi.

package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// NextflowMinVersion è la versione minima di Nextflow richiesta dall'export.
const NextflowMinVersion = "24.04.0"

var nfParamRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// nfReserved sono i parametri dell'export, che le variabili non possono
// ridefinire.
var nfReserved = map[string]bool{"dir": true, "outdir": true, "publish_all": true}

func stepPath(format, id string) string {
	if format == FormatNextflow {
		return "bin/" + nfScript(id)
	}
	return "steps/" + id + ".sh"
}

func nfScript(id string) string { return "pns_" + sanitize(id) + ".sh" }
func nfModule(id string) string { return "modules/local/" + strings.ToLower(sanitize(id)) + "/main.nf" }

// nfVars sono le variabili della pipeline esportate come parametri: non
// segrete, con un nome valido per Nextflow e per bash.
func nfVars(p *Pipeline) []Var {
	var vs []Var
	for _, v := range p.Vars {
		if v.Secret || !nfParamRe.MatchString(v.Name) || nfReserved[v.Name] {
			continue
		}
		vs = append(vs, v)
	}
	return vs
}

func nextflowFiles(files map[string]string, header, name string, ids []string, parents map[string][]string, p *Pipeline) {
	// risultati copiati in outdir: i nodi finali e quelli che alimentano un Output
	sinks := map[string]bool{}
	for _, id := range Sinks(p) {
		sinks[id] = true
	}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		if n := p.NodeByID(tn); n != nil && n.Type == TypeOutput {
			sinks[fn] = true
		}
	}
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("#!/usr/bin/env nextflow\n// %s\n// Pipeline: %s\n%s\n", header, name, i18n.T("exp.nf.main_comment"))
	for _, id := range ids {
		w("include { %s } from './%s'\n", nfName(id), strings.TrimSuffix(nfModule(id), "/main.nf"))
	}
	w("\nworkflow {\n")
	for _, id := range ids {
		ps := nfInputs(files[stepPath(FormatNextflow, id)], id, ids, parents[id])
		switch len(ps) {
		case 0:
			w("    %s([])\n", nfName(id))
		case 1:
			w("    %s(%s.out.files.collect())\n", nfName(id), nfName(ps[0]))
		default:
			var ch []string
			for _, up := range ps[1:] {
				ch = append(ch, nfName(up)+".out.files")
			}
			w("    %s(%s.out.files.mix(%s).collect())\n", nfName(id), nfName(ps[0]), strings.Join(ch, ", "))
		}
	}
	w("}\n")
	files["main.nf"] = sb.String()
	for _, id := range ids {
		files[nfModule(id)] = nfProcess(header, p, p.NodeByID(id), sinks[id])
	}
	files["nextflow.config"] = nfConfig(header, name, p)
	files["nextflow_schema.json"] = nfSchema(name, p)
}

// nfInputs sono i nodi di cui il passo id legge i file: i nodi a monte e
// quelli più indietro i cui dati arrivano attraverso una Condizione, che
// instrada i dati senza copiarli.
func nfInputs(step, id string, ids, parents []string) []string {
	var out []string
	for _, x := range ids {
		if x == id {
			continue
		}
		if contains(parents, x) || strings.Contains(step, "$T/"+x+".") {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func nfProcess(header string, p *Pipeline, n *Node, sink bool) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	id := n.ID
	w("// %s\n// %s\n", header, fmt.Sprintf(i18n.T("exp.nf.module_comment"), id, n.Type))
	w("process %s {\n", nfName(id))
	w("    tag %s\n", groovyStr(n.Name()))
	if n.Local {
		w("    executor 'local'\n")
	}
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
	if sink {
		w("    publishDir params.outdir, mode: 'copy'\n")
	} else {
		w("    publishDir params.outdir, mode: 'copy', enabled: params.publish_all\n")
	}
	w("\n    input:\n    path upstream\n\n    output:\n    path '%s.*', emit: files\n\n", id)
	att := ""
	if n.Retries > 0 {
		att = "PNS_ATTEMPT=${task.attempt} "
	}
	w("    script:\n    \"\"\"\n    %sPNS_WORK=\"\\$PWD\" PNS_DIR='${params.dir}' %s\n    \"\"\"\n}\n", att, nfScript(id))
	return sb.String()
}

// nfValue è il valore di default di un parametro nel file di configurazione.
func nfValue(v Var) string {
	switch v.Type {
	case "int":
		if _, err := strconv.ParseInt(v.Value, 10, 64); err == nil {
			return v.Value
		}
	case "float":
		if f, err := strconv.ParseFloat(v.Value, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
			return v.Value
		}
	case "bool":
		if b, err := strconv.ParseBool(v.Value); err == nil {
			return strconv.FormatBool(b)
		}
	}
	return groovyStr(v.Value)
}

func nfConfig(header, name string, p *Pipeline) string {
	var sb strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&sb, f, a...) }
	w("// %s\n%s\n", header, i18n.T("exp.nf.config_comment"))
	w("manifest {\n    name = %s\n    mainScript = 'main.nf'\n    nextflowVersion = '>=%s'\n}\n\n", groovyStr(name), NextflowMinVersion)
	w("params {\n    dir = %s\n    outdir = 'results'\n    publish_all = false\n", groovyStr(p.Dir))
	vs := nfVars(p)
	for _, v := range vs {
		w("    %s = %s\n", v.Name, nfValue(v))
	}
	w("}\n\n")
	if len(vs) > 0 {
		w("env {\n")
		for _, v := range vs {
			w("    %s = \"${params.%s}\"\n", v.Name, v.Name)
		}
		w("}\n\n")
	}
	w("process.shell = ['/bin/bash', '-u']\n\n")
	w(`profiles {
    standard { process.executor = 'local' }
    slurm    { process.executor = 'slurm' }
    htcondor { process.executor = 'condor' }
}
`)
	return sb.String()
}

// nfSchema è nextflow_schema.json (JSON Schema 2020-12, come nf-core):
// i parametri dell'export e le variabili della pipeline, con tipo, limiti,
// scelte e descrizione.
func nfSchema(name string, p *Pipeline) string {
	prop := func(typ, desc string, def interface{}) map[string]interface{} {
		m := map[string]interface{}{"type": typ}
		if desc != "" {
			m["description"] = desc
		}
		if def != nil {
			m["default"] = def
		}
		return m
	}
	io := map[string]interface{}{
		"dir":         prop("string", i18n.T("exp.nf.param_dir"), p.Dir),
		"outdir":      prop("string", i18n.T("exp.nf.param_outdir"), "results"),
		"publish_all": prop("boolean", i18n.T("exp.nf.param_publish_all"), false),
	}
	io["dir"].(map[string]interface{})["format"] = "directory-path"
	io["outdir"].(map[string]interface{})["format"] = "directory-path"
	defs := map[string]interface{}{
		"input_output_options": map[string]interface{}{
			"title": i18n.T("exp.nf.group_io"), "type": "object", "properties": io,
		},
	}
	allOf := []interface{}{map[string]interface{}{"$ref": "#/$defs/input_output_options"}}
	if vs := nfVars(p); len(vs) > 0 {
		props := map[string]interface{}{}
		var req []string
		for _, v := range vs {
			var m map[string]interface{}
			switch v.Type {
			case "int":
				n, err := strconv.ParseInt(v.Value, 10, 64)
				m = prop("integer", v.Desc, nil)
				if err == nil {
					m["default"] = n
				}
			case "float":
				f, err := strconv.ParseFloat(v.Value, 64)
				m = prop("number", v.Desc, nil)
				if err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
					m["default"] = f
				}
			case "bool":
				b, err := strconv.ParseBool(v.Value)
				m = prop("boolean", v.Desc, nil)
				if err == nil {
					m["default"] = b
				}
			default:
				m = prop("string", v.Desc, v.Value)
				switch v.Type {
				case "choice":
					if len(v.Choices) > 0 {
						m["enum"] = v.Choices
					}
				case "file":
					m["format"] = "file-path"
				case "dir":
					m["format"] = "directory-path"
				}
			}
			if v.Type == "int" || v.Type == "float" {
				if v.Min != nil {
					m["minimum"] = *v.Min
				}
				if v.Max != nil {
					m["maximum"] = *v.Max
				}
			}
			props[v.Name] = m
			if v.Required {
				req = append(req, v.Name)
			}
		}
		g := map[string]interface{}{"title": i18n.T("exp.nf.group_vars"), "type": "object", "properties": props}
		if len(req) > 0 {
			sort.Strings(req)
			g["required"] = req
		}
		defs["pipeline_parameters"] = g
		allOf = append(allOf, map[string]interface{}{"$ref": "#/$defs/pipeline_parameters"})
	}
	schema := map[string]interface{}{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"$id":         "urn:pipenode:" + sanitizeToolID(name),
		"title":       name,
		"description": fmt.Sprintf(i18n.T("exp.nf.schema_desc"), name),
		"type":        "object",
		"$defs":       defs,
		"allOf":       allOf,
	}
	b, _ := json.MarshalIndent(schema, "", "  ")
	return string(b) + "\n"
}
