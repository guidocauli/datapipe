// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Verifica degli stati dei passi rispetto alle definizioni dei tool di
// usegalaxy.it (testdata/galaxy/*.json, da /api/tools/<id>?io_details=true).
package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type gxParam struct {
	Name      string          `json:"name"`
	Type      string          `json:"type"`
	Options   json.RawMessage `json:"options"`
	Optional  bool            `json:"optional"`
	Inputs    []gxParam       `json:"inputs"`
	Cases     []gxCase        `json:"cases"`
	TestParam *gxParam        `json:"test_param"`
	Multiple  bool            `json:"multiple"`
}

type gxCase struct {
	Value  string    `json:"value"`
	Inputs []gxParam `json:"inputs"`
}

type gxToolDef struct {
	Inputs  []gxParam `json:"inputs"`
	Outputs []struct {
		Name string `json:"name"`
	} `json:"outputs"`
}

func loadToolDefs(t *testing.T) map[string]*gxToolDef {
	defs := map[string]*gxToolDef{}
	files, _ := filepath.Glob("testdata/galaxy/*.json")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		var d gxToolDef
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(f, err)
		}
		defs[strings.TrimSuffix(filepath.Base(f), ".json")] = &d
	}
	return defs
}

func (p *gxParam) selectValues() []string {
	var opts [][]any
	json.Unmarshal(p.Options, &opts)
	var out []string
	for _, o := range opts {
		if len(o) > 1 {
			out = append(out, fmt.Sprint(o[1]))
		}
	}
	return out
}

// validateState controlla lo stato e raccoglie i percorsi degli input dati.
func validateState(params []gxParam, state map[string]any, prefix string, data map[string]bool) []string {
	var errs []string
	byName := map[string]*gxParam{}
	for i := range params {
		byName[params[i].Name] = &params[i]
	}
	for k := range state {
		if byName[k] == nil {
			errs = append(errs, fmt.Sprintf("%s%s: parametro inesistente", prefix, k))
		}
	}
	for _, p := range params {
		v, has := state[p.Name]
		path := prefix + p.Name
		switch p.Type {
		case "data", "data_collection":
			data[path] = true
			if has {
				errs = append(errs, path+": dato nello stato")
			}
		case "select":
			if has {
				ok := false
				for _, o := range p.selectValues() {
					if o == fmt.Sprint(v) {
						ok = true
					}
				}
				if !ok {
					errs = append(errs, fmt.Sprintf("%s: valore %q non tra %v", path, v, p.selectValues()))
				}
			}
		case "integer":
			if has {
				if _, err := strconv.Atoi(fmt.Sprint(v)); err != nil {
					errs = append(errs, fmt.Sprintf("%s: intero non valido %v", path, v))
				}
			}
		case "boolean":
			if has {
				if _, ok := v.(bool); !ok {
					errs = append(errs, fmt.Sprintf("%s: booleano non valido %v", path, v))
				}
			}
		case "text":
			if has {
				if err := galaxySafeText(fmt.Sprint(v)); err != nil {
					errs = append(errs, fmt.Sprintf("%s: testo non ammesso %q", path, v))
				}
			}
		case "conditional":
			m, _ := v.(map[string]any)
			if m == nil {
				m = map[string]any{}
			}
			sel := ""
			if tv, ok := m[p.TestParam.Name]; ok {
				sel = fmt.Sprint(tv)
			} else if vals := p.TestParam.selectValues(); len(vals) > 0 {
				sel = vals[0]
			}
			found := false
			for _, c := range p.Cases {
				if c.Value == sel {
					found = true
					sub := map[string]any{}
					for k, x := range m {
						if k != p.TestParam.Name {
							sub[k] = x
						}
					}
					errs = append(errs, validateState(c.Inputs, sub, path+"|", data)...)
				}
			}
			if !found {
				errs = append(errs, fmt.Sprintf("%s: caso %q inesistente", path, sel))
			}
		case "repeat":
			if !has {
				continue
			}
			l, ok := v.([]any)
			if !ok {
				errs = append(errs, path+": repeat non è una lista")
				continue
			}
			for i, e := range l {
				m, _ := e.(map[string]any)
				if m == nil {
					m = map[string]any{}
				}
				errs = append(errs, validateState(p.Inputs, m, fmt.Sprintf("%s_%d|", path, i), data)...)
			}
		case "section":
			m, _ := v.(map[string]any)
			errs = append(errs, validateState(p.Inputs, m, path+"|", data)...)
		}
	}
	return errs
}

var multiDataIdx = regexp.MustCompile(`_\d+\|`)

