// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Emulatore locale dei workflow Galaxy: esegue i passi con gli stessi comandi
// dei tool (bgruening/text_processing 9.11, param_value_from_file, pick_value)
// e i wrapper generati, per confrontare il risultato con quello di PipeNode Studio.
package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// gxVal è un valore nel workflow: dataset (file), lista di dataset, booleano, nullo.
type gxVal struct {
	file  string
	list  []*gxVal
	isB   bool
	b     bool
	null  bool
	isLst bool
}

type gxEmu struct {
	t        *testing.T
	dir      string
	n        int
	wrappers map[string][]byte
}

func (e *gxEmu) tmp() string {
	e.n++
	return filepath.Join(e.dir, fmt.Sprintf("d%03d", e.n))
}

func ymap(n *yaml.Node) [][2]*yaml.Node {
	var out [][2]*yaml.Node
	if n == nil || n.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
	}
	return out
}

func yget(n *yaml.Node, k string) *yaml.Node {
	for _, kv := range ymap(n) {
		if kv[0].Value == k {
			return kv[1]
		}
	}
	return nil
}

func ydecode(n *yaml.Node) any {
	var v any
	if n != nil {
		n.Decode(&v)
	}
	return v
}

// lookup trova una sorgente; "passo/*" vale per tutti gli output di un passo saltato.
func lookup(vals map[string]*gxVal, src string) (*gxVal, bool) {
	if v, ok := vals[src]; ok {
		return v, true
	}
	if i := strings.LastIndex(src, "/"); i > 0 {
		v, ok := vals[src[:i]+"/*"]
		return v, ok
	}
	return nil, false
}

// runWF esegue un (sotto)workflow con gli input dati; restituisce gli output.
func (e *gxEmu) runWF(wf *yaml.Node, inputs map[string]*gxVal) map[string]*gxVal {
	vals := map[string]*gxVal{}
	for k, v := range inputs {
		vals[k] = v
	}
	for _, kv := range ymap(yget(wf, "inputs")) {
		if vals[kv[0].Value] == nil {
			e.t.Fatalf("input %q non fornito", kv[0].Value)
		}
	}
	for _, kv := range ymap(yget(wf, "steps")) {
		label, st := kv[0].Value, kv[1]
		ins := map[string]*gxVal{}
		for _, ikv := range ymap(yget(st, "in")) {
			src := ikv[1].Value
			v, ok := lookup(vals, src)
			if !ok {
				e.t.Fatalf("passo %q: sorgente %q sconosciuta", label, src)
			}
			ins[ikv[0].Value] = v
		}
		outs := e.runStep(label, st, ins)
		for k, v := range outs {
			vals[label+"/"+k] = v
		}
	}
	res := map[string]*gxVal{}
	for _, kv := range ymap(yget(wf, "outputs")) {
		src := yget(kv[1], "outputSource").Value
		v, ok := lookup(vals, src)
		if !ok {
			e.t.Fatalf("output %q: sorgente %q sconosciuta", kv[0].Value, src)
		}
		res[kv[0].Value] = v
	}
	return res
}

