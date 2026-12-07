// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sshFilesPipeline(ssh string) *Pipeline {
	return &Pipeline{Vars: []Var{{Name: "n", Value: "2"}},
		Nodes: []*Node{textIn("a", "c\na\nb\n"), textIn("b", "a\nb\nx\n"),
			// due input come file e output su {out}
			{ID: "d", Type: TypeCommand, Program: "sh", Args: []string{"-c", `comm -12 "$1" "$2" > "$3"; echo "$PD_X $PNS_CPUS" >&2`, "x", "{in}", "{in2}", "{out}"},
				Input: "file", Output: "file", Inputs: 2, Env: map[string]string{"PD_X": "v{var:n}"}, CPUs: 3, Host: "h1", SSHCommand: ssh},
			// script con {in} e stdin insieme
			{ID: "s", Type: TypeScript, Lang: "sh", Code: "cat; wc -l < \"$1\" | tr -d ' '\n", Args: []string{"{in}"}, Host: "h2", SSHCommand: ssh},
			// codice d'uscita remoto
			{ID: "e", Type: TypeCommand, Program: "sh", Args: []string{"-c", "cat {in} >/dev/null; exit 3"}, OkCodes: []int{0}, Host: "h3", SSHCommand: ssh}},
		Edges: []Edge{{"a.out", "d.in"}, {"b.out", "d.in2"}, {"d.out", "s.in"}, {"a.out", "e.in"}}}
}

func TestSSHFiles(t *testing.T) {
	ssh := fakeSSH(t)
	p := sshFilesPipeline(ssh)
	// comm vuole input ordinati: il primo non lo è, si ordina prima con un nodo locale
	p.Nodes[0].Text = "a\nb\nc\n"
	outs := run(t, p, Options{Mode: ModeFull})
	if got := data(outs["d"], "out"); got != "a\nb\n" {
		t.Fatalf("d: %q %s %v", got, outs["d"].Result.Message, outs["d"].Result.Err)
	}
	if got := strings.TrimSpace(data(outs["d"], "err")); got != "v2 3" {
		t.Fatalf("env remoto: %q", got)
	}
	if got := data(outs["s"], "out"); got != "a\nb\n2\n" {
		t.Fatalf("s: %q %s %v", got, outs["s"].Result.Message, outs["s"].Result.Err)
	}
	if r := outs["e"].Result; r.Status != StError || r.ExitCode != 3 {
		t.Fatalf("e: %+v", r)
	}
	// Nessuna cartella remota rimasta.
	if m, _ := filepath.Glob("/tmp/pipenode-[0-9a-f]*[0-9a-f]"); len(m) > 0 {
		for _, d := range m {
			if st, err := os.Stat(d); err == nil && st.IsDir() && len(filepath.Base(d)) == len("pipenode-")+16 {
				t.Errorf("cartella remota non rimossa: %s", d)
			}
		}
	}

	// Export bash: stesso risultato.
	p.Nodes = p.Nodes[:4]
	p.Edges = p.Edges[:3]
	p.Dir = t.TempDir()
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	got, err := exec.Command("bash", f).Output()
	if err != nil || string(got) != "a\nb\n2\n" {
		t.Fatalf("export: %v %q\n%s", err, got, sh)
	}
}

func TestSSHFilesFailures(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "ssh")
	os.WriteFile(broken, []byte("#!/bin/sh\ncat >/dev/null; echo 'ssh: connect to host h1: Connection refused' >&2; exit 255\n"), 0o755)
	p := sshFilesPipeline(broken)
	outs := run(t, p, Options{})
	r := outs["d"].Result
	if r.Status != StError || !strings.Contains(r.Message, "255") || r.Err == nil || !strings.Contains(r.Err.Text, "refused") {
		t.Fatalf("%+v", r)
	}
	// Variabile d'ambiente con nome non valido.
	p = sshFilesPipeline(fakeSSH(t))
	p.Nodes[2].Env = map[string]string{"A B": "1"}
	outs = run(t, p, Options{})
	if r := outs["d"].Result; r.Status != StError || !strings.Contains(r.Message, "non valido") {
		t.Fatalf("%+v", r)
	}
}

// Anteprima: lo stdout remoto viene troncato come quello locale, senza rompere l'archivio.
func TestSSHFilesSampleLimit(t *testing.T) {
	ssh := fakeSSH(t)
	p := &Pipeline{Nodes: []*Node{textIn("a", "x\n"),
		{ID: "y", Type: TypeCommand, Program: "sh", Args: []string{"-c", "head -c 20000000 /dev/zero | tr '\\0' 'y'; cat {in}"}, Host: "h", SSHCommand: ssh}},
		Edges: []Edge{{"a.out", "y.in"}}}
	outs := run(t, p, Options{})
	r := outs["y"].Result
	if r.Status != StOK || !r.Out.Truncated {
		t.Fatalf("%+v", r)
	}
	if n := outs["y"].Outputs["out"].Len(); n != 16<<20 {
		t.Fatalf("len %d", n)
	}
}
