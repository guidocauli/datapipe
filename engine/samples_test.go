// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Test del Per ogni su samplesheet e gruppi e dell'esecuzione a lotti.

package engine

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestCSVFields(t *testing.T) {
	for line, want := range map[string][]string{
		`a,b,c`:              {"a", "b", "c"},
		`"x,y",2`:            {"x,y", "2"},
		`"he said ""hi""",z`: {`he said "hi"`, "z"},
		`a,,`:                {"a", "", ""},
		`un"quoted,b`:        {`un"quoted`, "b"},
		`"q"tail,b`:          {"qtail", "b"},
		``:                   {""},
		`"open,never closed`: {"open,never closed"},
	} {
		if got := csvFields(line, ','); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, atteso %q", line, got, want)
		}
	}
	if got := csvFields("s1\tr1.fq\t\"a\tb\"", '\t'); !reflect.DeepEqual(got, []string{"s1", "r1.fq", "a\tb"}) {
		t.Errorf("tsv: %q", got)
	}
}

func sheetPipe(split string, n *Node, text string) *Pipeline {
	n.ID, n.Type, n.Split = "each", TypeForEach, split
	if n.Body == "" {
		n.Body = "command"
	}
	return &Pipeline{Nodes: []*Node{
		{ID: "in", Type: TypeInput, Source: "text", Text: text},
		n,
	}, Edges: []Edge{{"in.out", "each.in"}}}
}

func TestForEachSamplesheet(t *testing.T) {
	sheet := "sample,fastq_1,condition\r\nA,\"a 1.fq\",ctrl\n\nB,b1.fq,treat\nC,c1.fq\n"
	p := sheetPipe(SplitSamplesheet, &Node{Program: "sh", Args: []string{"-c", `printf '%s|%s|%s|%s|' "$0" "$1" "$2" "$3"; cat`, "{item}", "{col:fastq_1}", "{col:condition}", "{index}"}}, sheet)
	outs := run(t, p, Options{Mode: ModeFull})
	want := "A|a 1.fq|ctrl|1|A,\"a 1.fq\",ctrl\nB|b1.fq|treat|2|B,b1.fq,treat\nC|c1.fq||3|C,c1.fq\n"
	if got := data(outs["each"], "out"); got != want {
		t.Errorf("csv:\n%q\natteso\n%q (%s)", got, want, outs["each"].Result.Message)
	}
	// TSV: separatore dalla riga di intestazione
	p = sheetPipe(SplitSamplesheet, &Node{Program: "echo", Args: []string{"{col:id}={col:path}"}}, "path\tid\nx/1\ts1\ny/2\ts2\n")
	if got := data(run(t, p, Options{Mode: ModeFull})["each"], "out"); got != "s1=x/1\ns2=y/2\n" {
		t.Errorf("tsv: %q", got)
	}
	// colonna assente: errore con l'elenco delle colonne
	p = sheetPipe(SplitSamplesheet, &Node{Program: "echo", Args: []string{"{col:nope}"}}, "a,b\n1,2\n")
	oc := run(t, p, Options{Mode: ModeFull})["each"]
	if oc.Result.Status != StError || !strings.Contains(oc.Result.Message, "nope") || !strings.Contains(oc.Result.Message, "a, b") {
		t.Errorf("colonna assente: %s %q", oc.Result.Status, oc.Result.Message)
	}
	// {col:} senza samplesheet: pipeline non valida
	p = sheetPipe(SplitLines, &Node{Program: "echo", Args: []string{"{col:x}"}}, "a\n")
	if _, err := p.Validate(); err == nil {
		t.Error("{col:} con divisione per righe accettato")
	}
}

func TestForEachGroups(t *testing.T) {
	text := "s2 chr1 10\ns1 chr1 5\ns2 chr2 7\n\nS1 chr3 1\nnokey\n"
	// per campo (spazi), maiuscole ignorate
	p := sheetPipe(SplitGroups, &Node{Key: "fields", KeyFields: "1", IgnoreCase: true, Program: "sh", Args: []string{"-c", `echo "== $0 ($1)"; cat`, "{item}", "{index}"}}, text)
	outs := run(t, p, Options{Mode: ModeFull})
	want := "== s2 (1)\ns2 chr1 10\ns2 chr2 7\n== s1 (2)\ns1 chr1 5\nS1 chr3 1\n== nokey (3)\nnokey\n"
	if got := data(outs["each"], "out"); got != want {
		t.Errorf("campi:\n%q\natteso\n%q (%s)", got, want, outs["each"].Result.Message)
	}
	// per espressione regolare: le righe senza corrispondenza si scartano
	p = sheetPipe(SplitGroups, &Node{Key: "regex", KeyRegex: "chr[0-9]+", Program: "sh", Args: []string{"-c", `echo "$0: $(wc -l)"`, "{item}"}}, text)
	if got := data(run(t, p, Options{Mode: ModeFull})["each"], "out"); got != "chr1: 2\nchr2: 1\nchr3: 1\n" {
		t.Errorf("regex: %q", got)
	}
	// più campi con separatore: {item} li unisce con il separatore
	p = sheetPipe(SplitGroups, &Node{Key: "fields", KeyFields: "1,3", KeySep: ",", Program: "echo", Args: []string{"{item}"}}, "a,x,1\na,y,1\nb,z,2\n")
	if got := data(run(t, p, Options{Mode: ModeFull})["each"], "out"); got != "a,1\nb,2\n" {
		t.Errorf("campi con separatore: %q", got)
	}
	// chiave non valida
	p = sheetPipe(SplitGroups, &Node{Key: "fields", KeyFields: "x", Program: "echo"}, "a\n")
	if _, err := p.Validate(); err == nil {
		t.Error("campi non validi accettati")
	}
}