func (e *gxEmu) runStep(label string, st *yaml.Node, ins map[string]*gxVal) map[string]*gxVal {
	if w := ins["when"]; w != nil {
		if w.isLst {
			e.t.Fatalf("%s: when su una lista", label)
		}
		if w.null || !w.isB {
			e.t.Fatalf("%s: when non booleano", label)
		}
		delete(ins, "when")
		if !w.b {
			return map[string]*gxVal{"*": {null: true}}
		}
	}
	// mappatura implicita sulle liste (tranne gli input multipli di tp_cat)
	tool := ""
	if n := yget(st, "tool_id"); n != nil {
		tool = shortToolID(n.Value)
	}
	for k, v := range ins {
		if v.isLst && !(tool == "tp_cat" && k == "inputs") {
			merged := map[string]*gxVal{}
			for _, el := range v.list {
				sub := map[string]*gxVal{}
				for k2, v2 := range ins {
					sub[k2] = v2
				}
				sub[k] = el
				for ok, ov := range e.runStep(label, st, sub) {
					if merged[ok] == nil {
						merged[ok] = &gxVal{isLst: true}
					}
					merged[ok].list = append(merged[ok].list, ov)
				}
			}
			return merged
		}
	}
	if run := yget(st, "run"); run != nil {
		return e.runWF(run, ins)
	}
	state, _ := ydecode(yget(st, "state")).(map[string]any)
	file := func(k string) string {
		v := ins[k]
		if v == nil || v.file == "" {
			e.t.Fatalf("%s: input %q mancante", label, k)
		}
		return v.file
	}
	str := func(m map[string]any, k string) string { return fmt.Sprint(m[k]) }
	sh := func(cmd string, outs ...string) map[string]*gxVal {
		c := exec.Command("bash", "-c", cmd)
		c.Dir = e.dir
		b, err := c.CombinedOutput()
		if err != nil {
			e.t.Fatalf("%s: %s\n%v\n%s", label, cmd, err, b)
		}
		r := map[string]*gxVal{}
		for i := 0; i+1 < len(outs); i += 2 {
			r[outs[i]] = &gxVal{file: outs[i+1]}
		}
		return r
	}
	// un input nullo (ramo non attivo) rende nullo il passo
	for k, v := range ins {
		if v.null && tool != "pick_value" {
			_ = k
			return map[string]*gxVal{"*": {null: true}}
		}
	}
	out := e.tmp()
	switch tool {
	case "tp_grep_tool":
		return sh(fmt.Sprintf("grep %s -A %v -B %v --no-group-separator %s %s -- '%s' '%s' > '%s'; [ $? -lt 2 ]",
			str(state, "regex_type"), state["lines_after"], state["lines_before"], str(state, "invert"), str(state, "case_sensitive"),
			str(state, "url_paste"), file("infile"), out), "output", out)
	case "tp_sed_tool":
		script := e.tmp()
		os.WriteFile(script, []byte("\n          "+str(state, "code")+"\n        \n"), 0o644)
		adv, _ := state["adv_opts"].(map[string]any)
		silent := ""
		if adv != nil && str(adv, "adv_opts_selector") == "advanced" {
			silent = str(adv, "silent")
		}
		return sh(fmt.Sprintf("sed --sandbox -r %s -f '%s' '%s' > '%s'", silent, script, file("infile"), out), "output", out)
	case "tp_awk_tool":
		script := e.tmp()
		os.WriteFile(script, []byte(str(state, "code")), 0o644)
		return sh(fmt.Sprintf("env -i $(which gawk) --sandbox -v FS='\t' -v OFS='\t' --re-interval -f '%s' '%s' > '%s'", script, file("infile"), out), "outfile", out)
	case "tp_head_tool":
		return sh(fmt.Sprintf("head --lines %s%v '%s' > '%s'", str(state, "complement"), state["count"], file("infile"), out), "outfile", out)
	case "tp_tail_tool":
		return sh(fmt.Sprintf("tail --lines %s%v '%s' > '%s'", str(state, "complement"), state["num_lines"], file("infile"), out), "outfile", out)
	case "tp_tac":
		return sh(fmt.Sprintf("tac '%s' > '%s'", file("infile"), out), "outfile", out)
	case "tp_cat":
		var files []string
		add := func(v *gxVal) {
			if v.isLst {
				for _, el := range v.list {
					files = append(files, el.file)
				}
			} else {
				files = append(files, v.file)
			}
		}
		add(ins["inputs"])
		for i := 0; ins[fmt.Sprintf("queries_%d|inputs2", i)] != nil; i++ {
			add(ins[fmt.Sprintf("queries_%d|inputs2", i)])
		}
		cmd := ": > '" + out + "'"
		for _, f := range files {
			cmd += fmt.Sprintf(" && cat '%s' >> '%s'", f, out)
		}
		return sh(cmd, "out_file1", out)
	case "param_value_from_file":
		b, _ := os.ReadFile(file("input1"))
		s := strings.TrimSpace(string(b))
		if s != "true" && s != "false" {
			e.t.Fatalf("%s: booleano non valido %q", label, s)
		}
		return map[string]*gxVal{"boolean_param": {isB: true, b: s == "true"}}
	case "pick_value":
		for i := 0; ; i++ {
			v, ok := ins[fmt.Sprintf("style_cond|type_cond|pick_from_%d|value", i)]
			if !ok {
				e.t.Fatalf("%s: nessun valore", label)
			}
			if !v.null {
				return map[string]*gxVal{"data_param": v}
			}
		}
	}
	// wrapper generato
	x, ok := e.wrappers[tool+".xml"]
	if !ok {
		e.t.Fatalf("%s: tool %q non emulato", label, tool)
	}
	return e.runWrapper(label, string(x), ins)
}

