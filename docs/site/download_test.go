// PipeNode Studio — Guido Cauli

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// La pagina Download elenca i file della release per sistema, con i
// collegamenti diretti ai file e senza rimandare alla pagina della release.
func TestDownloadPage(t *testing.T) {
	js := `{"tag_name":"v2026.12.10","published_at":"2026-12-08T15:00:00Z","assets":[
	 {"name":"pipenode-windows-setup.exe","browser_download_url":"https://example.invalid/w.exe","size":30426254},
	 {"name":"pipenode_2026.12.10-1_amd64.deb","browser_download_url":"https://example.invalid/a.deb","size":23600628},
	 {"name":"pipenode-macos.dmg","browser_download_url":"https://example.invalid/m.dmg","size":77002174},
	 {"name":"pipenode-2026.12.10-src.tar.gz","browser_download_url":"https://example.invalid/s.tgz","size":31786775},
	 {"name":"altro.txt","browser_download_url":"https://example.invalid/x.txt","size":12}]}`
	f := filepath.Join(t.TempDir(), "rel.json")
	os.WriteFile(f, []byte(js), 0o644)
	releaseJSON = f
	defer func() { releaseJSON = "" }()
	out := t.TempDir()
	build(out, filepath.Join("..", ".."), "test")
	for _, lang := range []string{"en", "it"} {
		b, err := os.ReadFile(filepath.Join(out, lang, "download.html"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{`data-os="windows"`, `data-os="linux"`, `data-os="macos"`, `data-os="other"`,
			`href="https://example.invalid/a.deb" download`, "2026.12.10", "22.5 MB", "altro.txt", "download.js", "PNS_DL"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: manca %q", lang, want)
			}
		}
		if strings.Contains(s, `href="https://github.com/guidocauli/pipenode-studio/releases`) {
			t.Errorf("%s: collegamento alla pagina della release", lang)
		}
		home, _ := os.ReadFile(filepath.Join(out, lang, "index.html"))
		if !strings.Contains(string(home), `class="btn primary" href="download.html"`) {
			t.Errorf("%s: il pulsante Download non porta alla pagina Download", lang)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "download.js")); err != nil {
		t.Error("download.js mancante")
	}
	// senza JSON: l'elenco lo carica il browser
	releaseJSON = ""
	out = t.TempDir()
	build(out, filepath.Join("..", ".."), "test")
	b, _ := os.ReadFile(filepath.Join(out, "it", "download.html"))
	if !strings.Contains(string(b), `class="dl-msg"`) || strings.Contains(string(b), `data-os=`) {
		t.Error("pagina senza elenco statico")
	}
	// ogni nome della release attuale ha una regola
	for _, n := range []string{"pipenode-2026.12.10-1-aarch64.pkg.tar.zst", "pipenode-2026.12.10-1.x86_64.rpm", "pipenode-linux.tar.gz",
		"pipenode-macos-app.zip", "pipenode-macos.zip", "pipenode-windows.zip", "PipeNodeStudio-manuale.pdf", "pipenode_2026.12.10-1_arm64.deb",
		"pipenode-macos.pkg", "pipenode-2026.12.10-bin.tar.gz", "PipeNodeStudio-manual.pdf"} {
		if _, l := classify(n); l == "" {
			t.Errorf("%s senza regola", n)
		}
	}
}
