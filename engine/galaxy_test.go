// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// expectedOutputs calcola con PipeNode Studio gli output attesi del workflow.
func expectedOutputs(t *testing.T, p *Pipeline) map[string]string {
	outs := run(t, p, Options{Mode: ModeFull})
	from := map[string]string{}
	used := map[string]bool{}
	for _, e := range p.Edges {
		from[e.To] = e.From
		fn, _ := splitRef(e.From)
		used[fn] = true
	}
	val := func(ref string) string {
		n, port := splitRef(ref)
		oc := outs[n]
		if oc == nil || oc.Outputs[port] == nil {
			return "<null>"
		}
		b, _ := oc.Outputs[port].Bytes()
		return string(b)
	}
	res := map[string]string{}
	hasOut := false
	for _, n := range p.Nodes {
		if n.Type == TypeOutput {
			hasOut = true
			res["out: "+n.Name()] = val(from[n.ID+".in"])
		}
	}
	if !hasOut {
		for _, n := range p.Nodes {
			if !used[n.ID] && n.Type != TypeInput {
				res["out: "+n.Name()] = val(n.ID + ".out")
			}
		}
	}
	return res
}

func checkGalaxy(t *testing.T, p *Pipeline, opt GalaxyOptions, wantOK bool) *GalaxyExport {
	t.Helper()
	got, ex := emulateGalaxy(t, p, opt)
	if ex.OK != wantOK {
		t.Errorf("%s: OK = %v\n%s", p.Name, ex.OK, ex.Report())
	}
	if !wantOK {
		return ex
	}
	want := expectedOutputs(t, p)
	if len(got) != len(want) {
		t.Errorf("%s: output %v, attesi %v", p.Name, keys(got), keys(want))
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: output %q\nGalaxy:   %q\nPipeNode Studio: %q\n%s", p.Name, k, got[k], w, ex.Workflow)
		}
	}
	return ex
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestGalaxyExamples(t *testing.T) {
	for _, lang := range []string{"it", "en"} {
		dir := copyDir(t, "../examples/"+lang)
		files, _ := filepath.Glob(filepath.Join(dir, "*.pipe.yaml"))
		for _, f := range files {
			p, err := Load(f)
			if err != nil {
				t.Fatal(err)
			}
			// con i soli tool del server: tutto tranne gli script python e diff
			ex, err := ExportGalaxy(p, GalaxyOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if os.Getenv("DP_DUMP") != "" {
				t.Logf("%s\n%s", ex.Workflow, ex.Report())
			}
			base := filepath.Base(f)
			pure := base == "estrai-ip.pipe.yaml" || base == "extract-ips.pipe.yaml" || base == "riepilogo-log.pipe.yaml" || base == "log-summary.pipe.yaml"
			if ex.OK != pure {
				t.Errorf("%s: OK=%v\n%s", base, ex.OK, ex.Report())
			}
			if pure {
				checkGalaxy(t, p, GalaxyOptions{}, true)
			}
			// server personalizzato: tutto esportabile
			ex = checkGalaxy(t, p, GalaxyOptions{Wrappers: true}, true)
			if os.Getenv("DP_DUMP") != "" {
				for k, v := range ex.Wrappers {
					t.Logf("--- %s\n%s", k, v)
				}
			}
		}
	}
}

func parseTestPipe(t *testing.T, dir, src string) *Pipeline {
	t.Helper()
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = dir
	return p
}

// Condizioni (righe, regex, vuoto) con entrambi i rami, unioni e catene.
func TestGalaxyConditionsMerge(t *testing.T) {
	defs := loadToolDefs(t)
	for _, tc := range []struct{ test, op, value, pattern, text string }{
		{"lines", ">", "3", "", "a\nb\nc\nd\n"},
		{"lines", ">", "3", "", "a\nb\n"},
		{"lines", "=", "0", "", ""},
		{"regex", "", "", "^b", "a\nb\n"},
		{"regex", "", "", "^z", "a\nb\n"},
		{"empty", "", "", "", ""},
		{"empty", "", "", "", "x\n"},
	} {
		src := `name: cond
vars:
  - name: pat
    value: "` + tc.pattern + `"
nodes:
  - {id: i, type: input, label: data, source: text, text: "` + strings.ReplaceAll(tc.text, "\n", `\n`) + `"}
  - {id: c, type: condition, label: Test, test: ` + tc.test + `, op: "` + tc.op + `", value: "` + tc.value + `", pattern: "{var:pat}"}
  - {id: y, type: command, label: Upper, program: tr, args: [a-z, A-Z]}
  - {id: y2, type: command, label: Rev, program: tac}
  - {id: n, type: command, label: Count, program: wc, args: [-l]}
  - {id: m, type: merge, label: Merge, mode: first}
  - {id: o, type: output, label: Result, path: "{dir}/r.txt"}
edges:
  - [i.out, c.in]
  - [c.true, y.in]
  - [y.out, y2.in]
  - [c.false, n.in]
  - [y2.out, m.in1]
  - [n.out, m.in2]
  - [m.out, o.in]
`
		p := parseTestPipe(t, t.TempDir(), src)
		t.Run(tc.test+tc.op+tc.value+tc.pattern+"/"+tc.text, func(t *testing.T) {
			ex := checkGalaxy(t, p, GalaxyOptions{}, true)
			validateWorkflow(t, ex.Workflow, defs)
		})
	}
}

func TestGalaxyConcatAndSub(t *testing.T) {
	defs := loadToolDefs(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "sub.pipe.yaml"), []byte(`name: inner
vars:
  - {name: n, value: "1"}
nodes:
  - {id: x, type: input, label: x, source: text, text: "placeholder\n"}
  - {id: h, type: command, label: Head, program: head, args: [-n, "{var:n}"]}
  - {id: o, type: output, label: res, path: "{dir}/o.txt"}
edges:
  - [x.out, h.in]
  - [h.out, o.in]
`), 0o644)
	os.WriteFile(filepath.Join(dir, "two.pipe.yaml"), []byte(`name: two
nodes:
  - {id: x, type: input, label: x, source: text, text: "z\n"}
  - {id: b, type: command, label: B, program: tail, args: [-n, "1"]}
  - {id: a, type: command, label: A, program: head, args: [-n, "1"]}
  - {id: c, type: command, label: C, program: tac}
edges:
  - [x.out, a.in]
  - [x.out, b.in]
  - [x.out, c.in]
`), 0o644)
	for _, f := range []string{"a.txt", "b.txt"} {
		os.WriteFile(filepath.Join(dir, f), []byte("one "+f+"\ntwo\nthree\n"), 0o644)
	}
	p := parseTestPipe(t, dir, `name: concat
nodes:
  - {id: i, type: input, label: data, source: text, text: "l1\nl2\nl3\n"}
  - {id: s, type: subpipeline, label: Sub, pipeline: sub.pipe.yaml, set_vars: {n: "2"}}
  - {id: t, type: command, label: Tail, program: tail, args: [-n, "1"]}
  - {id: m, type: merge, label: Concat, mode: concat}
  - {id: f, type: foreach, label: Each, split: files, glob: "{dir}/*.txt", body: command, program: head, args: [-n, "1"]}
  - {id: g, type: command, label: Sorted, program: sort, args: [-r]}
  - {id: s2, type: subpipeline, label: Two, pipeline: two.pipe.yaml}
  - {id: s3, type: subpipeline, label: OnlyC, pipeline: two.pipe.yaml, output_node: c}
edges:
  - [i.out, s2.in]
  - [i.out, s3.in]
  - [i.out, s.in]
  - [i.out, t.in]
  - [s.out, m.in1]
  - [t.out, m.in2]
  - [f.out, g.in]
`)
	ex := checkGalaxy(t, p, GalaxyOptions{}, true)
	validateWorkflow(t, ex.Workflow, defs)
	_ = ex
}

