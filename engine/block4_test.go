// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSSH simula ssh: scarta le opzioni e l'host ed esegue il comando remoto con sh.
func fakeSSH(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "fakessh")
	os.WriteFile(f, []byte(`#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in
    -o) shift 2 ;;
    --) shift; break ;;
    *) echo "$1" >> "$(dirname "$0")/hosts"; shift ;;
  esac
done
exec sh -c "$1"
`), 0o755)
	return f
}

func TestSSHNode(t *testing.T) {
	ssh := fakeSSH(t)
	p := &Pipeline{Vars: []Var{{Name: "pat", Value: "b"}},
		Nodes: []*Node{textIn("a", "a 1\nb 2\nb 3\n"),
			{ID: "g", Type: TypeCommand, Program: "grep", Args: []string{"{var:pat} [0-9]"}, Host: "user@pve01.example.org", SSHCommand: ssh},
			{ID: "s", Type: TypeScript, Lang: "sh", Code: "wc -l | tr -d ' '; echo \"$1\"\n", Args: []string{"it's ok"}, Host: "pve02", SSHCommand: ssh}},
		Edges: []Edge{{"a.out", "g.in"}, {"g.out", "s.in"}}}
	outs := run(t, p, Options{})
	if got := data(outs["g"], "out"); got != "b 2\nb 3\n" {
		t.Fatalf("comando remoto: %q %s", got, outs["g"].Result.Message)
	}
	if got := data(outs["s"], "out"); got != "2\nit's ok\n" {
		t.Fatalf("script remoto: %q %s %v", got, outs["s"].Result.Message, outs["s"].Result.Err)
	}
	hosts, _ := os.ReadFile(filepath.Join(filepath.Dir(ssh), "hosts"))
	if !strings.Contains(string(hosts), "user@pve01.example.org") || !strings.Contains(string(hosts), "pve02") {
		t.Fatalf("host: %q", hosts)
	}
}

func TestContainerArgv(t *testing.T) {
	dir := t.TempDir()
	rt := filepath.Join(dir, "podman")
	os.WriteFile(rt, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	r := &Runner{p: &Pipeline{Dir: "/srv/pipe"}, vars: map[string]string{"v": "3"}}
	n := &Node{ID: "c", Type: TypeCommand, Program: "head", Args: []string{"-n", "{var:v}", "{in}", "{dir}/x"}, Container: "alpine:3.20", Runtime: rt}
	tmp := t.TempDir()
	argv, err := r.buildArgv(n, false, tmp, map[string]string{"in": filepath.Join(tmp, "in"), "tmp": tmp})
	if err != nil {
		t.Fatal(err)
	}
	j := strings.Join(argv, " ")
	for _, want := range []string{"run --rm -i --network=none", "-v " + tmp + ":/pd", "-v /srv/pipe:/work:ro", "-w /work", "alpine:3.20 head -n 3 /pd/in /work/x"} {
		if !strings.Contains(j, want) {
			t.Errorf("manca %q in %s", want, j)
		}
	}
	n.Type, n.Lang, n.Code, n.Args = TypeScript, "python", "print(1)\n", nil
	argv, _ = r.buildArgv(n, true, tmp, map[string]string{"tmp": tmp})
	if j := strings.Join(argv, " "); !strings.HasSuffix(j, "alpine:3.20 python3 /pd/script.py") {
		t.Fatalf("script: %s", j)
	}
	if b, _ := os.ReadFile(filepath.Join(tmp, "script.py")); string(b) != "print(1)\n" {
		t.Fatal("script non scritto")
	}
}

func TestExportSSH(t *testing.T) {
	ssh := fakeSSH(t)
	p := &Pipeline{Dir: t.TempDir(), Vars: []Var{{Name: "pat", Value: "b"}},
		Nodes: []*Node{textIn("a", "a 1\nb 2\nb 3\n"),
			{ID: "g", Type: TypeCommand, Program: "grep", Args: []string{"{var:pat} [0-9]"}, Host: "h1", SSHCommand: ssh},
			{ID: "s", Type: TypeScript, Lang: "sh", Code: "wc -l | tr -d ' '; echo \"$1\"\n", Args: []string{"it's {var:pat}"}, Host: "h2", SSHCommand: ssh}},
		Edges: []Edge{{"a.out", "g.in"}, {"g.out", "s.in"}}}
	outs := run(t, p, Options{Mode: ModeFull})
	want := data(outs["s"], "out")
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	got, err := exec.Command("bash", f).CombinedOutput()
	if err != nil || string(got) != want || want != "2\nit's b\n" {
		t.Fatalf("%v script %q motore %q\n%s", err, got, want, sh)
	}
}

func copyExamples(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range names {
		b, err := os.ReadFile(filepath.Join("..", "examples", "it", f))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f), b, 0o644)
	}
	return dir
}

