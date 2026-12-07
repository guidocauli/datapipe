// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Manuale d'uso incorporato nel programma (Markdown, una versione per lingua).
package docs

import (
	"embed"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

//go:embed manual/*.md
var files embed.FS

// Section è un capitolo del manuale.
type Section struct {
	Title string
	Body  string // Markdown, senza il titolo
}

// Manual restituisce il manuale nella lingua indicata ("" = lingua attiva),
// con l'inglese come riserva.
func Manual(lang string) string {
	if lang == "" {
		lang = i18n.Lang()
	}
	b, err := files.ReadFile("manual/" + lang + ".md")
	if err != nil {
		b, _ = files.ReadFile("manual/" + i18n.Fallback + ".md")
	}
	return string(b)
}

// Sections divide il manuale nei capitoli (## titolo); restituisce anche il
// titolo del documento (# titolo).
func Sections(lang string) (title string, out []Section) {
	var cur *Section
	inCode := false
	for _, line := range strings.Split(Manual(lang), "\n") {
		if strings.HasPrefix(line, "```") {
			inCode = !inCode
		}
		switch {
		case !inCode && strings.HasPrefix(line, "# ") && title == "":
			title = strings.TrimSpace(line[2:])
		case !inCode && strings.HasPrefix(line, "## "):
			out = append(out, Section{Title: strings.TrimSpace(line[3:])})
			cur = &out[len(out)-1]
		case cur != nil:
			cur.Body += line + "\n"
		}
	}
	for i := range out {
		out[i].Body = strings.TrimSpace(out[i].Body) + "\n"
	}
	return title, out
}