var (
	cdataCmd  = regexp.MustCompile(`(?s)<command[^>]*><!\[CDATA\[(.*?)\]\]></command>`)
	cdataConf = regexp.MustCompile(`(?s)<configfile name="script"><!\[CDATA\[#raw\n(.*?)#end raw\]\]></configfile>`)
	cheetahV  = regexp.MustCompile(`\$(in[0-9]*|out|exit_code|script|a|b)\b`)
)

func (e *gxEmu) runWrapper(label, x string, ins map[string]*gxVal) map[string]*gxVal {
	m := cdataCmd.FindStringSubmatch(x)
	if m == nil {
		e.t.Fatalf("%s: comando del wrapper non trovato", label)
	}
	out, rc := e.tmp(), e.tmp()
	vars := map[string]string{"out": out, "exit_code": rc}
	for k, v := range ins {
		vars[k] = v.file
	}
	if c := cdataConf.FindStringSubmatch(x); c != nil {
		s := e.tmp()
		os.WriteFile(s, []byte(strings.ReplaceAll(c[1], "]]]]><![CDATA[>", "]]>")), 0o644)
		vars["script"] = s
	}
	cmd := cheetahV.ReplaceAllStringFunc(m[1], func(s string) string {
		v, ok := vars[s[1:]]
		if !ok {
			e.t.Fatalf("%s: variabile %s senza valore", label, s)
		}
		return v
	})
	// Cheetah: \$ -> $, \# -> #, \\ -> \
	cmd = strings.NewReplacer(`\\`, `\`, `\$`, `$`, `\#`, `#`).Replace(cmd)
	c := exec.Command("bash", "-c", cmd)
	c.Dir = e.dir
	if b, err := c.CombinedOutput(); err != nil {
		e.t.Fatalf("%s: wrapper fallito: %v\n%s\n%s", label, err, cmd, b)
	}
	return map[string]*gxVal{"out": {file: out}, "exit_code": {file: rc}}
}

// emulateGalaxy esporta la pipeline, la esegue nell'emulatore e restituisce
// gli output del workflow (contenuto, o "<null>").
func emulateGalaxy(t *testing.T, p *Pipeline, opt GalaxyOptions) (map[string]string, *GalaxyExport) {
	t.Helper()
	ex, err := ExportGalaxy(p, opt)
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(ex.Workflow, &doc); err != nil {
		t.Fatal(err)
	}
	wf := doc.Content[0]
	e := &gxEmu{t: t, dir: t.TempDir(), wrappers: ex.Wrappers}
	// input: i dati dei nodi Input, le collection dai glob
	inputs := map[string]*gxVal{}
	r := &Runner{p: p}
	for _, kv := range ymap(yget(wf, "inputs")) {
		lbl := kv[0].Value
		for _, n := range p.Nodes {
			switch {
			case n.Type == TypeInput && n.Name() == lbl:
				f := e.tmp()
				if n.Source == "text" {
					os.WriteFile(f, []byte(n.Text), 0o644)
				} else {
					b, err := os.ReadFile(r.resolvePath(r.subst(n.Path, nil)))
					if err != nil {
						t.Fatal(err)
					}
					os.WriteFile(f, b, 0o644)
				}
				inputs[lbl] = &gxVal{file: f}
			case n.Type == TypeForEach && n.Name()+" (files)" == lbl:
				files, _ := filepath.Glob(r.resolvePath(r.subst(n.Glob, nil)))
				v := &gxVal{isLst: true}
				for _, f := range files {
					v.list = append(v.list, &gxVal{file: f})
				}
				inputs[lbl] = v
			}
		}
	}
	res := map[string]string{}
	for k, v := range e.runWF(wf, inputs) {
		if v.null {
			res[k] = "<null>"
			continue
		}
		b, _ := os.ReadFile(v.file)
		res[k] = string(b)
	}
	return res, ex
}