// Casi non esportabili: segnalati, senza errori.
func TestGalaxyUnsupported(t *testing.T) {
	p := parseTestPipe(t, t.TempDir(), `name: bad
vars:
  - {name: tok, value: s3cr3t, secret: true}
nodes:
  - {id: i, type: input, label: data, source: text, text: "a\n"}
  - {id: a, type: command, label: Remote, program: grep, args: [a], host: srv}
  - {id: b, type: command, label: Secret, program: grep, args: ["{var:tok}"]}
  - {id: c, type: command, label: Quote, program: grep, args: ["it's"]}
  - {id: d, type: command, label: Python, program: python3, args: [-c, "print(1)"]}
  - {id: e, type: command, label: After, program: tac}
edges:
  - [i.out, a.in]
  - [i.out, b.in]
  - [i.out, c.in]
  - [i.out, d.in]
  - [d.out, e.in]
`)
	ex, err := ExportGalaxy(p, GalaxyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ex.OK {
		t.Fatal("OK atteso false")
	}
	st := map[string]string{}
	for _, n := range ex.Notes {
		st[n.Node] += n.Status + " "
	}
	for _, k := range []string{"Remote", "Secret", "Quote", "Python", "After"} {
		if !strings.Contains(st[k], "unsupported") {
			t.Errorf("%s: %q", k, st[k])
		}
	}
	if strings.Contains(string(ex.Workflow), "s3cr3t") {
		t.Error("segreto nel workflow")
	}
	// con i wrapper: il segreto resta escluso, il resto si esporta
	ex, _ = ExportGalaxy(p, GalaxyOptions{Wrappers: true})
	for _, b := range ex.Wrappers {
		if strings.Contains(string(b), "s3cr3t") {
			t.Error("segreto in un wrapper")
		}
	}
	for _, n := range ex.Notes {
		if n.Status == "unsupported" && n.Node != "Remote" && n.Node != "Secret" {
			t.Errorf("%s non esportato: %s", n.Node, n.Text)
		}
	}
}

func TestGalaxyLogic(t *testing.T) {
	src := `name: gate
nodes:
  - {id: a, type: input, label: A, source: text, text: "u1 x\nu2 y\nu3 z\n"}
  - {id: b, type: input, label: B, source: text, text: "u3\nu1\n"}
  - {id: g, type: logic, label: Gate, logic_op: intersect, key: fields, key_fields: "1"}
  - {id: s, type: command, label: Sorted, program: sort, args: [-r]}
edges:
  - [a.out, g.in1]
  - [b.out, g.in2]
  - [g.out, s.in]
`
	p := parseTestPipe(t, t.TempDir(), src)
	ex, _ := ExportGalaxy(p, GalaxyOptions{})
	if ex.OK {
		t.Fatal("senza wrapper la porta logica non è esportabile")
	}
	ex = checkGalaxy(t, p, GalaxyOptions{Wrappers: true}, true)
	if len(ex.Wrappers) != 1 {
		t.Fatal(ex.Wrappers)
	}
	validateWorkflow(t, ex.Workflow, loadToolDefs(t))
	// input generato da un comando: dataset da caricare, con una nota
	p = parseTestPipe(t, t.TempDir(), `name: cmd
nodes:
  - {id: a, type: input, label: A, source: command, program: date}
  - {id: g, type: command, label: G, program: grep, args: ["2"]}
edges:
  - [a.out, g.in]
`)
	ex, _ = ExportGalaxy(p, GalaxyOptions{})
	if !ex.OK || !strings.Contains(ex.Report(), "dataset") {
		t.Fatal(ex.Report())
	}
}
