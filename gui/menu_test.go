//go:build !nogui

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/examples"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// Tutte le voci: etichetta su una riga e breve, icona, azione; nessun doppione.
func TestMenuItems(t *testing.T) {
	for _, lang := range []string{i18n.Italian, i18n.English} {
		i18n.SetLang(lang)
		a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
		mm := a.win.MainMenu()
		if mm == nil || len(mm.Items) != 7 {
			t.Fatalf("%s: menu principale %v", lang, mm)
		}
		n := 0
		var walk func(m *fyne.Menu, path string)
		walk = func(m *fyne.Menu, path string) {
			seen := map[string]bool{}
			for _, it := range m.Items {
				if it.IsSeparator {
					continue
				}
				n++
				p := path + " → " + it.Label
				if it.Label == "" || strings.ContainsAny(it.Label, "\n\r") || utf8.RuneCountInString(it.Label) > 30 {
					t.Errorf("%s: etichetta %q", lang, p)
				}
				if seen[it.Label] {
					t.Errorf("%s: voce doppia %q", lang, p)
				}
				seen[it.Label] = true
				if it.Icon == nil {
					t.Errorf("%s: %s senza icona", lang, p)
				}
				if it.ChildMenu != nil {
					walk(it.ChildMenu, p)
				} else if it.Action == nil {
					t.Errorf("%s: %s senza azione", lang, p)
				}
			}
		}
		for _, m := range mm.Items {
			if m.Label == "" || len(m.Items) == 0 {
				t.Errorf("%s: menu vuoto %q", lang, m.Label)
			}
			walk(m, m.Label)
		}
		if n < 45 {
			t.Errorf("%s: solo %d voci", lang, n)
		}
		// Esci è la voce di uscita (sostituisce quella aggiunta da Fyne)
		file := mm.Items[0].Items
		if q := file[len(file)-1]; !q.IsQuit {
			t.Errorf("%s: ultima voce di File non è Esci: %q", lang, q.Label)
		}
	}
	i18n.SetLang(i18n.Italian)
}

// Lo stato del menu segue l'editor.
func TestMenuState(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	m := a.menu
	a.selectNone()
	if !m.undo.Disabled || !m.copy.Disabled || !m.del.Disabled || m.run.Disabled || !m.stop.Disabled {
		t.Fatalf("stato iniziale: undo=%v copy=%v del=%v run=%v stop=%v", m.undo.Disabled, m.copy.Disabled, m.del.Disabled, m.run.Disabled, m.stop.Disabled)
	}
	a.selectNode("n3")
	if m.copy.Disabled || m.dup.Disabled || m.del.Disabled {
		t.Fatal("con un nodo selezionato copia, duplica ed elimina vanno abilitate")
	}
	m.del.Action()
	a.recordUndo()
	if a.p.NodeByID("n3") != nil || m.undo.Disabled {
		t.Fatal("elimina dal menu, poi annulla abilitato")
	}
	m.undo.Action()
	if a.p.NodeByID("n3") == nil || m.redo.Disabled {
		t.Fatal("annulla dal menu")
	}
	// live: la voce segue la casella
	a.live.SetChecked(false)
	if m.live.Checked {
		t.Fatal("live nel menu")
	}
	m.live.Action()
	if !a.live.Checked || !m.live.Checked {
		t.Fatal("live dal menu")
	}
	// impostazioni: nessuna selezione, ispettore della pipeline
	a.selectNode("n3")
	a.showSettings()
	if len(a.selectedIDs()) != 0 {
		t.Fatal("impostazioni con un nodo selezionato")
	}
	// aggiungi nodo dal sottomenu
	nodes := len(a.p.Nodes)
	var addNode *fyne.MenuItem
	for _, it := range a.win.MainMenu().Items[3].Items {
		if it.ChildMenu != nil {
			addNode = it
		}
	}
	ovs := len(a.win.Canvas().Overlays().List())
	addNode.ChildMenu.Items[1].Action()
	if a.wizardsEnabled() {
		if len(a.win.Canvas().Overlays().List()) != ovs+1 {
			t.Fatal("aggiungi nodo dal menu: procedura guidata non aperta")
		}
		a.win.Canvas().Overlays().Remove(a.win.Canvas().Overlays().Top())
	} else if len(a.p.Nodes) != nodes+1 {
		t.Fatal("aggiungi nodo dal menu")
	}
	// uscita con modifiche: chiede conferma, la finestra resta
	a.dirty = true
	a.requestClose()
	if len(a.win.Canvas().Overlays().List()) == 0 {
		t.Fatal("uscita senza conferma con modifiche non salvate")
	}
}

