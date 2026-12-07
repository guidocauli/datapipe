// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export dei nodi Ripeti verso CWL e Galaxy, che non hanno cicli: il nodo si
// srotola in max_iter giri. Ogni giro dopo il primo gira solo se la
// condizione del giro precedente chiede di continuare (when); il risultato è
// l'output dell'ultimo giro eseguito. Bash, make, Snakemake, Nextflow e
// DAGMan eseguono invece il ciclo nel passo del nodo (export.go).
package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// continueWhen è il valore del booleano della condizione che fa eseguire il
// giro successivo: dopo ogni giro si continua finché la condizione (o la sua
// negazione) è falsa, prima di ogni giro finché è vera.
func continueWhen(n *Node) bool {
	if n.Check == CheckBefore {
		return !n.Negate
	}
	return n.Negate
}

// ------------------------------------------------------------------ CWL

func (g *cwlGen) repeatNode(n *Node, id string) error {
	s, ok := g.input(n, "in")
	if !ok {
		return nil
	}
	if n.Host != "" {
		return fmt.Errorf("%s", i18n.T("cwl.note.ssh"))
	}
	maxIt := n.MaxIterations()
	before := n.Check == CheckBefore
	cont := continueWhen(n)
	// corpo: un tool (o un workflow annidato) condiviso da tutti i giri
	consts := map[string]interface{}{}
	var maybeConst []string
	ports := []string{"in"}
	for _, port := range n.InPorts() {
		if port == "in" {
			continue
		}
		cs, ok := g.input(n, port)
		if !ok {
			continue
		}
		ports = append(ports, port)
		consts[port] = cs.src
		if cs.maybeNil {
			maybeConst = append(maybeConst, port)
		}
	}
	var bodyRef string
	var vars []string
	pipeline := n.Body == "pipeline"
	if pipeline {
		if n.Test == "exitcode" {
			return fmt.Errorf("%s", i18n.T("cwl.note.repeat_exitcode"))
		}
		ref, err := g.subWorkflow(n, id)
		if err != nil {
			return err
		}
		bodyRef = ref
	} else {
		g.root.inRepeat = true
		tool, vs := g.processTool(n, n.Name()+" (body)", ports, false)
		g.root.inRepeat = false
		bodyRef = g.addTool(g.tid("tool", id), tool)
		vars = vs
	}
	// condizione
	var testRef string
	switch n.Test {
	case TestConverged:
		testRef = g.addTool("same_content", map[string]interface{}{"class": "CommandLineTool", "label": "same content",
			"baseCommand": []interface{}{"cmp", "-s"},
			"inputs": map[string]interface{}{
				"in":   map[string]interface{}{"type": "File", "inputBinding": map[string]interface{}{"position": 1}},
				"prev": map[string]interface{}{"type": "File", "inputBinding": map[string]interface{}{"position": 2}}},
			"successCodes": []interface{}{0, 1},
			"outputs": map[string]interface{}{"branch": map[string]interface{}{"type": "boolean",
				"outputBinding": map[string]interface{}{"outputEval": "$(runtime.exitCode == 0)"}}}})
	case "exitcode":
		op := map[string]string{"=": "==", "==": "==", "!=": "!=", "<": "<", "<=": "<=", ">": ">", ">=": ">=", "": "=="}[n.Op]
		v := strings.TrimSpace(g.varValue(n.Value))
		if _, err := strconv.Atoi(v); err != nil || op == "" {
			return fmt.Errorf("%s", i18n.T("cwl.note.condition_exit"))
		}
		testRef = g.addTool(g.tid("test", id), map[string]interface{}{"class": "ExpressionTool", "label": n.Name() + " (test)",
			"requirements": []interface{}{map[string]interface{}{"class": "InlineJavascriptRequirement"}},
			"inputs":       map[string]interface{}{"rc": "int"},
			"outputs":      map[string]interface{}{"branch": "boolean"},
			"expression":   fmt.Sprintf("${ return {branch: (inputs.rc %s %s)}; }", op, v)})
	default:
		tn := &Node{ID: n.ID, Label: n.Label, Type: TypeCondition, Test: n.Test, Pattern: n.Pattern, Op: n.Op, Value: n.Value,
			Program: n.TestProgram, Args: n.TestArgs}
		tool, err := g.testTool(tn)
		if err != nil {
			return err
		}
		tool["label"] = n.Name() + " (test)"
		testRef = g.addTool(g.tid("test", id), tool)
	}
	whenIs := fmt.Sprintf("inputs.c === %v", cont)
	testStep := func(sid, cur, prev, rc string, gated bool) {
		in := map[string]interface{}{}
		switch n.Test {
		case "exitcode":
			in["rc"] = rc
		case TestConverged:
			in["in"], in["prev"] = cur, prev
		default:
			in["in"] = cur
		}
		st := map[string]interface{}{"__id": sid, "run": testRef, "in": in, "out": []interface{}{"branch"}}
		if gated {
			// giro non eseguito: la condizione non si valuta e la catena si ferma
			in["c"] = cur
			st["when"] = "$(inputs.c !== null)"
			if n.Test == "exitcode" {
				st["when"] = "$(inputs.rc !== null)"
				delete(in, "c")
			}
		}
		g.steps = append(g.steps, st)
	}
	prev := s.src
	var outs, errs []string
	last := "" // booleano della condizione dell'ultimo giro
	if before {
		switch n.Test {
		case TestConverged:
			// prima del primo giro i dati non sono "invariati"
			if !cont {
				g.note(n, i18n.T("cwl.note.repeat_never"))
				g.srcs[n.ID+".out"] = s
				return nil
			}
		case "exitcode":
			up, _ := splitRef(g.edgeTo[n.ID+".in"])
			rc, ok := g.srcs[up+".rc"]
			if !ok {
				return fmt.Errorf("%s", i18n.T("cwl.note.condition_exit"))
			}
			testStep(id+"_t0", "", "", rc.src, rc.maybeNil)
			last = id + "_t0/branch"
		default:
			testStep(id+"_t0", s.src, "", "", s.maybeNil)
			last = id + "_t0/branch"
		}
	}
	for k := 1; k <= maxIt; k++ {
		bid := fmt.Sprintf("%s_it%d", id, k)
		in := map[string]interface{}{"in": prev}
		for port, src := range consts {
			in[port] = src
		}
		for _, v := range vars {
			if v == "iter" {
				in["iter"] = map[string]interface{}{"default": strconv.Itoa(k)}
			} else {
				in[v] = v
			}
		}
		var conds []string
		if last != "" {
			in["c"] = last
			conds = append(conds, whenIs)
		}
		if k == 1 {
			if s.maybeNil {
				conds = append(conds, "inputs.in !== null")
			}
			for _, port := range maybeConst {
				conds = append(conds, "inputs."+port+" !== null")
			}
		}
		out := []interface{}{"out"}
		if !pipeline {
			out = append(out, "err", "rc")
		}
		st := map[string]interface{}{"__id": bid, "run": bodyRef, "in": in, "out": out}
		if len(conds) > 0 {
			st["when"] = "$(" + strings.Join(conds, " && ") + ")"
		}
		g.steps = append(g.steps, st)
		cur := bid + "/out"
		outs = append(outs, cur)
		if !pipeline {
			errs = append(errs, bid+"/err")
		}
		tid := fmt.Sprintf("%s_t%d", id, k)
		testStep(tid, cur, prev, bid+"/rc", len(conds) > 0)
		last = tid + "/branch"
		prev = cur
	}
	// risultato: l'output dell'ultimo giro eseguito (o i dati di partenza)
	srcs := make([]interface{}, 0, len(outs)+1)
	for i := len(outs) - 1; i >= 0; i-- {
		srcs = append(srcs, outs[i])
	}
	if before {
		srcs = append(srcs, s.src)
	}
	cat := g.addTool("concat", map[string]interface{}{"class": "CommandLineTool", "label": "concatenate",
		"baseCommand": []interface{}{"cat"}, "inputs": map[string]interface{}{
			"parts": map[string]interface{}{"type": "File[]", "inputBinding": map[string]interface{}{"position": 1}}},
		"stdout": "out.txt", "outputs": map[string]interface{}{"out": "stdout"}})
	pick := map[string]interface{}{"__id": id, "run": cat, "out": []interface{}{"out"},
		"in": map[string]interface{}{"parts": map[string]interface{}{"source": srcs, "linkMerge": "merge_flattened",
			"pickValue": "all_non_null", "valueFrom": "$(self.slice(0, 1))"}}}
	if s.maybeNil {
		pick["when"] = "$(inputs.parts.length > 0)"
	}
	g.steps = append(g.steps, pick)
	g.srcs[n.ID+".out"] = cwlSrc{src: id + "/out", maybeNil: s.maybeNil}
	if len(errs) > 0 {
		var es []interface{}
		for _, e := range errs {
			es = append(es, e)
		}
		g.steps = append(g.steps, map[string]interface{}{"__id": id + "_err", "run": cat, "out": []interface{}{"out"},
			"in": map[string]interface{}{"parts": map[string]interface{}{"source": es, "linkMerge": "merge_flattened", "pickValue": "all_non_null"}}})
		g.srcs[n.ID+".err"] = cwlSrc{src: id + "_err/out", maybeNil: false}
	}
	// limite raggiunto: errore con max_fail, altrimenti una nota
	if n.MaxFail {
		lim := g.addTool(g.tid("limit", id), map[string]interface{}{"class": "CommandLineTool", "label": n.Name() + " (limit)",
			"baseCommand": []interface{}{"sh", "-c", "echo " + shq(i18n.T("eng.repeat.limit_error", maxIt)) + " >&2; exit 1"},
			"inputs":      map[string]interface{}{"c": "boolean"}, "outputs": map[string]interface{}{}})
		g.steps = append(g.steps, map[string]interface{}{"__id": id + "_limit", "run": lim, "in": map[string]interface{}{"c": last},
			"when": "$(" + whenIs + ")", "out": []interface{}{}})
	}
	g.note(n, i18n.T("cwl.note.repeat_unrolled", maxIt))
	if n.Retries > 0 {
		g.note(n, i18n.T("cwl.note.retries"))
	}
	return nil
}

