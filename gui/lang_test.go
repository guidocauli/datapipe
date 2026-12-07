//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"regexp"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// texts raccoglie i testi visibili di un albero di oggetti.
func texts(o fyne.CanvasObject, out *[]string) {
	if tt, ok := o.(interface{ ToolTip() string }); ok {
		*out = append(*out, tt.ToolTip())
	}
	switch w := o.(type) {
	case *widget.Label:
		*out = append(*out, w.Text)
	case *widget.Button:
		*out = append(*out, w.Text)
	case *widget.Check:
		*out = append(*out, w.Text)
	case *widget.Select:
		*out = append(*out, w.Options...)
	case *widget.Entry:
		*out = append(*out, w.PlaceHolder)
	case *widget.RichText:
		*out = append(*out, w.String())
	case *canvas.Text:
		*out = append(*out, w.Text)
	case *container.AppTabs:
		for _, it := range w.Items {
			*out = append(*out, it.Text)
			texts(it.Content, out)
		}
	case *container.Split:
		texts(w.Leading, out)
		texts(w.Trailing, out)
	case *container.Scroll:
		texts(w.Content, out)
	case *fyne.Container:
		for _, c := range w.Objects {
			texts(c, out)
		}
	case fyne.Widget:
		r := test.WidgetRenderer(w)
		for _, c := range r.Objects() {
			texts(c, out)
		}
	}
}

var italianRe = regexp.MustCompile(`(?i)[àèéìòù]|\b(il|gli|della|delle|nessun[oa]?|nodo|nodi|righe|esegui|salva|apri|cartella|comando|programma|anteprima|ingress[oi]|uscit[ae]|valore|elimina|aggiungi|sono|testo|variabil[ei]|seleziona|congela|modell[oi]|completo)\b`)

// Con la lingua inglese l'interfaccia non deve mostrare testi italiani.
func TestGUIEnglish(t *testing.T) {
	i18n.SetLang(i18n.English)
	defer i18n.SetLang(i18n.Italian)
	test.NewTempApp(t)
	a := newApp(fyne.CurrentApp(), "test")
	t.Cleanup(a.shutdown)
	a.win.Resize(fyne.NewSize(1480, 900))
	var all []string
	collect := func() { texts(a.win.Content(), &all) }
	collect()
	for _, typ := range []string{"input", "command", "script", "condition", "merge", "output", "foreach", "subpipeline"} {
		a.addNode(typ)
		a.renderInspector()
		collect()
	}
	a.selectNode("")
	a.renderInspector()
	collect()
	snap(t, a, "english.png")
	var bad []string
	seen := map[string]bool{}
	for _, s := range all {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		if italianRe.MatchString(s) {
			bad = append(bad, s)
		}
	}
	if len(bad) > 0 {
		t.Fatalf("testi in italiano con la lingua inglese:\n%s", strings.Join(bad, "\n"))
	}
	if len(seen) < 60 {
		t.Fatalf("raccolti solo %d testi", len(seen))
	}
	tips := strings.Join(all, "\n")
	if !strings.Contains(tips, "Full run — ") || !strings.Contains(tips, "Save as — ") {
		t.Fatal("pulsanti non tradotti")
	}
}
