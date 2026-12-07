// DataPipe — Guido Cauli <guido.cauli@gmail.com>
// Test di parametri tipizzati, moduli versionati, confronto tra versioni e git.

package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSemVerConstraints(t *testing.T) {
	cases := []struct {
		c    string
		v    string
		want bool
	}{
		{"", "3.1.4", true}, {"*", "0.0.1", true},
		{"1.2.3", "1.2.3", true}, {"1.2.3", "1.2.4", false},
		{"1.2", "1.2.9", true}, {"1.2", "1.3.0", false}, {"1", "1.9.9", true}, {"=1", "2.0.0", false},
		{"^1.2.3", "1.2.3", true}, {"^1.2.3", "1.9.0", true}, {"^1.2.3", "2.0.0", false}, {"^1.2.3", "1.2.2", false},
		{"^0.2.3", "0.2.9", true}, {"^0.2.3", "0.3.0", false}, {"^0.0.3", "0.0.4", false},
		{"~1.2.3", "1.2.9", true}, {"~1.2.3", "1.3.0", false}, {"~1", "1.5.0", true},
		{">=1.2, <2", "1.5.0", true}, {">=1.2 <2", "2.0.0", false}, {">1.2", "1.2.9", false}, {">1.2", "1.3.0", true},
		{"<=1.2", "1.2.9", true}, {"<=1.2", "1.3.0", false}, {"!=1.0.0", "1.0.0", false},
		{"1.x", "1.4.0", true}, {"^1.0", "1.0.0-rc1", false},
	}
	for _, c := range cases {
		con, err := ParseConstraint(c.c)
		if err != nil {
			t.Fatalf("%q: %v", c.c, err)
		}
		v, _ := ParseSemVer(c.v)
		if got := con.Match(v); got != c.want {
			t.Errorf("%q ⊨ %s = %v, atteso %v", c.c, c.v, got, c.want)
		}
	}
	if _, err := ParseConstraint("^abc"); err == nil {
		t.Error("vincolo non valido accettato")
	}
	if BumpVersion("1.2.3", "minor") != "1.3.0" || BumpVersion("1.2.3", "major") != "2.0.0" || BumpVersion("1.2.3-rc1", "patch") != "1.2.4" {
		t.Error("BumpVersion")
	}
}

func TestParseSubRef(t *testing.T) {
	for ref, want := range map[string]SubRef{
		"module:qc":               {Module: true, Target: "qc"},
		"module:qc@^1.2":          {Module: true, Target: "qc", Constraint: "^1.2"},
		"sub/x.pipe.yaml@>=1, <2": {Target: "sub/x.pipe.yaml", Constraint: ">=1, <2"},
		"sub/x.pipe.yaml":         {Target: "sub/x.pipe.yaml"},
		"user@host/x.pipe.yaml":   {Target: "user@host/x.pipe.yaml"},
		"x.pipe.yaml@{var:v}":     {Target: "x.pipe.yaml@{var:v}"},
	} {
		if got := ParseSubRef(ref); got != want {
			t.Errorf("%q: %+v, atteso %+v", ref, got, want)
		}
	}
}

func TestTypedParams(t *testing.T) {
	min, max := 1.0, 10.0
	p := &Pipeline{Vars: []Var{
		{Name: "n", Type: VarInt, Value: "3", Min: &min, Max: &max},
		{Name: "f", Type: VarFloat, Value: "0.5"},
		{Name: "b", Type: VarBool, Value: "yes"},
		{Name: "c", Type: VarChoice, Choices: []string{"a", "b"}, Value: "a"},
		{Name: "r", Required: true},
	}}
	if err := p.SetVar("n", "11"); err == nil || !strings.Contains(err.Error(), "10") {
		t.Errorf("massimo: %v", err)
	}
	if err := p.SetVar("n", "x"); err == nil {
		t.Error("intero non controllato")
	}
	if err := p.SetVar("f", "1e3"); err != nil {
		t.Error(err)
	}
	if err := p.SetVar("b", "forse"); err == nil {
		t.Error("booleano non controllato")
	}
	if err := p.SetVar("c", "z"); err == nil {
		t.Error("scelta non controllata")
	}
	if err := p.CheckParamValues(); err == nil || !strings.Contains(err.Error(), "r") {
		t.Errorf("obbligatorio: %v", err)
	}
	if err := p.SetVar("r", "ok"); err != nil || p.CheckParamValues() != nil {
		t.Error("obbligatorio impostato")
	}
	if _, err := (&Pipeline{Vars: []Var{{Name: "x", Type: "date"}}}).Validate(); err == nil {
		t.Error("tipo sconosciuto accettato")
	}
	if _, err := (&Pipeline{Vars: []Var{{Name: "x", Type: VarChoice}}}).Validate(); err == nil {
		t.Error("choice senza scelte accettato")
	}
	// set_vars: nomi sconosciuti rifiutati solo se la figlia dichiara parametri
	sub := &Pipeline{Vars: []Var{{Name: "in", Type: VarFile}}}
	if err := sub.ApplySetVars(map[string]string{"altro": "1"}, "/p"); err == nil {
		t.Error("parametro sconosciuto accettato")
	}
	if err := sub.ApplySetVars(map[string]string{"in": "dati/a.txt"}, "/p"); err != nil || sub.Vars[0].Value != filepath.Join("/p", "dati/a.txt") {
		t.Errorf("percorso relativo al padre: %v %q", err, sub.Vars[0].Value)
	}
	loose := &Pipeline{Vars: []Var{{Name: "a"}}}
	if err := loose.ApplySetVars(map[string]string{"b": "1"}, ""); err != nil || loose.VarByName("b") == nil {
		t.Error("pipeline senza parametri dichiarati: nome nuovo rifiutato")
	}
}

