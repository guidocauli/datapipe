// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
	"github.com/zalando/go-keyring"
)

func TestSecrets(t *testing.T) {
	keyring.MockInit()
	p := &Pipeline{Dir: t.TempDir(), Vars: []Var{{Name: "token", Secret: true}},
		Nodes: []*Node{cmd("e", "echo", "chiave={var:token}")}}
	if _, err := Run(nil2(), p, Options{}, nil); err == nil || !strings.Contains(err.Error(), "PNS_SECRET_TOKEN") {
		t.Fatalf("segreto mancante non segnalato: %v", err)
	}
	if err := SetSecret("token", "s3greto-123"); err != nil {
		t.Fatal(err)
	}
	outs := run(t, p, Options{})
	if data(outs["e"], "out") != "chiave=s3greto-123\n" {
		t.Fatalf("dati: %q", data(outs["e"], "out"))
	}
	if strings.Contains(outs["e"].Result.Out.Text, "s3greto") {
		t.Fatalf("segreto visibile nell'anteprima: %q", outs["e"].Result.Out.Text)
	}
	t.Setenv("PNS_SECRET_TOKEN", "da-env")
	outs = run(t, p, Options{})
	if data(outs["e"], "out") != "chiave=da-env\n" {
		t.Fatal("l'ambiente non ha la precedenza")
	}
	p.Vars[0].Value = "non-salvare"
	b, _ := p.Marshal()
	if strings.Contains(string(b), "non-salvare") || !strings.Contains(string(b), "secret: true") {
		t.Fatalf("segreto nel file:\n%s", b)
	}
	sh, _ := ExportBash(p, "t")
	if !strings.Contains(sh, "V_token=${token:?") {
		t.Fatal(sh)
	}
}

func TestSandbox(t *testing.T) {
	if err := SandboxAvailable(); err != nil {
		t.Skip(err)
	}
	if out, err := exec.Command("bwrap", "--ro-bind", "/", "/", "--unshare-net", "true").CombinedOutput(); err != nil {
		t.Skipf("bwrap non utilizzabile qui: %s", out)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "scritto")
	p := &Pipeline{Dir: dir, Settings: &Settings{Sandbox: "preview"},
		Nodes: []*Node{textIn("a", "x\n"),
			{ID: "w", Type: TypeScript, Lang: "sh", Code: "cat; touch " + target + " 2>/dev/null && echo scritto || echo bloccato\n"}},
		Edges: []Edge{{"a.out", "w.in"}}}
	outs := run(t, p, Options{Mode: ModeSample})
	if got := data(outs["w"], "out"); got != "x\nbloccato\n" {
		t.Fatalf("anteprima: %q %s %q", got, outs["w"].Result.Message, outs["w"].Result.Err.Text)
	}
	outs = run(t, p, Options{Mode: ModeFull})
	if got := data(outs["w"], "out"); got != "x\nscritto\n" {
		t.Fatalf("run completo: %q", got)
	}
}

func TestProvenance(t *testing.T) {
	dir := copyExamples(t, "accessi-falliti.pipe.yaml", "auth-esempio.log")
	p, _ := Load(filepath.Join(dir, "accessi-falliti.pipe.yaml"))
	start := time.Now()
	outs, err := Run(nil2(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := Record(p, filepath.Join(dir, "accessi-falliti.pipe.yaml"), ModeFull, "t", start, outs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || len(rec.Nodes) != 7 || rec.FileSHA256 == "" {
		t.Fatalf("%+v", rec)
	}
	var grep NodeRecord
	for _, n := range rec.Nodes {
		if n.ID == "n2" {
			grep = n
		}
	}
	if !strings.Contains(grep.Version, "grep") || grep.Outputs["out"].SHA256 == "" || grep.Inputs["in"] != "n1.out" {
		t.Fatalf("nodo grep: %+v", grep)
	}
	runs, err := ListRuns(dir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("%v %v", runs, err)
	}
	b, err := runs[0].SavedOutput("n4", "out")
	if err != nil || string(b) != string(outs["n4"].Outputs["out"].Data) {
		t.Fatalf("output salvato: %v", err)
	}
	if bad := runs[0].Verify(); len(bad) != 0 {
		t.Fatal(bad)
	}
	os.WriteFile(filepath.Join(runs[0].Dir, "outputs", "n4.out"), []byte("manomesso"), 0o644)
	if bad := runs[0].Verify(); len(bad) != 1 {
		t.Fatal("manomissione non rilevata")
	}
	if _, err := os.Stat(filepath.Join(runs[0].Dir, "pipeline.pipe.yaml")); err != nil {
		t.Fatal(err)
	}
}

func nil2() contextT { return backgroundCtx() }

// I testi tradotti inseriti negli script esportati non devono romperne la sintassi.
func TestExportTranslatedSyntax(t *testing.T) {
	p := &Pipeline{Dir: t.TempDir(), Vars: []Var{{Name: "tok", Secret: true}},
		Nodes: []*Node{textIn("a", "x\n"), {ID: "s", Type: TypeScript, Lang: "sh", Code: "cat; echo \"$1\"\n", Args: []string{"{var:tok}"}, Parallel: 2}},
		Edges: []Edge{{"a.out", "s.in"}}}
	defer i18n.SetLang(i18n.Italian)
	for _, l := range i18n.Langs() {
		i18n.SetLang(l)
		sh, err := ExportBash(p, "t")
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "x.sh")
		os.WriteFile(f, []byte(sh), 0o755)
		if out, err := exec.Command("bash", "-n", f).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", l, err, out)
		}
		cmd := exec.Command("bash", f)
		cmd.Env = append(os.Environ(), "tok=segreto")
		if out, err := cmd.Output(); err != nil || string(out) != "x\nsegreto\n" {
			t.Fatalf("%s: %v %q", l, err, out)
		}
		files, err := ExportSteps(p, "t", FormatMake)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		WriteSteps(files, dir)
		for _, st := range []string{"a", "s"} {
			if out, err := exec.Command("bash", "-n", filepath.Join(dir, "steps", st+".sh")).CombinedOutput(); err != nil {
				t.Fatalf("%s passo %s: %v %s", l, st, err, out)
			}
		}
	}
}

// Un messaggio di errore dell'opzione non è una versione (dash: "sh: 0: Illegal option --").
func TestToolVersionErrors(t *testing.T) {
	for _, s := range []string{"/usr/bin/sh: 0: Illegal option --", "grep: invalid option -- 'V'", "Usage: foo [opts]"} {
		if !badVersionOut.MatchString(s) {
			t.Errorf("non riconosciuto come errore: %q", s)
		}
	}
	if v := toolVersion("sh"); badVersionOut.MatchString(v) {
		t.Errorf("versione di sh: %q", v)
	}
}