func TestForEachBatchLocal(t *testing.T) {
	p := sheetPipe(SplitLines, &Node{Program: "sh", Args: []string{"-c", `echo "$0:$(cat)"`, "{index}"}, Batch: 2, Workers: 2}, "a\nb\nc\nd\ne\n")
	if got := data(run(t, p, Options{Mode: ModeFull})["each"], "out"); got != "1:a\n2:b\n3:c\n4:d\n5:e\n" {
		t.Errorf("lotti locali: %q", got)
	}
	p = sheetPipe(SplitLines, &Node{Body: "pipeline", Pipeline: "x.pipe.yaml", Batch: 3}, "a\n")
	if _, err := p.Validate(); err == nil {
		t.Error("lotto con sotto-pipeline accettato")
	}
	p = sheetPipe(SplitLines, &Node{Program: "echo", Batch: MaxBatch + 1}, "a\n")
	if _, err := p.Validate(); err == nil {
		t.Error("lotto troppo grande accettato")
	}
}

// samplePipes sono i casi confrontati tra motore, export bash e script Python.
func samplePipes() map[string]*Pipeline {
	sheet := "sample,fastq_1,condition\r\nA,\"a 1.fq\",ctrl\n\nB,b1.fq,\"tr\"\"eat\"\nC,c1.fq\n"
	text := "s2 chr1 10\ns1 chr1 5\ns2 chr2 7\n\nS1 chr3 1\nnokey\n"
	sh := func(args ...string) *Node { return &Node{Program: "sh", Args: append([]string{"-c"}, args...)} }
	return map[string]*Pipeline{
		"sheet":     sheetPipe(SplitSamplesheet, sh(`printf '%s|%s|%s|%s|' "$0" "$1" "$2" "$3"; cat`, "{item}", "{col:fastq_1}", "{col:condition}", "{index}"), sheet),
		"sheet-tsv": sheetPipe(SplitSamplesheet, sh(`echo "$0=$1"`, "{col:id}", "{col:path}"), "path\tid\nx/1\ts1\ny/2\ts2\n"),
		"sheet-bad": sheetPipe(SplitSamplesheet, sh(`echo "$0"`, "{col:nope}"), "a,b\n1,2\n"),
		"groups":    sheetPipe(SplitGroups, &Node{Key: "fields", KeyFields: "1", IgnoreCase: true, Program: "sh", Args: []string{"-c", `echo "== $0 ($1)"; cat`, "{item}", "{index}"}}, text),
		"groups-re": sheetPipe(SplitGroups, &Node{Key: "regex", KeyRegex: "chr[0-9]+", Program: "sh", Args: []string{"-c", `echo "$0: $(wc -l | tr -d ' ')"`, "{item}"}}, text),
		"groups-2f": sheetPipe(SplitGroups, &Node{Key: "fields", KeyFields: "1,3", KeySep: ",", Program: "echo", Args: []string{"{item}"}}, "a,x,1\na,y,1\nb,z,2\n"),
		"batch":     sheetPipe(SplitLines, &Node{Program: "sh", Args: []string{"-c", `echo "$0:$(cat)"`, "{index}"}, Batch: 2, Workers: 2}, "a\nb\nc\nd\ne\n"),
	}
}

func TestSamplesExportMatchesRun(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash assente")
	}
	for name, p := range samplePipes() {
		outs := run(t, p, Options{Mode: ModeFull})
		oc := outs["each"]
		got, err := exportRun(t, p)
		if oc.Result.Status != StOK {
			if err == nil {
				t.Errorf("%s: il motore fallisce (%s), lo script no", name, oc.Result.Message)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if want := data(oc, "out"); got != want {
			t.Errorf("%s: script\n%q\nmotore\n%q", name, got, want)
		}
	}
}

func TestSamplesPythonMatchesRun(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 assente")
	}
	for name, p := range samplePipes() {
		outs := run(t, p, Options{Mode: ModeFull})
		oc := outs["each"]
		got, err := pyRun(t, p)
		if oc.Result.Status != StOK {
			if err == nil {
				t.Errorf("%s: il motore fallisce (%s), lo script no", name, oc.Result.Message)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if want := data(oc, "out"); got != want {
			t.Errorf("%s: script\n%q\nmotore\n%q", name, got, want)
		}
	}
}

func TestFormat4(t *testing.T) {
	for name, p := range map[string]*Pipeline{
		"samplesheet": sheetPipe(SplitSamplesheet, &Node{Program: "echo"}, ""),
		"groups":      sheetPipe(SplitGroups, &Node{Program: "echo"}, ""),
		"batch":       sheetPipe(SplitLines, &Node{Program: "echo", Batch: 5}, ""),
		"nextflow":    {Settings: &Settings{Executor: ExecNextflow}},
	} {
		if v := RequiredFormat(p); v != 4 {
			t.Errorf("%s: formato %d", name, v)
		}
	}
	if v := RequiredFormat(sheetPipe(SplitLines, &Node{Program: "echo"}, "")); v != 1 {
		t.Errorf("righe: formato %d", v)
	}
}
