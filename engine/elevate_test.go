// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestElevateArgv(t *testing.T) {
	argv, env := []string{"/bin/id", "-u"}, []string{"A=1"}
	cases := []struct {
		os   string
		e    Elevate
		want string
	}{
		{OSLinux, Elevate{Linux: ElevateOS{Method: "sudo", Flags: []string{"-n"}}}, "sudo -n -- /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, Elevate{Linux: ElevateOS{Method: "sudo"}, User: "backup"}, "sudo -u backup -- /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, Elevate{Linux: ElevateOS{Method: "doas"}}, "doas -- /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, Elevate{Linux: ElevateOS{Method: "run0"}, User: "u"}, "run0 --user=u --chdir=/d /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, Elevate{Linux: ElevateOS{Method: "pkexec"}}, `pkexec /bin/sh -c cd -- "$1" && shift && exec "$@" pns-elevate /d /usr/bin/env A=1 /bin/id -u`},
		{OSMacOS, Elevate{MacOS: ElevateOS{Method: "sudo"}}, "sudo -- /usr/bin/env A=1 /bin/id -u"},
		{OSWindows, Elevate{Windows: ElevateOS{Method: "gsudo", Flags: []string{"--direct"}}, User: "adm"}, "gsudo -u adm --direct /bin/id -u"},
		{OSWindows, Elevate{Windows: ElevateOS{Method: "sudo"}}, "sudo /bin/id -u"},
	}
	for _, c := range cases {
		got, err := ElevateArgv(c.os, &c.e, argv, env, "/d", t.TempDir())
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s %+v: %v %q", c.os, c.e, err, strings.Join(got, " "))
		}
	}
	// osascript: script sh con i file di scambio e AppleScript quotato
	got, err := ElevateArgv(OSMacOS, &Elevate{MacOS: ElevateOS{Method: "osascript"}}, []string{"/bin/echo", `a"b\c`}, nil, "/d", t.TempDir())
	if err != nil || got[0] != "/bin/sh" || len(got) != 9 || !strings.Contains(got[8], `with administrator privileges`) ||
		!strings.Contains(got[8], `'a\"b\\c'`) {
		t.Fatalf("%v %q", err, got)
	}
	// metodi non previsti per il sistema
	if _, err := ElevateArgv(OSMacOS, &Elevate{MacOS: ElevateOS{Method: "pkexec"}}, argv, nil, "/d", ""); err == nil {
		t.Error("pkexec su macOS")
	}
	n := &Node{Elevate: &Elevate{Linux: ElevateOS{Method: "sudo"}}}
	if ElevateCheck(n, OSWindows) == nil {
		t.Error("metodo mancante per Windows non segnalato")
	}
	n.Host = "x"
	if ElevateCheck(n, OSLinux) == nil {
		t.Error("elevazione con SSH")
	}
}

// fakeElevator mette nel PATH un "sudo" e un "pkexec" che eseguono il
// comando senza privilegi (come farebbero con root), lasciando traccia.
func fakeElevator(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("solo Unix")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	sudo := `#!/bin/sh
echo "sudo $*" >> "` + log + `"
while [ "$1" != "--" ]; do shift; done
shift
exec "$@"
`
	pkexec := `#!/bin/sh
echo "pkexec $*" >> "` + log + `"
cd /
exec "$@"
`
	os.WriteFile(filepath.Join(bin, "sudo"), []byte(sudo), 0o755)
	os.WriteFile(filepath.Join(bin, "pkexec"), []byte(pkexec), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestElevateRun(t *testing.T) {
	if HostOS() != OSLinux {
		t.Skip("metodi di Linux")
	}
	log := fakeElevator(t)
	for _, method := range []string{"sudo", "pkexec"} {
		os.Remove(log)
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "dati.txt"), []byte("ok\n"), 0o644)
		c := &Node{ID: "c", Type: TypeScript, Lang: "bash", Code: `cat dati.txt; echo "$PROVA $PNS_CPUS"; tr a-z A-Z`,
			Env: map[string]string{"PROVA": "{var:v}"}, Elevate: &Elevate{Linux: ElevateOS{Method: method}}}
		p := &Pipeline{Dir: dir, Vars: []Var{{Name: "v", Value: "valore"}}, Nodes: []*Node{textIn("a", "riga\n"), c},
			Edges: []Edge{{"a.out", "c.in"}}}
		// nell'anteprima il nodo elevato non gira
		outs := run(t, p, Options{Mode: ModeSample})
		if st := outs["c"].Result.Status; st == StOK {
			t.Fatalf("%s: nodo elevato eseguito nell'anteprima", method)
		}
		if _, err := os.Stat(log); err == nil {
			t.Fatalf("%s: elevazione chiesta nell'anteprima", method)
		}
		outs = run(t, p, Options{Mode: ModeFull, RunEffects: true})
		if got := data(outs["c"], "out"); got != "ok\nvalore 1\nRIGA\n" {
			t.Fatalf("%s: %q %s", method, got, outs["c"].Result.Message)
		}
		b, _ := os.ReadFile(log)
		if !strings.HasPrefix(string(b), method+" ") {
			t.Fatalf("%s non usato: %q", method, b)
		}
		if RequiredFormat(p) != 5 {
			t.Error("formato")
		}
	}
}

