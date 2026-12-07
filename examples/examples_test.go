// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>

package examples

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	for _, lang := range []string{"en", "it"} {
		l := List(lang)
		groups := map[string]int{}
		for _, ex := range l {
			groups[ex.Group]++
			if ex.Title == "" || ex.Description == "" {
				t.Errorf("%s: %s senza titolo o descrizione", lang, ex.Path)
			}
			if strings.Contains(ex.Description, "PipeNode Studio —") || strings.HasPrefix(ex.Description, "#") {
				t.Errorf("%s: descrizione non ripulita: %q", ex.Path, ex.Description)
			}
		}
		if groups[GroupBasic] != 4 || groups[GroupAdvanced] != 5 || groups[GroupBio] != 5 {
			t.Errorf("%s: gruppi %v", lang, groups)
		}
		// ordine dell'indice: il primo esempio biologico è il controllo qualità
		for _, ex := range l {
			if ex.Group == GroupBio {
				if !strings.Contains(ex.File, "qc") {
					t.Errorf("%s: primo esempio bio %s", lang, ex.File)
				}
				break
			}
		}
	}
	if len(List("de")) != len(List("en")) {
		t.Error("lingua sconosciuta: attesi gli esempi inglesi")
	}
}

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PNS_EXAMPLES", dir)
	ex, ok := Find("variant-comparison")
	if !ok {
		t.Fatal("esempio non trovato")
	}
	p, err := Open(ex, false)
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join(dir, "bio", "en", "variant-comparison.pipe.yaml") {
		t.Fatalf("percorso %s", p)
	}
	for _, f := range []string{p, filepath.Join(dir, "bio", "data", "sampleA.vcf"), filepath.Join(dir, "bio", "environment.yml"),
		filepath.Join(dir, "it", "auth-esempio.log"), filepath.Join(dir, "advanced", "data", "access.log")} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	if st, _ := os.Stat(filepath.Join(dir, "bio", "scripts", "protein_quant.py")); st == nil || (runtime.GOOS != "windows" && st.Mode()&0o100 == 0) {
		t.Error("script non eseguibile")
	}
	// le modifiche dell'utente restano, salvo overwrite
	os.WriteFile(p, []byte("mine"), 0o644)
	if n, err := Install(dir, false); err != nil || n != 0 {
		t.Fatalf("reinstallazione: %d file, %v", n, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "mine" {
		t.Error("file dell'utente sovrascritto")
	}
	if _, err := Open(ex, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) == "mine" {
		t.Error("overwrite non ha ripristinato l'originale")
	}
	if _, err := os.Stat(filepath.Join(dir, "generate.py")); err == nil {
		t.Error("generate.py non va installato")
	}
	if _, ok := Find("it/estrai-ip.pipe.yaml"); !ok {
		t.Error("ricerca per percorso")
	}
	if _, ok := Find("nope"); ok {
		t.Error("esempio inesistente trovato")
	}
	if skip("bio/en/results/x") != true || skip("bio/en/a.yaml") {
		t.Error("skip")
	}
}