const modSrc = `datapipe: 1
name: Maiuscole
description: Righe con il pattern, in maiuscolo
vars:
  - name: pattern
    value: "a"
    required: true
  - name: n
    type: int
    value: "2"
nodes:
  - id: in
    type: input
    source: text
    text: "x\n"
  - id: g
    type: command
    program: grep
    args: ["{var:pattern}"]
  - id: h
    type: command
    program: head
    args: ["-n", "{var:n}"]
  - id: up
    type: command
    program: sh
    args: ["{dir}/scripts/up.sh"]
  - id: tool
    type: subpipeline
    pipeline: tools/rev.pipe.yaml
edges:
  - {from: in.out, to: g.in}
  - {from: g.out, to: h.in}
  - {from: h.out, to: up.in}
  - {from: up.out, to: tool.in}
`

const revSrc = `datapipe: 1
name: rev
nodes:
  - id: in
    type: input
    source: text
  - id: r
    type: command
    program: sh
    args: ["{dir}/../scripts/rev.sh"]
edges:
  - {from: in.out, to: r.in}
`

func TestModulesPublishResolveRun(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "cfg"))
	t.Setenv("DATAPIPE_MODULES", "")
	src := filepath.Join(base, "src")
	os.MkdirAll(filepath.Join(src, "scripts"), 0o755)
	os.MkdirAll(filepath.Join(src, "tools"), 0o755)
	os.WriteFile(filepath.Join(src, "m.pipe.yaml"), []byte(modSrc), 0o644)
	os.WriteFile(filepath.Join(src, "tools", "rev.pipe.yaml"), []byte(revSrc), 0o644)
	os.WriteFile(filepath.Join(src, "scripts", "up.sh"), []byte("tr a-z A-Z\n"), 0o755)
	os.WriteFile(filepath.Join(src, "scripts", "rev.sh"), []byte("rev\n"), 0o755)
	lib := filepath.Join(base, "lib")
	t.Setenv("DATAPIPE_MODULES", lib)
	dest, copied, err := PublishModule(filepath.Join(src, "m.pipe.yaml"), lib, "maiuscole", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(copied, ",") != "scripts/rev.sh,scripts/up.sh,tools/rev.pipe.yaml" {
		t.Errorf("file copiati: %v", copied)
	}
	if _, _, err := PublishModule(filepath.Join(src, "m.pipe.yaml"), lib, "maiuscole", "1.0.0"); err == nil {
		t.Error("versione pubblicata sovrascritta")
	}
	if _, _, err := PublishModule(filepath.Join(src, "m.pipe.yaml"), lib, "maiuscole", "1.1"); err == nil {
		t.Error("versione incompleta accettata")
	}
	// una seconda versione che cambia lo script
	os.WriteFile(filepath.Join(src, "scripts", "up.sh"), []byte("tr a-z A-Z; echo FINE\n"), 0o755)
	if _, _, err := PublishModule(filepath.Join(src, "m.pipe.yaml"), lib, "maiuscole", "1.1.0"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := PublishModule(filepath.Join(src, "m.pipe.yaml"), lib, "maiuscole", "2.0.0-rc1"); err != nil {
		t.Fatal(err)
	}
	m, err := FindModule("", "maiuscole", "^1")
	if err != nil || m.Version != "1.1.0" {
		t.Fatalf("^1: %+v %v", m, err)
	}
	m, _ = FindModule("", "maiuscole", "")
	if m.Version != "1.1.0" {
		t.Errorf("senza vincolo le pre-release restano fuori: %s", m.Version)
	}
	if m, _ := FindModule("", "maiuscole", ">=2.0.0-rc1"); m.Version != "2.0.0-rc1" {
		t.Errorf("pre-release richiesta: %s", m.Version)
	}
	if _, err := FindModule("", "maiuscole", "^3"); err == nil || !strings.Contains(err.Error(), "1.1.0") {
		t.Errorf("nessuna versione: %v", err)
	}
	if _, err := FindModule("", "assente", ""); err == nil {
		t.Error("modulo assente trovato")
	}
	// il modulo pubblicato non dipende più dalla cartella di partenza
	os.RemoveAll(src)
	if !strings.HasSuffix(dest, filepath.Join("maiuscole", "1.0.0")) {
		t.Errorf("cartella: %s", dest)
	}
	parent := &Pipeline{Dir: t.TempDir(), Nodes: []*Node{
		textIn("a", "alfa\nbeta\ngamma\n"),
		{ID: "m", Type: TypeSub, Pipeline: "module:maiuscole@~1.0", SetVars: map[string]string{"pattern": "a", "n": "1"}},
		{ID: "m2", Type: TypeSub, Pipeline: "module:maiuscole@^1", SetVars: map[string]string{"pattern": "m", "n": "5"}},
	}, Edges: []Edge{{"a.out", "m.in"}, {"a.out", "m2.in"}}}
	outs := run(t, parent, Options{Mode: ModeFull})
	if got := string(outs["m"].Outputs["out"].Data); got != "AFLA\n" {
		t.Errorf("modulo 1.0.0: %q (%s)", got, outs["m"].Result.Message)
	}
	if got := string(outs["m2"].Outputs["out"].Data); got != "AMMAG\nENIF\n" {
		t.Errorf("modulo 1.1.0: %q (%s)", got, outs["m2"].Result.Message)
	}
	// lo storico registra file e versione del modulo usato
	rec, err := Record(parent, filepath.Join(parent.Dir, "p.pipe.yaml"), ModeFull, "t", time.Now(), outs, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, nr := range rec.Nodes {
		if nr.ID == "m" && (nr.Version != "1.0.0" || !strings.HasSuffix(nr.Tool, ModuleFile)) {
			t.Errorf("provenance: %+v", nr)
		}
	}
	// parametro del tipo sbagliato e parametro sconosciuto
	parent.Nodes[1].SetVars["n"] = "uno"
	outs = run(t, parent, Options{Mode: ModeFull})
	if outs["m"].Result.Status != StError || !strings.Contains(outs["m"].Result.Message, "uno") {
		t.Errorf("tipo: %+v", outs["m"].Result)
	}
	parent.Nodes[1].SetVars = map[string]string{"pattern": "a", "x": "1"}
	if pr := Check(parent); len(pr) == 0 || !strings.Contains(strings.Join(pr, "\n"), "x") {
		t.Errorf("check: %v", pr)
	}
	// export: il modulo diventa il percorso della versione scelta
	parent.Nodes[1].SetVars = map[string]string{"pattern": "a"}
	sh, err := ExportBash(parent, "t")
	if err != nil || !strings.Contains(sh, filepath.Join("maiuscole", "1.0.0", ModuleFile)) {
		t.Errorf("export: %v", err)
	}
}

func TestSubFileVersionConstraint(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "s.pipe.yaml"), []byte("datapipe: 1\nname: s\nversion: 1.4.0\nnodes:\n  - id: in\n    type: input\n    source: text\n"), 0o644)
	if _, err := ResolveSub("s.pipe.yaml@^1.2", dir); err != nil {
		t.Error(err)
	}
	if _, err := ResolveSub("s.pipe.yaml@^2", dir); err == nil || !strings.Contains(err.Error(), "1.4.0") {
		t.Errorf("vincolo non rispettato: %v", err)
	}
}

