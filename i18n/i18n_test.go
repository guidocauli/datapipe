// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var verbRe = regexp.MustCompile(`%[-+# 0-9.*]*[a-zA-Z%]`)

func verbs(s string) []string {
	v := verbRe.FindAllString(s, -1)
	sort.Strings(v)
	return v
}

// Le lingue hanno le stesse chiavi, nessun testo vuoto e gli stessi segnaposto.
func TestCatalogsConsistent(t *testing.T) {
	it, en := catalogs[Italian], catalogs[English]
	if len(it) == 0 || len(en) == 0 {
		t.Fatal("cataloghi vuoti")
	}
	for k, v := range it {
		e, ok := en[k]
		if !ok {
			t.Errorf("manca in en: %s", k)
			continue
		}
		if strings.TrimSpace(v) == "" || strings.TrimSpace(e) == "" {
			t.Errorf("testo vuoto: %s", k)
		}
		if strings.Join(verbs(v), " ") != strings.Join(verbs(e), " ") {
			t.Errorf("%s: segnaposto diversi %v / %v", k, verbs(v), verbs(e))
		}
		for _, ph := range regexp.MustCompile(`\{[a-z0-9:]+\}`).FindAllString(v, -1) {
			if !strings.Contains(e, ph) && ph != "{var:soglia}" && ph != "{var:nome}" {
				t.Errorf("%s: segnaposto %s assente in inglese", k, ph)
			}
		}
	}
	for k := range en {
		if _, ok := it[k]; !ok {
			t.Errorf("manca in it: %s", k)
		}
	}
}

// Ogni chiave usata nei sorgenti (Go e editor web) esiste nei cataloghi.
func TestKeysUsedExist(t *testing.T) {
	goKey := regexp.MustCompile(`i18n\.(?:T|In)\((?:[^,()"]+, )?"([a-z0-9_.]+)"`)
	jsKey := regexp.MustCompile(`\bt\('([a-z0-9_.]+)'`)
	n := 0
	filepath.Walk("..", func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() && (info.Name() == ".git" || info.Name() == "dist") {
			if info != nil && info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		re := goKey
		switch {
		case strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go"):
		case strings.HasSuffix(p, ".js"):
			re = jsKey
		default:
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			n++
			if strings.HasSuffix(m[1], ".") {
				continue // chiave composta a runtime
			}
			if _, ok := catalogs[Italian][m[1]]; !ok {
				t.Errorf("%s: chiave %q assente", p, m[1])
			}
		}
		return nil
	})
	if n < 500 {
		t.Fatalf("trovate solo %d chiavi nei sorgenti", n)
	}
}

func TestLangSelection(t *testing.T) {
	for in, want := range map[string]string{"it_IT.UTF-8": "it", "en_US.UTF-8": "en", "it-CH": "it", "EN": "en", "de_DE": "", "": ""} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q", in, got)
		}
	}
	t.Setenv("DATAPIPE_LANG", "")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	if Detect() != English {
		t.Error("lingua non supportata: atteso inglese")
	}
	t.Setenv("LC_ALL", "it_IT.UTF-8")
	if Detect() != Italian {
		t.Error("atteso italiano")
	}
	t.Setenv("DATAPIPE_LANG", "en")
	if Detect() != English {
		t.Error("DATAPIPE_LANG ignorata")
	}
	SetLang("it")
	if T("common.cancel") != "Annulla" || In(English, "common.cancel") != "Cancel" {
		t.Error(T("common.cancel"))
	}
	if T("gui.status.run_done", "x", 2, 3) != "x: 2 nodi in 3 ms" {
		t.Error(T("gui.status.run_done", "x", 2, 3))
	}
	if T("chiave.inesistente") != "chiave.inesistente" {
		t.Error("chiave mancante")
	}
	SetLang("xx")
	if Lang() != English {
		t.Error("SetLang con lingua non supportata")
	}
}
