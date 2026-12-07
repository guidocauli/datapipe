//go:build !windows

// PipeNode Studio — Guido Cauli
package engine

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func recordedRun(t *testing.T) *RunRecord {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "data.txt"), []byte("b\na\nb\n"), 0o644)
	path := filepath.Join(dir, "p.pipe.yaml")
	os.WriteFile(path, []byte(`pipenode: 1
name: crate test
vars:
  - {name: n, value: "2"}
nodes:
  - {id: in, type: input, pos: [0, 0], path: data.txt}
  - {id: s, type: command, pos: [1, 0], program: sort}
  - {id: u, type: command, pos: [2, 0], program: uniq, args: ["-c"]}
  - {id: out, type: output, pos: [3, 0], path: result.txt}
edges:
  - [in.out, s.in]
  - [s.out, u.in]
  - [u.out, out.in]
`), 0o644)
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	outs, err := Run(context.Background(), p, Options{Mode: ModeFull, RunEffects: true}, nil)
	rec, rerr := Record(p, path, ModeFull, "test", start, outs, err)
	if rerr != nil || rec == nil {
		t.Fatal(rerr)
	}
	return rec
}

func TestROCrate(t *testing.T) {
	rec := recordedRun(t)
	dest := filepath.Join(t.TempDir(), "crate")
	if err := ExportCrate(rec, dest); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "ro-crate-metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Context string                   `json:"@context"`
		Graph   []map[string]interface{} `json:"@graph"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	ids := map[string]map[string]interface{}{}
	for _, e := range doc.Graph {
		ids[e["@id"].(string)] = e
	}
	for _, want := range []string{"ro-crate-metadata.json", "./", "pipeline.pipe.yaml", "#run-" + rec.ID, "#action-s", "#action-u", "#tool-sort", "#var-n"} {
		if ids[want] == nil {
			t.Errorf("entità %s mancante", want)
		}
	}
	// ogni file elencato in hasPart esiste nel crate con lo sha256 dichiarato
	for _, p := range ids["./"]["hasPart"].([]interface{}) {
		id := p.(map[string]interface{})["@id"].(string)
		if _, err := os.Stat(filepath.Join(dest, id)); err != nil {
			t.Errorf("file %s mancante nel crate", id)
		}
		if e := ids[id]; e != nil && e["sha256"] != nil && fileSHA256(filepath.Join(dest, id)) != e["sha256"] {
			t.Errorf("%s: sha256 diverso", id)
		}
	}
	// la catena dei dati: l'output di sort è l'oggetto di uniq
	sres := ids["#action-s"]["result"].([]interface{})
	uobj := ids["#action-u"]["object"].([]interface{})
	inRes := false
	for _, r := range sres {
		if r.(map[string]interface{})["@id"] == uobj[0].(map[string]interface{})["@id"] {
			inRes = true
		}
	}
	if !inRes {
		t.Errorf("catena sort→uniq: %v %v", sres, uobj)
	}
	// zip
	zp := filepath.Join(t.TempDir(), "crate.zip")
	if err := ExportCrate(rec, zp); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zp)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["ro-crate-metadata.json"] || !names["pipeline.pipe.yaml"] {
		t.Errorf("zip: %v", names)
	}
}

func TestPROV(t *testing.T) {
	rec := recordedRun(t)
	b, err := ExportPROV(rec)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]map[string]interface{}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["activity"]["run:s"] == nil || doc["entity"]["run:s.out"] == nil || doc["agent"]["run:tool-sort"] == nil {
		t.Fatalf("prov incompleto:\n%s", b)
	}
	found := false
	for _, u := range doc["used"] {
		m := u.(map[string]interface{})
		if m["prov:activity"] == "run:u" && m["prov:entity"] == "run:s.out" {
			found = true
		}
	}
	if !found || !strings.Contains(string(b), "wasGeneratedBy") {
		t.Error("relazioni used/wasGeneratedBy mancanti")
	}
}
