// DataPipe — Guido Cauli <guido.cauli@gmail.com>

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Il sito ha tutti i capitoli nelle due lingue e nessun collegamento interno rotto.
func TestSite(t *testing.T) {
	out := t.TempDir()
	build(out, filepath.Join("..", ".."), "test")
	for _, lang := range []string{"en", "it"} {
		pages, _ := filepath.Glob(filepath.Join(out, lang, "manual", "[0-9]*.html"))
		if len(pages) < 25 {
			t.Errorf("%s: %d capitoli", lang, len(pages))
		}
	}
	link := regexp.MustCompile(`(?:href|src)="([^"#:]+)(?:#[^"]*)?"`)
	files, _ := filepath.Glob(filepath.Join(out, "*", "*.html"))
	more, _ := filepath.Glob(filepath.Join(out, "*", "manual", "*.html"))
	for _, f := range append(files, more...) {
		b, _ := os.ReadFile(f)
		for _, m := range link.FindAllStringSubmatch(string(b), -1) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(f), m[1])); err != nil {
				t.Errorf("%s: collegamento rotto %s", strings.TrimPrefix(f, out), m[1])
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "en", "manual", "search.json")); len(b) < 10000 {
		t.Errorf("indice di ricerca troppo piccolo: %d byte", len(b))
	}
}