func TestExportSteps(t *testing.T) {
	dir := copyExamples(t, "confronto-config.pipe.yaml", "accessi-falliti.pipe.yaml", "auth-esempio.log")
	for _, name := range []string{"confronto-config.pipe.yaml", "accessi-falliti.pipe.yaml"} {
		p, err := Load(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		outs := run(t, p, Options{Mode: ModeFull, RunEffects: true})
		for _, format := range []string{FormatMake, FormatSnakemake, FormatDAGMan} {
			files, err := ExportSteps(p, "t", format)
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			if err := WriteSteps(files, out); err != nil {
				t.Fatal(err)
			}
			// Esegue i passi in ordine topologico, come farebbe l'orchestratore.
			order, _ := p.Validate()
			if format == FormatMake {
				if _, err := exec.LookPath("make"); err == nil {
					if b, err := exec.Command("make", "-C", out, "-s", "-j2").CombinedOutput(); err != nil {
						t.Fatalf("make: %v\n%s", err, b)
					}
				} else {
					format = "manuale"
				}
			}
			if format != FormatMake {
				for _, n := range order {
					cmd := exec.Command("bash", filepath.Join(out, "steps", n.ID+".sh"))
					if b, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("%s passo %s: %v\n%s\n%s", format, n.ID, err, b, files["steps/"+n.ID+".sh"])
					}
				}
			}
			for _, n := range order {
				oc := outs[n.ID]
				if oc.Outputs == nil || oc.Outputs["out"] == nil || n.Type == TypeCondition {
					continue
				}
				got, _ := os.ReadFile(filepath.Join(out, "work", n.ID+".out"))
				if string(got) != string(oc.Outputs["out"].Data) {
					t.Errorf("%s/%s nodo %s: %q, motore %q", name, format, n.ID, got, oc.Outputs["out"].Data)
				}
			}
		}
	}
	files, _ := ExportSteps(&Pipeline{Nodes: []*Node{textIn("a", "x"), cmd("b", "cat")}, Edges: []Edge{{"a.out", "b.in"}}}, "t", FormatDAGMan)
	if !strings.Contains(files["pipeline.dag"], "PARENT a CHILD b") || !strings.Contains(files["jobs/b.sub"], "arguments               = steps/b.sh") {
		t.Fatalf("%s", files["pipeline.dag"])
	}
}

func TestMailSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		rd := bufio.NewReader(c)
		fmt.Fprint(c, "220 test\r\n")
		var data strings.Builder
		inData := false
		for {
			l, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if l == ".\r\n" {
					inData = false
					fmt.Fprint(c, "250 ok\r\n")
					got <- data.String()
					continue
				}
				data.WriteString(l)
				continue
			}
			switch {
			case strings.HasPrefix(l, "EHLO"), strings.HasPrefix(l, "HELO"):
				fmt.Fprint(c, "250 test\r\n")
			case strings.HasPrefix(l, "DATA"):
				inData = true
				fmt.Fprint(c, "354 go\r\n")
			case strings.HasPrefix(l, "QUIT"):
				fmt.Fprint(c, "221 bye\r\n")
				return
			default:
				fmt.Fprint(c, "250 ok\r\n")
			}
		}
	}()
	p := &Pipeline{Name: "Prova", Nodes: []*Node{textIn("a", "x"), cmd("b", "sh", "-c", "exit 4")}, Edges: []Edge{{"a.out", "b.in"}}}
	outs := run(t, p, Options{})
	sum := Summarize(p, "prova.pipe.yaml", ModeFull, time.Now(), outs, nil)
	if sum.OK() || sum.Failed != 1 {
		t.Fatalf("%+v", sum)
	}
	cfg := MailConfig{To: []string{"guido.cauli@gmail.com"}, From: "pd@localhost", SMTP: ln.Addr().String(), Version: "t"}
	if err := SendMail(cfg, sum); err != nil {
		t.Fatal(err)
	}
	msg := <-got
	if subj := sum.Subject(); !strings.Contains(msg, "Subject: "+mimeWord(subj)) || subj != "PipeNode Studio: Prova — 1 nodo con errori" {
		t.Errorf("oggetto %q", subj)
	}
	for _, want := range []string{"ERRORE", "PipeNode Studio t — Guido Cauli <guido.cauli@gmail.com>"} {
		if !strings.Contains(msg, want) {
			t.Errorf("manca %q in:\n%s", want, msg)
		}
	}
	// Solo errori: un'esecuzione riuscita non invia nulla (nessun server in ascolto).
	cfg.OnlyErr, cfg.SMTP = true, "127.0.0.1:1"
	okSum := RunSummary{Pipeline: "x"}
	if err := SendMail(cfg, okSum); err != nil {
		t.Fatal(err)
	}
}

func TestWatcherAndSchedule(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "vecchio.log"), []byte("a"), 0o644)
	w := NewWatcher(dir, "*.log")
	if r := w.Poll(); len(r) != 0 {
		t.Fatalf("file preesistente segnalato: %v", r)
	}
	os.WriteFile(filepath.Join(dir, "nuovo.log"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(dir, "altro.txt"), []byte("c"), 0o644)
	if r := w.Poll(); len(r) != 0 {
		t.Fatal("file segnalato prima di essere stabile")
	}
	if r := w.Poll(); len(r) != 1 || filepath.Base(r[0]) != "nuovo.log" {
		t.Fatalf("%v", r)
	}
	if r := w.Poll(); len(r) != 0 {
		t.Fatal("file segnalato due volte")
	}
	svc, tmr, cron, err := ScheduleUnits("/usr/bin/pipenode", "/srv/p 1.pipe.yaml", "Prova", "hourly", nil)
	if err != nil || !strings.Contains(svc, `ExecStart=/usr/bin/pipenode run "/srv/p 1.pipe.yaml" -q`) || !strings.Contains(tmr, "OnCalendar=hourly") || !strings.HasPrefix(cron, "0 * * * *") {
		t.Fatalf("%v\n%s\n%s\n%s", err, svc, tmr, cron)
	}
}
