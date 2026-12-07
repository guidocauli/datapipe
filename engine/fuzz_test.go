// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Fuzzing del formato .pipe.yaml, del parser degli argomenti, dell'import dei
// one-liner e dei vincoli di versione. Con go test girano solo i casi del
// corpus (esempi e testdata/fuzz); per cercare nuovi casi:
//
//	go test ./engine -run '^$' -fuzz FuzzParse -fuzztime 2m
package engine

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func addExamples(f *testing.F) {
	files, _ := filepath.Glob(filepath.Join("..", "examples", "*", "*.pipe.yaml"))
	more, _ := filepath.Glob(filepath.Join("..", "examples", "*", "*", "*.pipe.yaml"))
	for _, p := range append(files, more...) {
		if b, err := os.ReadFile(p); err == nil {
			f.Add(b)
		}
	}
}

// FuzzParse: un file letto si riscrive e si rilegge uguale; validazione,
// confronto, campi sconosciuti ed export non vanno mai in panico.
func FuzzParse(f *testing.F) {
	addExamples(f)
	f.Add([]byte("pipenode: 2\nname: x\nvars:\n  - {name: n, type: int, value: \"3\", min: 1}\nnodes:\n  - {id: a, type: input, source: text, text: \"q\"}\n  - {id: s, type: subpipeline, pipeline: \"module:m@^1\"}\nedges:\n  - [a.out, s.in]\n"))
	f.Add([]byte("nodes: [{id: x, type: logic, logic_op: atleast, min_count: 2, key: regex, key_regex: \"(a\"}]\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		UnknownFields(b)
		p, err := Parse(b)
		if err != nil {
			return
		}
		m1, err := p.Marshal()
		if err != nil {
			return // valori che lo YAML non sa scrivere
		}
		p2, err := Parse(m1)
		if err != nil {
			t.Fatalf("il file riscritto non si rilegge: %v\n%s", err, m1)
		}
		m2, err := p2.Marshal()
		if err != nil || !bytes.Equal(m1, m2) {
			t.Fatalf("riscrittura instabile:\n%s\n---\n%s", m1, m2)
		}
		if len(UnknownFields(m1)) > 0 {
			t.Fatalf("campi sconosciuti scritti da Marshal: %v", UnknownFields(m1))
		}
		p.Dir = t.TempDir()
		if _, err := p.Validate(); err != nil {
			return
		}
		// il confronto riconosce i nodi dall'id: vale per le pipeline valide
		if d := DiffPipelines(p, p2); !d.Empty() {
			t.Fatalf("differenze dopo la riscrittura: %+v", d)
		}
		p.Programs()
		ExportBash(p, "f")
		for _, format := range []string{FormatMake, FormatSnakemake, FormatDAGMan, FormatNextflow, FormatCWL} {
			ExportFiles(p, "f", format)
		}
	})
}

// FuzzArgs: gli argomenti ricomposti da JoinArgs si dividono negli stessi.
func FuzzArgs(f *testing.F) {
	for _, s := range []string{`-F '\t' '{print $1}'`, `"a b" c\ d 'e"f'`, `x "" ''`, `"\$HOME" '\n'`, "a\tb\nc", `\`, `"unterminated`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		args := SplitArgs(s)
		again := SplitArgs(JoinArgs(args))
		if len(args) == 0 && len(again) == 0 {
			return
		}
		if !reflect.DeepEqual(args, again) {
			t.Fatalf("%q → %q → %q → %q", s, args, JoinArgs(args), again)
		}
	})
}

// FuzzImport: un one-liner diventa una pipeline valida o un errore.
func FuzzImport(f *testing.F) {
	for _, s := range []string{"cat log | grep -i error | sort | uniq -c", "zcat a.gz | awk '{print $1}' > out.txt", "grep x < in.txt", "$ echo 'a|b' | tr a b", "|", "a ||| b", "cat <"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ImportShell(s, "n", 0, 0, false)
		if err != nil {
			return
		}
		if _, err := p.Validate(); err != nil {
			t.Fatalf("%q: pipeline non valida: %v", s, err)
		}
		if _, err := p.Marshal(); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
	})
}

// FuzzVersions: versioni, vincoli e riferimenti alle sotto-pipeline.
func FuzzVersions(f *testing.F) {
	for _, s := range []string{"^1.2.3", ">=1, <2", "~0.1", "1.x", "*", "!=2.0.0-rc1", "module:qc@^1", "a/b.pipe.yaml@>=1.2", "v1.2.3-beta.1"} {
		f.Add(s, "1.2.3")
	}
	f.Fuzz(func(t *testing.T, c, v string) {
		ParseSubRef(c)
		IsModuleRef(c)
		con, err := ParseConstraint(c)
		sv, err2 := ParseSemVer(v)
		if err == nil && err2 == nil {
			con.Match(sv)
		}
		if err2 == nil {
			back, err := ParseSemVer(sv.String())
			if err != nil || back.Compare(sv) != 0 {
				t.Fatalf("%q → %s → %v %v", v, sv, back, err)
			}
			BumpVersion(v, "minor")
		}
		if strings.HasPrefix(c, ModulePrefix) && !ParseSubRef(c).Module {
			t.Fatalf("%q: modulo non riconosciuto", c)
		}
	})
}

// FuzzLogic: le porte logiche su chiavi qualsiasi (campi, separatori, regex)
// non vanno in panico, e unione e intersezione rispettano le loro proprietà.
func FuzzLogic(f *testing.F) {
	f.Add("a 1\nb 2\n", "b 2\nc 3\n", "fields", "1", "", "")
	f.Add("x;y\n", "x;z\n", "fields", "2-3", ";", "")
	f.Add("ERR 12\n", "err 13\n", "regex", "", "", "[A-Za-z]+")
	f.Fuzz(func(t *testing.T, a, b, mode, fields, sep, re string) {
		var outs [2]string
		for i, op := range []string{"union", "intersect", "diff", "xor", "atleast"} {
			n := &Node{ID: "g", Type: TypeLogic, LogicOp: op, Inputs: 2, Key: mode, KeyFields: fields, KeySep: sep, KeyRegex: re, MinCount: 1}
			if n.checkLogic() != nil {
				return
			}
			var w bytes.Buffer
			_, err := RunLogic(n, []io.Reader{strings.NewReader(a), strings.NewReader(b)}, func(s string) string { return s }, &w)
			if err != nil {
				return
			}
			if i < 2 {
				outs[i] = w.String()
			}
		}
		// ogni riga dell'intersezione compare nell'unione
		union := map[string]bool{}
		for _, l := range strings.Split(outs[0], "\n") {
			union[l] = true
		}
		for _, l := range strings.Split(outs[1], "\n") {
			if l != "" && !union[l] {
				t.Fatalf("riga dell'intersezione assente dall'unione: %q\nunione %q\nintersezione %q", l, outs[0], outs[1])
			}
		}
	})
}
