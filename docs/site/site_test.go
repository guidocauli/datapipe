// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>

package main

import (
	"html/template"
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
		if !strings.Contains(string(b), `lightbox.js"></script>`) {
			t.Errorf("%s: lightbox mancante", strings.TrimPrefix(f, out))
		}
		for _, m := range link.FindAllStringSubmatch(string(b), -1) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(f), m[1])); err != nil {
				t.Errorf("%s: collegamento rotto %s", strings.TrimPrefix(f, out), m[1])
			}
		}
	}
	// home: ambiti biologici con esempio e sezione del manuale, galleria di schermate, in ogni lingua
	for _, lang := range []string{"en", "it"} {
		b, _ := os.ReadFile(filepath.Join(out, lang, "index.html"))
		h := string(b)
		feat := 0
		if i := strings.Index(h, `<section id="features">`); i >= 0 {
			feat = strings.Count(h[i:i+strings.Index(h[i:], "</section>")], `class="card"`)
		}
		if feat < 6 {
			t.Errorf("%s: %d schede delle caratteristiche", lang, feat)
		}
		if n := strings.Count(h, `class="card"`) - feat; n != len(homes[lang].Fields) {
			t.Errorf("%s: %d schede degli ambiti biologici", lang, n)
		}
		if strings.Contains(h, `id="`+homes[lang].Highlights+`"`) {
			t.Errorf("%s: caratteristiche ripetute nella panoramica", lang)
		}
		if n := strings.Count(h, "/examples/bio/"+lang+"/"); n != 5 {
			t.Errorf("%s: %d esempi biologici collegati", lang, n)
		}
		if n := strings.Count(h, `#bio`); n < 1 || !strings.Contains(h, `id="bio"`) {
			t.Errorf("%s: sezione bio mancante", lang)
		}
		if n := strings.Count(h, "<img src=\"../img/"+lang+"-"); n != len(gallery)+1 {
			t.Errorf("%s: %d schermate", lang, n)
		}
		if strings.Contains(h, "<figcaption></figcaption>") {
			t.Errorf("%s: schermata senza didascalia", lang)
		}
		for _, f := range homes[lang].Fields {
			if f.Example != "" {
				if _, err := os.Stat(filepath.Join("..", "..", "examples", "bio", lang, f.Example)); err != nil {
					t.Errorf("%s: esempio %s inesistente", lang, f.Example)
				}
			}
			if f.Section != "" && !strings.Contains(h, ">"+homes[lang].ManualLabel+": "+template.HTMLEscapeString(f.Section)+"<") {
				t.Errorf("%s: sezione del manuale %q non trovata", lang, f.Section)
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "en", "manual", "search.json")); len(b) < 10000 {
		t.Errorf("indice di ricerca troppo piccolo: %d byte", len(b))
	}
}