func TestPipelineDiff(t *testing.T) {
	a := &Pipeline{Name: "x", Vars: []Var{{Name: "v", Value: "1"}, {Name: "old", Value: "z"}},
		Nodes: []*Node{textIn("a", "1"), cmd("b", "sort"), cmd("c", "uniq")},
		Edges: []Edge{{"a.out", "b.in"}, {"b.out", "c.in"}}}
	b := &Pipeline{Name: "x", ModVersion: "1.1.0", Vars: []Var{{Name: "v", Value: "2"}, {Name: "new", Value: "y"}},
		Nodes: []*Node{textIn("a", "1"), cmd("b", "sort", "-r"), cmd("d", "wc")},
		Edges: []Edge{{"a.out", "b.in"}, {"b.out", "d.in"}}}
	b.Nodes[0].Pos = [2]float64{50, 0}
	d := DiffPipelines(a, b)
	k := d.NodeKinds()
	if k["a"] != DiffMoved || k["b"] != DiffChanged || k["c"] != DiffRemoved || k["d"] != DiffAdded {
		t.Fatalf("nodi: %v", k)
	}
	if len(d.Edges) != 2 || len(d.Vars) != 3 || len(d.Meta) != 1 {
		t.Fatalf("archi %v, variabili %v, meta %v", d.Edges, d.Vars, d.Meta)
	}
	txt := FormatPipelineDiff(d, "a", "b", false)
	if !strings.Contains(txt, "~ b (b, command)") || !strings.Contains(txt, "+ d") || !strings.Contains(txt, "− c") || strings.Contains(txt, "↔ a") {
		t.Errorf("testo:\n%s", txt)
	}
	if !strings.Contains(FormatPipelineDiff(d, "a", "b", true), "↔ a") {
		t.Error("spostamento non mostrato con moved")
	}
	if d := DiffPipelines(a, a); !d.Empty() || d.Count() != 0 {
		t.Error("pipeline uguali")
	}
}

func TestGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git non disponibile")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "p.pipe.yaml")
	if _, err := GitLog(path, 5); err == nil {
		t.Error("fuori da un repository: nessun errore")
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "t@example.org"}, {"config", "user.name", "T"}} {
		if b, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	p := &Pipeline{Version: 1, Name: "uno", Nodes: []*Node{textIn("a", "x")}}
	p.Save(path)
	os.WriteFile(filepath.Join(dir, "env.yml"), []byte("dependencies: [python]\n"), 0o644)
	if st, _, _ := GitStatus(path); st != "untracked" {
		t.Errorf("stato: %q", st)
	}
	if _, err := GitCommitFile(path, ""); err == nil {
		t.Error("commit senza messaggio")
	}
	if _, err := GitCommitFile(path, "primo", filepath.Join(dir, "env.yml")); err != nil {
		t.Fatal(err)
	}
	p.Name = "due"
	p.Save(path)
	if st, _, _ := GitStatus(path); st != "modified" {
		t.Errorf("stato: %q", st)
	}
	GitCommitFile(path, "secondo")
	cs, err := GitLog(path, 10)
	if err != nil || len(cs) != 2 || cs[0].Subject != "secondo" {
		t.Fatalf("%+v %v", cs, err)
	}
	old, err := GitLoad(path, "HEAD~1")
	if err != nil || old.Name != "uno" {
		t.Fatalf("%v %v", old, err)
	}
	// file rinominato: la revisione vecchia si trova con il nome di allora
	exec.Command("git", "-C", dir, "mv", "p.pipe.yaml", "q.pipe.yaml").Run()
	exec.Command("git", "-C", dir, "commit", "-qm", "rinomina").Run()
	if old, err := GitLoad(filepath.Join(dir, "q.pipe.yaml"), cs[1].Hash); err != nil || old.Name != "uno" {
		t.Errorf("dopo il rinomino: %v %v", old, err)
	}
	out, _ := exec.Command("git", "-C", dir, "show", "--stat", "--format=", cs[1].Hash).Output()
	if !strings.Contains(string(out), "env.yml") {
		t.Errorf("file aggiuntivo non nel commit: %s", out)
	}
}

func TestPublishBundlesConda(t *testing.T) {
	base := t.TempDir()
	os.MkdirAll(filepath.Join(base, "proj", "it"), 0o755)
	os.WriteFile(filepath.Join(base, "proj", "environment.yml"), []byte("dependencies: [seqkit]\n"), 0o644)
	os.WriteFile(filepath.Join(base, "proj", "environment.linux-64.lock"), []byte("@EXPLICIT\n"), 0o644)
	os.WriteFile(filepath.Join(base, "proj", "it", "q.pipe.yaml"), []byte(`datapipe: 1
name: q
nodes:
  - id: in
    type: input
    source: text
  - id: s
    type: command
    program: seqkit
    args: [stats]
    conda: ../environment.yml
edges:
  - {from: in.out, to: s.in}
`), 0o644)
	lib := filepath.Join(base, "lib")
	dest, copied, err := PublishModule(filepath.Join(base, "proj", "it", "q.pipe.yaml"), lib, "q", "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(filepath.Join(dest, ModuleFile))
	if err != nil {
		t.Fatal(err)
	}
	conda := p.NodeByID("s").Conda
	if !strings.HasPrefix(conda, "_ext/") || !strings.HasSuffix(conda, "-environment.yml") || p.ModVersion != "0.1.0" {
		t.Fatalf("conda: %q, versione %q", conda, p.ModVersion)
	}
	lock := CondaLockPath(filepath.Join(dest, conda))
	if strings.Contains(lock, "linux-64") {
		if _, err := os.Stat(lock); err != nil {
			t.Errorf("lockfile non copiato: %v (%v)", err, copied)
		}
	}
	if len(copied) != 2 {
		t.Errorf("copiati: %v", copied)
	}
}
