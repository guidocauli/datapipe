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

func TestRunAsArgv(t *testing.T) {
	argv, env := []string{"/bin/id", "-u"}, []string{"A=1"}
	cases := []struct {
		sys  string
		e    RunAs
		want string
	}{
		{OSLinux, RunAs{User: "root", Linux: ElevateOS{Method: "sudo", Flags: []string{"-n"}}}, "sudo -n -- /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, RunAs{User: "backup", Linux: ElevateOS{Method: "sudo"}}, "sudo -u backup -- /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, RunAs{User: "root", Linux: ElevateOS{Method: "doas"}}, "doas -- /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, RunAs{User: "u", Linux: ElevateOS{Method: "run0"}}, "run0 --user=u --chdir=/d /usr/bin/env A=1 /bin/id -u"},
		{OSLinux, RunAs{User: "root", Linux: ElevateOS{Method: "pkexec"}}, `pkexec /bin/sh -c cd -- "$1" && shift && exec "$@" pns-runas /d /usr/bin/env A=1 /bin/id -u`},
		{OSMacOS, RunAs{User: "root", MacOS: ElevateOS{Method: "sudo"}}, "sudo -- /usr/bin/env A=1 /bin/id -u"},
		{OSWindows, RunAs{User: "adm", Windows: ElevateOS{Method: "gsudo", Flags: []string{"--direct"}}}, "gsudo -u adm --direct /bin/id -u"},
		{OSWindows, RunAs{User: "root", Windows: ElevateOS{Method: "sudo"}}, "sudo /bin/id -u"},
	}
	for _, c := range cases {
		got, err := RunAsArgv(c.sys, &c.e, argv, env, "/d", t.TempDir())
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s %+v: %v %q", c.sys, c.e, err, strings.Join(got, " "))
		}
	}
	got, err := RunAsArgv(OSMacOS, &RunAs{User: "web", MacOS: ElevateOS{Method: "osascript"}}, []string{"/bin/echo", `a"b\c`}, nil, "/d", t.TempDir())
	if err != nil || got[0] != "/bin/sh" || len(got) != 9 || !strings.Contains(got[8], `with administrator privileges`) ||
		!strings.Contains(got[8], `'a\"b\\c'`) || !strings.Contains(got[8], `/usr/bin/sudo -u 'web'`) {
		t.Fatalf("%v %q", err, got)
	}
	if _, err := RunAsArgv(OSMacOS, &RunAs{User: "root", MacOS: ElevateOS{Method: "pkexec"}}, argv, nil, "/d", ""); err == nil {
		t.Error("pkexec su macOS")
	}
	if _, err := RunAsArgv(OSWindows, &RunAs{User: "altro", Windows: ElevateOS{Method: "sudo"}}, argv, nil, "/d", ""); err == nil {
		t.Error("sudo di Windows con un utente")
	}
}

// L'utente del nodo prevale su quello del progetto, i metodi si ereditano.
func TestEffectiveRunAs(t *testing.T) {
	c := cmd("c", "true")
	p := &Pipeline{Settings: &Settings{}, Nodes: []*Node{c, textIn("a", "x")}}
	if p.EffectiveRunAs(c) != nil || p.SwitchesUser(c) != nil {
		t.Fatal("senza impostazioni gira con l'utente attuale")
	}
	p.Settings.RunAs = &RunAs{User: "svc", Linux: ElevateOS{Method: "sudo", Flags: []string{"-n"}}}
	e := p.EffectiveRunAs(c)
	if e == nil || e.User != "svc" || e.Linux.Method != "sudo" || e.MacOS.Method != "osascript" || e.Windows.Method != "gsudo" {
		t.Fatalf("%+v", e)
	}
	if p.EffectiveRunAs(p.Nodes[1]) != nil {
		t.Error("un Input di testo non esegue programmi")
	}
	c.RunAs = &RunAs{User: "root", Linux: ElevateOS{Method: "pkexec"}}
	if e := p.EffectiveRunAs(c); e.User != "root" || e.Linux.Method != "pkexec" {
		t.Fatalf("%+v", e)
	}
	c.RunAs = &RunAs{} // nodo senza utente: quello del progetto
	if e := p.EffectiveRunAs(c); e.User != "svc" || !e.Linux.NonInteractive() {
		t.Fatalf("%+v", e)
	}
	c.RunAs = &RunAs{User: CurrentUser()}
	if p.SwitchesUser(c) != nil {
		t.Error("l'utente attuale non richiede un cambio")
	}
	if RequiredFormat(p) != 5 {
		t.Error("formato")
	}
}