// Con il fuoco in un campo di testo, Copia del menu copia il testo, non i nodi.
func TestMenuTextAware(t *testing.T) {
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	a.selectNode("n3")
	e := widget.NewEntry()
	e.SetText("solo testo")
	a.win.SetContent(e)
	a.win.Canvas().Focus(e)
	e.TypedShortcut(&fyne.ShortcutSelectAll{})
	a.app.Clipboard().SetContent("")
	a.menu.copy.Action()
	if got := a.app.Clipboard().Content(); got != "solo testo" {
		t.Fatalf("appunti %q", got)
	}
}

// Apri esempio: copia nella cartella dell'utente e apre la copia, fidata.
func TestOpenExample(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PNS_EXAMPLES", dir)
	a, _ := loadExample(t, "accessi-falliti.pipe.yaml")
	a.dirty = false
	a.examplesDialog()
	ov := a.win.Canvas().Overlays().Top()
	if ov == nil {
		t.Fatal("finestra degli esempi non aperta")
	}
	var lst *widget.List
	var openBtn *widget.Button
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.List:
			lst = w
		case *widget.Button:
			if w.Text == i18n.T("common.open") {
				openBtn = w
			}
		}
		if c, ok := o.(*fyne.Container); ok {
			for _, ch := range c.Objects {
				walk(ch)
			}
		}
		if wr, ok := o.(fyne.Widget); ok {
			r := test.WidgetRenderer(wr)
			for _, ch := range r.Objects() {
				walk(ch)
			}
		}
	}
	walk(ov)
	if lst == nil || openBtn == nil {
		t.Fatal("elenco o pulsante non trovati")
	}
	if openBtn.Disabled() {
		t.Fatal("il primo esempio dovrebbe essere già selezionato")
	}
	// intestazione di gruppo: non si apre
	lst.Select(0)
	if !openBtn.Disabled() {
		t.Fatal("intestazione selezionabile")
	}
	// esempio biologico
	list := examples.List(i18n.Lang())
	idx := 0
	for i, last := 0, ""; i < len(list); i++ {
		if list[i].Group != last {
			last = list[i].Group
			idx++
		}
		if list[i].Group == examples.GroupBio {
			idx += i
			break
		}
	}
	lst.Select(idx)
	test.Tap(openBtn)
	want := filepath.Join(dir, "bio", "it", "qc-fastq.pipe.yaml")
	if a.path != want || !a.trusted || !a.live.Checked {
		t.Fatalf("aperto %q (fidato %v)", a.path, a.trusted)
	}
	for _, f := range []string{"bio/data/reads.fastq", "bio/environment.yml", "advanced/data/auth.log", "it/auth-esempio.log"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	// salvataggio nella copia dell'utente; riaperto senza ripristino resta la modifica
	a.p.Name = "modificato"
	a.saveTo(a.path)
	a.examplesDialog()
	a.win.Canvas().Overlays().Remove(a.win.Canvas().Overlays().Top())
	if _, err := examples.Open(list[idx-3], false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(want); !strings.Contains(string(b), "modificato") {
		t.Fatal("modifica dell'utente persa")
	}
}

// I testi interni di Fyne seguono la lingua dell'interfaccia.
func TestFyneLang(t *testing.T) {
	defer func() { i18n.SetLang(i18n.Italian); syncFyneLang() }()
	i18n.SetLang(i18n.Italian)
	syncFyneLang()
	if lang.L("Yes") != "Sì" || lang.L("Cancel") != "Annulla" || lang.L("Create Folder") != "Crea cartella" {
		t.Fatalf("italiano: %q %q", lang.L("Yes"), lang.L("Cancel"))
	}
	i18n.SetLang(i18n.English)
	syncFyneLang()
	if lang.L("Yes") != "Yes" || lang.L("Save") != "Save" {
		t.Fatalf("inglese: %q", lang.L("Yes"))
	}
}

// Le preferenze di DataPipe si copiano solo se PipeNode Studio non ne ha.
func TestMigrateLegacyPrefs(t *testing.T) {
	root := t.TempDir()
	if migrateLegacyPrefs(root) {
		t.Fatal("niente da copiare")
	}
	os.MkdirAll(filepath.Join(root, legacyAppID), 0o700)
	os.WriteFile(filepath.Join(root, legacyAppID, "preferences.json"), []byte(`{"lingua":"en"}`), 0o600)
	if !migrateLegacyPrefs(root) {
		t.Fatal("preferenze non copiate")
	}
	if b, _ := os.ReadFile(filepath.Join(root, appID, "preferences.json")); string(b) != `{"lingua":"en"}` {
		t.Fatalf("copia: %s", b)
	}
	os.WriteFile(filepath.Join(root, appID, "preferences.json"), []byte(`{}`), 0o600)
	if migrateLegacyPrefs(root) {
		t.Fatal("preferenze nuove sovrascritte")
	}
}
