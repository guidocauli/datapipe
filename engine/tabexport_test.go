// PipeNode Studio — Guido Cauli
package engine

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTableRows(t *testing.T) {
	cases := []struct {
		in   string
		cols []int
	}{
		{"a,b,c\n1,2,3\n", []int{3, 3}},
		{"x\ty\n1\t2\n", []int{2, 2}},
		{"   3 ERROR disco\n   2 INFO avvio\n", []int{3, 3}},
		{"una frase qualunque\naltra\n", []int{1, 1}},
	}
	for _, c := range cases {
		rows := TableRows(c.in)
		if len(rows) != len(c.cols) {
			t.Fatalf("%q: %v", c.in, rows)
		}
		for i, n := range c.cols {
			if len(rows[i]) != n {
				t.Errorf("%q riga %d: %v", c.in, i, rows[i])
			}
		}
	}
}

func TestWriteTable(t *testing.T) {
	rows := [][]string{{"nome", "valore", "codice"}, {"a & b", "3.5", "007"}, {"<x>", "-2", ""}}
	for _, f := range TableFormats {
		var b bytes.Buffer
		if err := WriteTable(&b, f, rows, true, "risultato: tabella", "testo\n"); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		switch f {
		case "txt":
			if b.String() != "testo\n" {
				t.Error(f)
			}
		case "csv":
			if !strings.Contains(b.String(), "a & b,3.5,007") {
				t.Errorf("%s: %q", f, b.String())
			}
		case "tsv":
			if !strings.Contains(b.String(), "a & b\t3.5\t007") {
				t.Errorf("%s: %q", f, b.String())
			}
		case "ods", "xlsx":
			z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
			if err != nil {
				t.Fatal(f, err)
			}
			all := ""
			for _, zf := range z.File {
				rc, _ := zf.Open()
				c, _ := io.ReadAll(rc)
				all += string(c)
			}
			if f == "ods" && (z.File[0].Name != "mimetype" || z.File[0].Method != zip.Store) {
				t.Error("ods: mimetype non primo o compresso")
			}
			for _, want := range []string{"a &amp; b", "&lt;x&gt;", ">007<", "risultato_ tabella"} {
				if !strings.Contains(all, want) {
					t.Errorf("%s: manca %q", f, want)
				}
			}
			// verifica con LibreOffice, se presente
			if lo, err := exec.LookPath("soffice"); err == nil && testing.Verbose() {
				dir := t.TempDir()
				src := filepath.Join(dir, "t."+f)
				os.WriteFile(src, b.Bytes(), 0o644)
				out, err := exec.Command(lo, "--headless", "--convert-to", "csv", "--outdir", dir, src).CombinedOutput()
				csvb, _ := os.ReadFile(filepath.Join(dir, "t.csv"))
				if err != nil || !strings.Contains(string(csvb), "a & b,3.5,007") {
					t.Errorf("%s: LibreOffice: %v %s %q", f, err, out, csvb)
				}
			}
		}
	}
}

func TestMergeLines(t *testing.T) {
	if MergeSep(`\t`) != "\t" || MergeSep(" | ") != " | " || MergeSep("") != "\t" || MergeSep(`a\\b`) != `a\b` {
		t.Fatal("separatore")
	}
	a := textIn("a", "1\n2\n3\n")
	b := textIn("b", "uno\r\ndue\n")
	m := &Node{ID: "m", Type: TypeMerge, Mode: MergeLines, JoinSep: " | ", Inputs: 2}
	p := &Pipeline{Nodes: []*Node{a, b, m}, Edges: []Edge{{"b.out", "m.in2"}, {"a.out", "m.in1"}}}
	outs := run(t, p, Options{Mode: ModeFull})
	if got := data(outs["m"], "out"); got != "1 | uno\n2 | due\n3 | \n" {
		t.Fatalf("%q %s", got, outs["m"].Result.Message)
	}
	if RequiredFormat(p) != 6 {
		t.Error("formato 6")
	}
	sh, err := ExportBash(p, "t")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "x.sh")
	os.WriteFile(f, []byte(sh), 0o755)
	got, err := exec.Command("bash", f).CombinedOutput()
	if err != nil || string(got) != "1 | uno\n2 | due\n3 | \n" {
		t.Fatalf("bash: %v %q", err, got)
	}
	if _, err := exec.LookPath("python3"); err == nil {
		out, err := pyRun(t, p)
		if err != nil || out != "1 | uno\n2 | due\n3 | \n" {
			t.Fatalf("python: %v %q", err, out)
		}
	}
	if _, err := ExportCWL(p, "t"); err != nil {
		t.Fatalf("cwl: %v", err)
	}
}
