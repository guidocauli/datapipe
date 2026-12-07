//go:build !nogui

// PipeNode Studio — Guido Cauli
package gui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/guidocauli/pipenode-studio/engine"
)

func TestGUIGalaxy(t *testing.T) {
	keyring.MockInit()
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			io.WriteString(w, `{"version_major": "25.0"}`)
		case "/api/tools":
			io.WriteString(w, `[{"id": "toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_grep_tool/9.11+galaxy0", "version": "9.11+galaxy0"},
				{"id": "toolshed.g2.bx.psu.edu/repos/bgruening/text_processing/tp_sed_tool/9.11+galaxy0", "version": "9.11+galaxy0"}]`)
		case "/api/workflows":
			if r.Header.Get("x-api-key") != "secret-key" {
				w.WriteHeader(403)
				return
			}
			json.NewDecoder(r.Body).Decode(&posted)
			io.WriteString(w, `{"id": "abc123"}`)
		}
	}))
	defer srv.Close()
	a, _ := loadExample(t, "estrai-ip.pipe.yaml")
	if err := engine.SaveGalaxyServers([]engine.GalaxyServer{{Name: "Test", URL: srv.URL}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PNS_GALAXY_OFFLINE", "")
	changes := 0
	g := a.newGalaxyPanel(func() { changes++ })
	if len(g.server.Options) != 2 || g.url() != engine.DefaultGalaxyURL {
		t.Fatal(g.server.Options, g.url())
	}
	g.server.SetSelected("Test")
	if g.url() != srv.URL {
		t.Fatal(g.url())
	}
	if s := g.preview(); !strings.Contains(s, srv.URL) || g.last != nil {
		t.Fatalf("attesa la lettura dei tool: %q", s)
	}
	a.bg.Wait()
	s := g.preview()
	if g.last == nil || !g.last.OK || !strings.Contains(s, "class: GalaxyWorkflow") || g.sendBtn.Disabled() {
		t.Fatalf("%s", s)
	}
	// Senza chiave: si apre la finestra della chiave, nessun invio.
	g.send()
	a.bg.Wait()
	if posted != nil {
		t.Fatal("inviato senza chiave")
	}
	if err := engine.SetGalaxyKey(srv.URL, "secret-key"); err != nil {
		t.Fatal(err)
	}
	g.send()
	a.bg.Wait()
	wf, _ := posted["workflow"].(map[string]any)
	if wf["class"] != "GalaxyWorkflow" {
		t.Fatalf("%v", posted)
	}
	if !strings.Contains(a.status.Text, "abc123") {
		t.Errorf("stato: %q", a.status.Text)
	}
	// Server scelto ricordato.
	if a.app.Preferences().String(prefGalaxyServer) != srv.URL {
		t.Error("server non ricordato")
	}
}
