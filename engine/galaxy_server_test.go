// DataPipe — Guido Cauli
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeGalaxyURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                             DefaultGalaxyURL,
		"usegalaxy.it":                 "https://usegalaxy.it",
		"https://usegalaxy.it/":        "https://usegalaxy.it",
		"http://gx.local:8080/galaxy/": "http://gx.local:8080/galaxy",
	} {
		got, err := NormalizeGalaxyURL(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"ftp://x", "https://", "https://a/b?x=1", "https://u:p@host"} {
		if _, err := NormalizeGalaxyURL(bad); err == nil {
			t.Errorf("%q: errore atteso", bad)
		}
	}
}

func TestGalaxyServersConfig(t *testing.T) {
	t.Setenv("DATAPIPE_GALAXY_SERVERS", filepath.Join(t.TempDir(), "s.json"))
	if l := GalaxyServers(); len(l) != 1 || l[0].URL != DefaultGalaxyURL {
		t.Fatal(l)
	}
	err := SaveGalaxyServers([]GalaxyServer{{URL: "usegalaxy.it"}, {Name: "Lab", URL: "gx.example.org/"}, {URL: "https://gx.example.org"}})
	if err != nil {
		t.Fatal(err)
	}
	l := GalaxyServers()
	if len(l) != 2 || l[1].Name != "Lab" || l[1].URL != "https://gx.example.org" {
		t.Fatal(l)
	}
	if err := SaveGalaxyServers([]GalaxyServer{{URL: "ftp://x"}}); err == nil {
		t.Fatal("URL non valida accettata")
	}
}

func TestIndexGalaxyTools(t *testing.T) {
	idx := IndexGalaxyTools("x", []GalaxyTool{
		{"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_awk_tool/9.10+galaxy0", "9.10+galaxy0"},
		{"toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_awk_tool/9.11+galaxy0", "9.11+galaxy0"},
		{"toolshed.g2.bx.psu.edu/repos/other/thing/tp_awk_tool/99.0", "99.0"},
		{"pick_value", "0.1.0"},
		{"toolshed.g2.bx.psu.edu/repos/iuc/pick_value/pick_value/0.2.0", "0.2.0"},
		{"toolshed.g2.bx.psu.edu/repos/iuc/jq/jq/1.0", "1.0"},
	})
	if v := idx.Tools["tp_awk_tool"].Version; v != "9.11+galaxy0" {
		t.Error(v)
	}
	if v := idx.Tools["pick_value"].Version; v != "0.2.0" {
		t.Error(v)
	}
	if !idx.has("jq") || idx.has("tp_cat") {
		t.Error(idx.Tools)
	}
	if !versionLess("9.9", "9.10") || versionLess("1.0.1", "1.0") || !versionLess("2.1+galaxy0", "2.1+galaxy1") {
		t.Error("versionLess")
	}
	if !galaxyVersionAtLeast("26.1", 23, 0) || galaxyVersionAtLeast("22.05", 23, 0) || !galaxyVersionAtLeast("", 23, 0) {
		t.Error("galaxyVersionAtLeast")
	}
}

// Server Galaxy finto: versione, tool, importazione dei workflow.
func TestGalaxyServerAPI(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DATAPIPE_GALAXY_KEY", "")
	var posted map[string]any
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch {
		case r.URL.Path == "/galaxy/api/version":
			io.WriteString(w, `{"version_major": "22.05"}`)
		case r.URL.Path == "/galaxy/api/tools":
			io.WriteString(w, `[{"id": "toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_grep_tool/9.5", "version": "9.5"},
				{"id": "param_value_from_file", "version": "0.1.0"}]`)
		case r.URL.Path == "/galaxy/api/workflows" && r.Method == "POST":
			if r.Header.Get("x-api-key") != "k3y" {
				w.WriteHeader(403)
				io.WriteString(w, `{"err_msg": "Provided API key is not valid."}`)
				return
			}
			json.NewDecoder(r.Body).Decode(&posted)
			io.WriteString(w, `{"id": "f2db41e1fa331b3e"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	u := srv.URL + "/galaxy"
	idx, err := FetchGalaxyTools(context.Background(), u, false)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Version != "22.05" || idx.Tools["tp_grep_tool"].Version != "9.5" {
		t.Fatal(idx)
	}
	n := calls
	if _, err := FetchGalaxyTools(context.Background(), u, false); err != nil || calls != n {
		t.Fatal("cache non usata", err)
	}
	// export con i tool del server: grep sì, sed no; when non supportato (22.05)
	p := parseTestPipe(t, t.TempDir(), `name: srv
nodes:
  - {id: i, type: input, label: data, source: text, text: "a\n"}
  - {id: g, type: command, label: G, program: grep, args: [a]}
  - {id: s, type: command, label: S, program: sed, args: [s/a/b/]}
edges:
  - [i.out, g.in]
  - [g.out, s.in]
`)
	ex, err := ExportGalaxy(p, GalaxyOptions{Tools: idx})
	if err != nil {
		t.Fatal(err)
	}
	if ex.OK || !strings.Contains(string(ex.Workflow), "tp_grep_tool/9.5") {
		t.Fatalf("%s\n%s", ex.Workflow, ex.Report())
	}
	ex, _ = ExportGalaxy(p, GalaxyOptions{Tools: idx, Wrappers: true})
	if !ex.OK || len(ex.Wrappers) != 1 {
		t.Fatalf("%s", ex.Report())
	}
	if _, err := PushGalaxy(context.Background(), u, "", ex.Workflow); err == nil {
		t.Fatal("chiave vuota accettata")
	}
	if _, err := PushGalaxy(context.Background(), u, "bad", ex.Workflow); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Fatal(err)
	}
	res, err := PushGalaxy(context.Background(), u, "k3y", ex.Workflow)
	if err != nil {
		t.Fatal(err)
	}
	if res.ID != "f2db41e1fa331b3e" || res.URL != u+"/workflows/edit?id=f2db41e1fa331b3e" {
		t.Fatal(res)
	}
	wf, _ := posted["workflow"].(map[string]any)
	if wf["class"] != "GalaxyWorkflow" || wf["label"] != "srv" {
		t.Fatal(posted)
	}
}

func TestWriteGalaxy(t *testing.T) {
	dir := copyDir(t, "../examples/en")
	p, err := Load(filepath.Join(dir, "compare-configs.pipe.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	ex, err := ExportGalaxy(p, GalaxyOptions{Wrappers: true})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	files, err := WriteGalaxy(ex, out)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"REPORT.txt", "configuration_comparison.gxwf.yml", "data/sshd_config_a.txt", "data/sshd_config_b.txt",
		"tools/datapipe_configuration_comparison_d.xml", "tools/datapipe_configuration_comparison_no.xml", "tools/datapipe_tool_conf.xml"}
	if strings.Join(files, " ") != strings.Join(want, " ") {
		t.Fatalf("%v", files)
	}
	for _, f := range files {
		b, _ := os.ReadFile(filepath.Join(out, f))
		if strings.HasSuffix(f, ".xml") {
			d := xml.NewDecoder(bytes.NewReader(b))
			for {
				if _, err := d.Token(); err == io.EOF {
					break
				} else if err != nil {
					t.Fatalf("%s: XML non valido: %v", f, err)
				}
			}
		}
	}
	b, _ := os.ReadFile(filepath.Join(out, "data/sshd_config_a.txt"))
	if !strings.HasPrefix(string(b), "PermitRootLogin no\n") {
		t.Fatal(string(b))
	}
}