// fakeRunAs mette nel PATH un "sudo" e un "pkexec" che eseguono il comando
// con l'utente attuale, lasciando traccia.
func fakeRunAs(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("solo Unix")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	sudo := "#!/bin/sh\necho \"sudo $*\" >> \"" + log + "\"\nwhile [ \"$1\" != \"--\" ]; do shift; done\nshift\nexec \"$@\"\n"
	pkexec := "#!/bin/sh\necho \"pkexec $*\" >> \"" + log + "\"\n[ \"$1\" = --user ] && shift 2\ncd /\nexec \"$@\"\n"
	os.WriteFile(filepath.Join(bin, "sudo"), []byte(sudo), 0o755)
	os.WriteFile(filepath.Join(bin, "pkexec"), []byte(pkexec), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestRunAsRun(t *testing.T) {
	if HostOS() != OSLinux {
		t.Skip("metodi di Linux")
	}
	log := fakeRunAs(t)
	for _, c := range []struct {
		method  string
		flags   []string
		preview bool
	}{{"sudo", []string{"-n"}, true}, {"pkexec", nil, false}} {
		os.Remove(log)
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "dati.txt"), []byte("ok\n"), 0o644)
		n := &Node{ID: "c", Type: TypeScript, Lang: "bash", Code: `cat dati.txt; echo "$PROVA $PNS_CPUS"; tr a-z A-Z`,
			Env: map[string]string{"PROVA": "{var:v}"}}
		p := &Pipeline{Dir: dir, Vars: []Var{{Name: "v", Value: "valore"}}, Nodes: []*Node{textIn("a", "riga\n"), n},
			Edges:    []Edge{{"a.out", "c.in"}},
			Settings: &Settings{RunAs: &RunAs{User: otherUser(), Linux: ElevateOS{Method: c.method, Flags: c.flags}}}}
		outs := run(t, p, Options{Mode: ModeSample})
		ran := outs["c"].Result.Status == StOK
		if ran != c.preview {
			t.Fatalf("%s: eseguito nell'anteprima: %v (%s)", c.method, ran, outs["c"].Result.Message)
		}
		if !c.preview {
			if _, err := os.Stat(log); err == nil {
				t.Fatalf("%s: richiesta nell'anteprima", c.method)
			}
		}
		outs = run(t, p, Options{Mode: ModeFull, RunEffects: true})
		if got := data(outs["c"], "out"); got != "ok\nvalore 1\nRIGA\n" {
			t.Fatalf("%s: %q %s", c.method, got, outs["c"].Result.Message)
		}
		b, _ := os.ReadFile(log)
		if !strings.HasPrefix(string(b), c.method+" ") {
			t.Fatalf("%s non usato: %q", c.method, b)
		}
		// il nodo indica l'utente attuale: nessun cambio
		os.Remove(log)
		n.RunAs = &RunAs{User: CurrentUser()}
		run(t, p, Options{Mode: ModeFull, RunEffects: true})
		if _, err := os.Stat(log); err == nil {
			t.Fatalf("%s usato per l'utente attuale", c.method)
		}
		n.RunAs = nil
	}
}

func TestRunAsExports(t *testing.T) {
	if HostOS() != OSLinux {
		t.Skip("metodi di Linux")
	}
	log := fakeRunAs(t)
	dir := t.TempDir()
	c := cmd("c", "tr", "a-z", "A-Z")
	c.Env = map[string]string{"X": "1"}
	c.RunAs = &RunAs{User: otherUser(), Linux: ElevateOS{Method: "sudo", Flags: []string{"-n"}}}
	p := &Pipeline{Dir: dir, Nodes: []*Node{textIn("a", "abc\n"), c}, Edges: []Edge{{"a.out", "c.in"}}}
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sh, `AS_c=(sudo -u `) || !strings.Contains(sh, `"${AS_c[@]}"`) {
		t.Fatalf("export bash senza Esegui come:\n%s", sh)
	}
	f := filepath.Join(dir, "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	got, err := exec.Command("bash", f).CombinedOutput()
	if err != nil || string(got) != "ABC\n" {
		t.Fatalf("%v %q", err, got)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "-n --") {
		t.Fatalf("sudo non usato dall'export: %q", b)
	}
	if _, err := exec.LookPath("python3"); err == nil {
		os.Remove(log)
		out, err := pyRun(t, p)
		if err != nil || out != "ABC\n" {
			t.Fatalf("python: %v %q", err, out)
		}
		if b, _ := os.ReadFile(log); !strings.Contains(string(b), "-n --") {
			t.Fatalf("sudo non usato dall'export Python: %q", b)
		}
	}
	if _, err := ExportCWL(p, "t"); err == nil {
		t.Error("CWL con Esegui come")
	}
	c.Conda = "env.yml"
	if _, err := ExportBash(p, "t"); err == nil {
		t.Error("export bash con conda ed Esegui come")
	}
	c.Conda = ""
	c.RunAs.User = "nessuno-pns"
	c.RunAs.Linux.Method = "doas"
	if probs := Check(p); !strings.Contains(strings.Join(probs, "\n"), "doas") {
		t.Errorf("doas mancante non segnalato: %v", probs)
	}
}

func TestRunAsFormat(t *testing.T) {
	dir := t.TempDir()
	c := cmd("c", "true")
	c.RunAs = &RunAs{User: otherUser(), Windows: ElevateOS{Method: "gsudo", Flags: []string{"--direct"}}}
	p := &Pipeline{Dir: dir, Nodes: []*Node{c}, Settings: &Settings{RunAs: &RunAs{User: "svc"}}}
	f := filepath.Join(dir, "x.pipe.yaml")
	if err := p.Save(f); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if !strings.Contains(string(b), "pipenode: 5") || strings.Count(string(b), "run_as:") != 2 {
		t.Fatalf("%s", b)
	}
	if unk := UnknownFields(b); len(unk) > 0 {
		t.Fatalf("campi sconosciuti: %v", unk)
	}
	q, err := Load(f)
	if err != nil || q.Nodes[0].RunAs == nil || q.Nodes[0].RunAs.Windows.Flags[0] != "--direct" || q.Settings.RunAs.User != "svc" {
		t.Fatalf("%v %+v", err, q.Nodes[0].RunAs)
	}
	if progs := strings.Join(q.Programs(), "\n"); !strings.Contains(progs, "⚠") {
		t.Errorf("cambio di utente non segnalato: %s", progs)
	}
}

// otherUser è un utente diverso da quello che esegue i test (che può essere root).
func otherUser() string {
	if CurrentUser() == RootUser {
		return "pns-altro"
	}
	return RootUser
}
