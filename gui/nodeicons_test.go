//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"fyne.io/fyne/v2/canvas"
)

// Ogni tipo della palette ha un'icona, l'SVG si rasterizza e l'editor nel
// browser usa gli stessi disegni.
func TestNodeIcons(t *testing.T) {
	js, err := os.ReadFile("../web/static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paletteTypes() {
		body, ok := nodeIconBody[p.typ]
		if !ok {
			t.Errorf("%s: icona mancante", p.typ)
			continue
		}
		if !bytes.Contains(js, []byte(p.typ+": '"+body+"'")) {
			t.Errorf("%s: icona diversa nell'editor web", p.typ)
		}
		svg := nodeIconSVG(p.typ, colBg)
		if strings.Contains(string(svg), `"C"`) {
			t.Errorf("%s: segnaposto del colore non sostituito", p.typ)
		}
		r := typeIconRes(p.typ)
		if r != typeIconRes(p.typ) {
			t.Errorf("%s: risorsa non riusata", p.typ)
		}
		img := canvas.NewImageFromResource(r)
		if img.Resource == nil {
			t.Errorf("%s: risorsa nulla", p.typ)
		}
	}
}
