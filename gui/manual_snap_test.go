//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guidocauli/datapipe/engine"
	"github.com/guidocauli/datapipe/i18n"
)

// TestManualScreenshots produce le immagini del manuale PDF, in italiano e in
// inglese, nella cartella DATAPIPE_MANUAL_IMG (docs/pdf/build.sh). Senza la
// variabile il test non fa niente.
func TestManualScreenshots(t *testing.T) {
	out := os.Getenv("DATAPIPE_MANUAL_IMG")
	if out == "" {
		t.Skip("DATAPIPE_MANUAL_IMG non impostata")
	}
	defer i18n.SetLang(i18n.Italian)
	t.Setenv("DATAPIPE_GALAXY_OFFLINE", "1")
	t.Setenv("DATAPIPE_GALAXY_SERVERS", filepath.Join(t.TempDir(), "servers.json"))

	// copia degli esempi (pipeline e dati)
	root, bioRoot := t.TempDir(), t.TempDir()
	copyTreeGUI(t, filepath.Join("..", "examples", "advanced"), root)
	copyTreeGUI(t, filepath.Join("..", "examples", "bio"), bioRoot)
	authLog, _ := os.ReadFile(filepath.Join(root, "data", "auth.log"))
	authSample := strings.Join(strings.SplitN(string(authLog), "\n", 16)[:15], "\n")

	files := map[string][3]string{
		i18n.Italian: {"traffico-web.pipe.yaml", "correlazione-sicurezza.pipe.yaml", "verifica-inventario.pipe.yaml"},
		i18n.English: {"web-traffic.pipe.yaml", "security-correlation.pipe.yaml", "inventory-check.pipe.yaml"},
	}
	for _, lang := range []string{i18n.Italian, i18n.English} {
		i18n.SetLang(lang)
		test.NewTempApp(t)
		a := newApp(fyne.CurrentApp(), "test")
		t.Cleanup(a.bg.Wait)
		a.win.Resize(fyne.NewSize(1480, 900))
		shot := func(name string) {
			t.Helper()
			f, err := os.Create(filepath.Join(out, lang+"-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, a.win.Canvas().Capture())
			f.Close()
		}
		clear := func() {
			for _, ov := range a.win.Canvas().Overlays().List() {
				a.win.Canvas().Overlays().Remove(ov)
			}
		}
		open := func(name string) {
			t.Helper()
			path := filepath.Join(root, lang, name)
			p, err := engine.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			a.load(p, path)
			a.graph.fit()
			a.run(engine.ModeSample)
			waitRun(t, a)
		}
		fl := files[lang]

		open(fl[0])
		a.selectNode("many")
		shot("main")
		a.selectNode("hourly")
		shot("script")
		a.exportDialogFormat("galaxy")
		shot("galaxy")
		clear()

		open(fl[1])
		a.selectNode("toban")
		shot("logic")
		a.nodeWizard("logic").next()
		shot("wizard")
		clear()
		a.regexTester(regexTest{pattern: "[0-9]+(\\.[0-9]+){3}", flavor: flavorPOSIX, sample: authSample, apply: func(string, bool) {}})
		shot("regex")
		clear()
		a.run(engine.ModeFull)
		waitRun(t, a)
		a.historyDialog()
		shot("history")
		clear()
		a.profileDialog()
		shot("profile")
		clear()
		a.exportDialog()
		shot("export")
		clear()

		open(fl[2])
		a.selectNode("summary")
		a.pv.tab = "out"
		a.pv.update()
		shot("json")
		a.selectNode("")
		a.renderInspector()
		shot("settings")

		// esempio bioinformatico, se c'è l'ambiente micromamba
		if bioEnvReady() {
			bio := map[string]string{i18n.Italian: "confronto-varianti.pipe.yaml", i18n.English: "variant-comparison.pipe.yaml"}[lang]
			path := filepath.Join(bioRoot, lang, bio)
			p, err := engine.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			a.load(p, path)
			a.graph.fit()
			a.run(engine.ModeSample)
			waitRun(t, a)
			a.selectNode("shared")
			shot("bio")
		}
	}
}

func copyTreeGUI(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if d.Name() == "results" || d.Name() == ".datapipe" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// bioEnvReady dice se c'è l'ambiente micromamba degli esempi bioinformatici.
func bioEnvReady() bool {
	mm, err := exec.LookPath("micromamba")
	if err != nil {
		return false
	}
	return exec.Command(mm, "run", "-n", "datapipe-bio", "bcftools", "--version").Run() == nil
}