func TestElevateExports(t *testing.T) {
	if HostOS() != OSLinux {
		t.Skip("metodi di Linux")
	}
	log := fakeElevator(t)
	dir := t.TempDir()
	c := cmd("c", "tr", "a-z", "A-Z")
	c.Env = map[string]string{"X": "1"}
	c.Elevate = &Elevate{Linux: ElevateOS{Method: "sudo", Flags: []string{"-n"}}, User: "root"}
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "abc\n"), c}, Edges: []Edge{{"a.out", "c.in"}}}
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sh, "sudo -u root -n -- /usr/bin/env PNS_CPUS=\"$PNS_CPUS\" DATAPIPE_CPUS=\"$DATAPIPE_CPUS\" X=") {
		t.Fatalf("export bash senza elevazione:\n%s", sh)
	}
	f := filepath.Join(dir, "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	got, err := exec.Command("bash", f).CombinedOutput()
	if err != nil || string(got) != "ABC\n" {
		t.Fatalf("%v %q", err, got)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "sudo -u root -n --") {
		t.Fatalf("sudo non usato dall'export: %q", b)
	}
	if _, err := exec.LookPath("python3"); err == nil {
		os.Remove(log)
		out, err := pyRun(t, p)
		if err != nil || out != "ABC\n" {
			t.Fatalf("python: %v %q", err, out)
		}
		if b, _ := os.ReadFile(log); !strings.Contains(string(b), "sudo -u root -n --") {
			t.Fatalf("sudo non usato dall'export Python: %q", b)
		}
	}
	if _, err := ExportCWL(p, "t"); err == nil {
		t.Error("CWL con nodo elevato")
	}
	c.Conda = "env.yml"
	if _, err := ExportBash(p, "t"); err == nil {
		t.Error("export bash con conda ed elevazione")
	}
	c.Conda = ""
	// verifica: metodo assente dal PATH
	c.Elevate.Linux.Method = "doas"
	if probs := Check(p); !strings.Contains(strings.Join(probs, "\n"), "doas") {
		t.Errorf("doas mancante non segnalato: %v", probs)
	}
}

func TestElevateFormat(t *testing.T) {
	dir := t.TempDir()
	c := cmd("c", "true")
	c.Elevate = &Elevate{Linux: ElevateOS{Method: "pkexec"}, MacOS: ElevateOS{Method: "osascript"}, Windows: ElevateOS{Method: "gsudo", Flags: []string{"--direct"}}}
	p := &Pipeline{Dir: dir, Nodes: []*Node{c}}
	f := filepath.Join(dir, "x.pipe.yaml")
	if err := p.Save(f); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if !strings.Contains(string(b), "pipenode: 5") || !strings.Contains(string(b), "elevate:") {
		t.Fatalf("%s", b)
	}
	if unk := UnknownFields(b); len(unk) > 0 {
		t.Fatalf("campi sconosciuti: %v", unk)
	}
	q, err := Load(f)
	if err != nil || q.Nodes[0].Elevate == nil || q.Nodes[0].Elevate.Windows.Flags[0] != "--direct" {
		t.Fatalf("%v %+v", err, q.Nodes[0].Elevate)
	}
	progs := strings.Join(q.Programs(), "\n")
	if !strings.Contains(progs, "⚠") {
		t.Errorf("elevazione non segnalata tra i programmi: %s", progs)
	}
}