// validateWorkflow controlla tutti i passi con un tool noto.
func validateWorkflow(t *testing.T, wfYAML []byte, defs map[string]*gxToolDef) {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal(wfYAML, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(wf *yaml.Node)
	walk = func(wf *yaml.Node) {
		for _, kv := range ymap(yget(wf, "steps")) {
			st := kv[1]
			if run := yget(st, "run"); run != nil {
				walk(run)
				continue
			}
			id := shortToolID(yget(st, "tool_id").Value)
			// la definizione principale e le versioni alternative (id_versione)
			for name, def := range defs {
				if name != id && !strings.HasPrefix(name, id+"_") {
					continue
				}
				state, _ := ydecode(yget(st, "state")).(map[string]any)
				data := map[string]bool{}
				for _, e := range validateState(def.Inputs, state, "", data) {
					t.Errorf("%s (%s): %s", kv[0].Value, name, e)
				}
				for _, ikv := range ymap(yget(st, "in")) {
					k := ikv[0].Value
					if k == "when" || data[k] {
						continue
					}
					t.Errorf("%s (%s): input %q inesistente (dati: %v)", kv[0].Value, name, k, data)
				}
			}
		}
	}
	walk(doc.Content[0])
	// le sorgenti "passo/output" devono usare output esistenti
	checkSources(t, doc.Content[0], defs)
}

func checkSources(t *testing.T, wf *yaml.Node, defs map[string]*gxToolDef) {
	outs := map[string]map[string]bool{}
	for _, kv := range ymap(yget(wf, "steps")) {
		m := map[string]bool{}
		if run := yget(kv[1], "run"); run != nil {
			checkSources(t, run, defs)
			for _, o := range ymap(yget(run, "outputs")) {
				m[o[0].Value] = true
			}
		} else if def := defs[shortToolID(yget(kv[1], "tool_id").Value)]; def != nil {
			for _, o := range def.Outputs {
				m[o.Name] = true
			}
		} else {
			m = nil // wrapper: out, exit_code
		}
		outs[kv[0].Value] = m
	}
	inputs := map[string]bool{}
	for _, kv := range ymap(yget(wf, "inputs")) {
		inputs[kv[0].Value] = true
	}
	check := func(src string) {
		if inputs[src] {
			return
		}
		i := strings.LastIndex(src, "/")
		if i < 0 {
			t.Errorf("sorgente %q inesistente", src)
			return
		}
		m, ok := outs[src[:i]]
		if !ok {
			t.Errorf("sorgente %q: passo inesistente", src)
			return
		}
		if m == nil {
			if o := src[i+1:]; o != "out" && o != "exit_code" {
				t.Errorf("sorgente %q: output del wrapper inesistente", src)
			}
			return
		}
		if !m[src[i+1:]] {
			t.Errorf("sorgente %q: output inesistente", src)
		}
	}
	for _, kv := range ymap(yget(wf, "steps")) {
		for _, i := range ymap(yget(kv[1], "in")) {
			check(i[1].Value)
		}
	}
	for _, kv := range ymap(yget(wf, "outputs")) {
		check(yget(kv[1], "outputSource").Value)
	}
}

// Comandi tradotti: stesso risultato in PipeNode Studio e nell'emulatore Galaxy.
func TestGalaxyCommandSemantics(t *testing.T) {
	defs := loadToolDefs(t)
	text := "b 2 x\na 10 y\nc 1 z\na 10 y\nB 3 w\n\nfoo bar\nfoo.bar baz\n  spaced  line \nlast\n"
	cases := []struct {
		prog  string
		args  []string
		code  string // script bash se prog == ""
		sargs []string
	}{
		{"grep", []string{"a"}, "", nil},
		{"grep", []string{"-v", "a"}, "", nil},
		{"grep", []string{"-i", "-E", "^(b|c) "}, "", nil},
		{"grep", []string{"-F", "foo.bar"}, "", nil},
		{"grep", []string{"-w", "foo"}, "", nil},
		{"grep", []string{"-c", "a"}, "", nil},
		{"grep", []string{"-e", "x", "-e", "z"}, "", nil},
		{"grep", []string{"-E", "-e", "^a", "-e", "w$"}, "", nil},
		{"grep", []string{"-F", "-e", "foo.", "-e", "B 3"}, "", nil},
		{"grep", []string{"-vc", "a"}, "", nil},
		{"grep", []string{"-x", "last"}, "", nil},
		{"grep", []string{"-E", "-x", "a|last"}, "", nil},
		{"sort", []string{"-k", "2"}, "", nil},
		{"sort", []string{"-b", "-k", "2"}, "", nil},
		{"sort", []string{"-t", " ", "-k", "3"}, "", nil},
		{"sort", []string{"-k1,1", "-k2"}, "", nil},
		{"sort", []string{"-rn"}, "", nil},
		{"sort", []string{"-s", "-k", "1,1f"}, "", nil},
		{"uniq", []string{"-d"}, "", nil},
		{"uniq", []string{"-u"}, "", nil},
		{"cut", []string{"-f", "1"}, "", nil},
		{"cut", []string{"-s", "-d", ".", "-f", "2"}, "", nil},
		{"sed", []string{"-n", "/foo/p"}, "", nil},
		{"sed", []string{"1i header"}, "", nil},
		{"sed", []string{"s/[0-9]\\{2\\}/NN/"}, "", nil},
		{"tail", []string{"-3"}, "", nil},
		{"egrep", []string{"1+"}, "", nil},
		{"sed", []string{"s/a/A/g"}, "", nil},
		{"sed", []string{"-n", "2,3p"}, "", nil},
		{"sed", []string{"-E", "s/([a-z]+) ([0-9]+)/\\2-\\1/"}, "", nil},
		{"sed", []string{"s/\\(foo\\)\\.bar/\\1!/"}, "", nil},
		{"sed", []string{"-e", "1d", "-e", "s/y/Y/"}, "", nil},
		{"sed", []string{"/^$/d"}, "", nil},
		{"awk", []string{"{print $2}"}, "", nil},
		{"awk", []string{"-F", " ", "NF > 2 {print $3, $1}"}, "", nil},
		{"awk", []string{"-v", "n=3", "$2 >= n"}, "", nil},
		{"awk", []string{"-v", "s=foo", "index($0, s)"}, "", nil},
		{"head", []string{"-n", "3"}, "", nil},
		{"head", []string{"-3"}, "", nil},
		{"head", nil, "", nil},
		{"tail", []string{"-n", "2"}, "", nil},
		{"tail", []string{"-n", "+4"}, "", nil},
		{"sort", nil, "", nil},
		{"sort", []string{"-r"}, "", nil},
		{"sort", []string{"-n", "-k", "2"}, "", nil},
		{"sort", []string{"-k2,2n", "-r"}, "", nil},
		{"sort", []string{"-u"}, "", nil},
		{"sort", []string{"-f"}, "", nil},
		{"uniq", nil, "", nil},
		{"uniq", []string{"-c"}, "", nil},
		{"wc", []string{"-l"}, "", nil},
		{"wc", []string{"-w"}, "", nil},
		{"cut", []string{"-d", " ", "-f", "1,3"}, "", nil},
		{"cut", []string{"-d", " ", "-f", "2-"}, "", nil},
		{"cut", []string{"-c", "1-3"}, "", nil},
		{"tr", []string{"a-z", "A-Z"}, "", nil},
		{"tr", []string{"[:upper:]", "[:lower:]"}, "", nil},
		{"tac", nil, "", nil},
		{"cat", nil, "", nil},
		{"", nil, "sort | uniq -c | sort -nr", nil},
		{"", nil, "grep -v '^$' | head -n \"$1\"", []string{"4"}},
		{"", nil, "awk -v t=\"$1\" '$2 > t' | sort -k2,2n", []string{"2"}},
		{"", nil, "sed 's/ .*//' | sort -u | wc -l", nil},
	}
	for _, c := range cases {
		name := c.prog + " " + JoinArgs(c.args)
		n := &Node{ID: "c", Type: TypeCommand, Program: c.prog, Args: c.args, OkCodes: []int{0, 1}}
		if c.prog == "" {
			name = c.code
			n = &Node{ID: "c", Type: TypeScript, Lang: "bash", Code: c.code, Args: c.sargs}
		}
		p := &Pipeline{Name: "t", Dir: t.TempDir(), Nodes: []*Node{
			{ID: "i", Type: TypeInput, Label: "in", Source: "text", Text: text}, n},
			Edges: []Edge{{From: "i.out", To: "c.in"}}}
		t.Run(name, func(t *testing.T) {
			ex := checkGalaxy(t, p, GalaxyOptions{}, true)
			validateWorkflow(t, ex.Workflow, defs)
		})
	}
}

// Tutti gli esempi: stati validi per i tool del server.
func TestGalaxyExampleStates(t *testing.T) {
	defs := loadToolDefs(t)
	for _, lang := range []string{"it", "en"} {
		dir := copyDir(t, "../examples/"+lang)
		files, _ := filepath.Glob(filepath.Join(dir, "*.pipe.yaml"))
		for _, f := range files {
			p, _ := Load(f)
			for _, w := range []bool{false, true} {
				ex, err := ExportGalaxy(p, GalaxyOptions{Wrappers: w})
				if err != nil {
					t.Fatal(err)
				}
				validateWorkflow(t, ex.Workflow, defs)
			}
		}
	}
}