// ------------------------------------------------------------------ Galaxy

// sameWrapper è il tool che confronta due dataset e scrive "true" (con want
// "same": contenuto identico; con "differ": contenuto diverso) o "false".
func sameWrapper(id, want string) []byte {
	test := `cmp -s '$a' '$b'`
	if want == "differ" {
		test = "! " + test
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!-- Generated by PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> -->
<tool id="` + id + `" name="PipeNode Studio: ` + want + `" version="1.0.0" profile="22.05">
    <description>compares two datasets (Repeat node)</description>
    <command detect_errors="exit_code"><![CDATA[
if ` + test + `; then echo true; else echo false; fi > '$out'
    ]]></command>
    <inputs>
        <param name="a" type="data" format="txt" label="current data"/>
        <param name="b" type="data" format="txt" label="previous data"/>
    </inputs>
    <outputs>
        <data name="out" format="txt" label="${tool.name} on ${on_string}"/>
    </outputs>
    <help><![CDATA[
Writes "true" or "false": used by the workflows exported by PipeNode Studio to stop a Repeat node when its data no longer change.
    ]]></help>
</tool>
`)
}

// repeat traduce un nodo Ripeti in max_iter giri: il corpo di ogni giro dopo
// il primo è abilitato (when) dal booleano della condizione del giro
// precedente; pick_value tiene i dati dell'ultimo giro eseguito.
func (c *gxConv) repeat(wf *gxWorkflow, n *Node, in *gxRef, input func(*Node, string) (*gxRef, bool)) *gxRef {
	if in == nil {
		c.note(n, "unsupported", i18n.T("galaxy.note.upstream"))
		return nil
	}
	if in.gate != "" || in.coll {
		c.note(n, "unsupported", i18n.T("galaxy.note.nested_condition"))
		return nil
	}
	switch n.Test {
	case "exitcode", "command":
		c.note(n, "unsupported", i18n.T("galaxy.note.condition_test"))
		return nil
	case TestConverged:
		if !c.opt.Wrappers {
			c.note(n, "unsupported", i18n.T("galaxy.note.repeat_converged"))
			return nil
		}
	}
	for _, a := range append(append([]string{}, n.Args...), n.Code) {
		if strings.Contains(a, "{iter}") {
			c.note(n, "unsupported", i18n.T("galaxy.note.repeat_iter"))
			return nil
		}
	}
	for _, t := range []string{"tp_awk_tool", "param_value_from_file", "pick_value"} {
		if !c.opt.Tools.has(t) {
			c.note(n, "unsupported", i18n.T("galaxy.note.missing_tool", t))
			return nil
		}
	}
	body := *n
	body.Type = TypeCommand
	if n.Body == "script" {
		body.Type = TypeScript
	}
	cont := continueWhen(n)
	// test: booleano "continua" calcolato sui dati attuali (e precedenti)
	test := func(k int, cur, prev *gxRef) string {
		if n.Test == TestConverged {
			want := "same"
			if !cont {
				want = "differ" // dopo ogni giro si continua se i dati sono cambiati
			}
			id := c.opt.Prefix + want
			c.exp.Wrappers[id+".xml"] = sameWrapper(id, want)
			a := &gxStep{label: wf.unique(fmt.Sprintf("%s → %d (%s)", n.Name(), k, want)), tool: id, wrapper: true,
				doc: "PipeNode Studio: Repeat condition"}
			a.in = append(a.in, gxIn{"a", cur.src}, gxIn{"b", prev.src})
			c.addTool(wf, a)
			b := &gxStep{label: wf.unique(fmt.Sprintf("%s → %d (bool)", n.Name(), k)), tool: "param_value_from_file",
				state: map[string]any{"param_type": "boolean", "remove_newlines": true}}
			b.in = append(b.in, gxIn{"input1", a.label + "/out"})
			c.addTool(wf, b)
			return b.label + "/boolean_param"
		}
		tn := &Node{ID: n.ID, Label: fmt.Sprintf("%s → %d", n.Name(), k), Type: TypeCondition, Test: n.Test,
			Pattern: n.Pattern, Op: n.Op, Value: n.Value}
		// condition() restituisce "true" quando la condizione vale branch
		branch := cont
		gate, err := c.condition(wf, tn, cur, branch)
		if err != nil {
			c.note(n, "unsupported", err.Error())
			return ""
		}
		return gate
	}
	cur := &gxRef{src: in.src}
	gate := ""
	if n.Check == CheckBefore {
		if n.Test == TestConverged {
			if !cont {
				c.note(n, "info", i18n.T("cwl.note.repeat_never"))
				return cur
			}
		} else if gate = test(0, cur, nil); gate == "" {
			return nil
		}
	}
	notes := len(c.exp.Notes)
	for k := 1; k <= n.MaxIterations(); k++ {
		bodyIn := &gxRef{src: cur.src, gate: gate}
		var r *gxRef
		if n.Body == "pipeline" {
			r = c.subPipeline(wf, &body, bodyIn)
		} else {
			r = c.processNode(wf, &body, bodyIn, func(m *Node, port string) (*gxRef, bool) {
				if port == "in" {
					return bodyIn, true
				}
				return input(n, port)
			})
		}
		if r == nil {
			return nil
		}
		if k == 1 {
			notes = len(c.exp.Notes)
		} else {
			c.exp.Notes = c.exp.Notes[:notes] // le note del corpo una volta sola
		}
		next := &gxRef{src: r.src}
		if gate != "" {
			// giro non eseguito: restano i dati del giro precedente
			pk := &gxStep{label: wf.unique(fmt.Sprintf("%s → %d (data)", n.Name(), k)), tool: "pick_value",
				state: map[string]any{"style_cond": map[string]any{"pick_style": "first",
					"type_cond": map[string]any{"param_type": "data", "pick_from": []any{map[string]any{}, map[string]any{}}}}}}
			pk.in = append(pk.in, gxIn{"style_cond|type_cond|pick_from_0|value", r.src},
				gxIn{"style_cond|type_cond|pick_from_1|value", cur.src})
			c.addTool(wf, pk)
			next = &gxRef{src: pk.label + "/data_param"}
		}
		if k < n.MaxIterations() {
			if gate = test(k, next, cur); gate == "" {
				return nil
			}
		}
		cur = next
	}
	c.note(n, "info", i18n.T("galaxy.note.repeat_unrolled", n.MaxIterations()))
	if n.MaxFail {
		c.note(n, "info", i18n.T("galaxy.note.repeat_maxfail"))
	}
	if n.Retries > 0 {
		c.note(n, "info", i18n.T("galaxy.note.retries"))
	}
	return cur
}
