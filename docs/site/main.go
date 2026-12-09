// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Sito della documentazione: pagine HTML statiche generate dal manuale
// (docs/manual/<lingua>.md, un capitolo per pagina) e dai README, con
// indice, navigazione tra i capitoli, cambio di lingua e ricerca.
//
//	go run ./docs/site -o _site
//
// Il sito usa solo percorsi relativi: funziona da una sottocartella (GitHub
// Pages) e aperto dal disco.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"

	"github.com/guidocauli/pipenode-studio/docs"
)

const repo = "https://github.com/guidocauli/pipenode-studio"

type lang struct {
	Code, Name, Readme, Manual, Contents, Search, Prev, Next, Home, Source, Download, Changelog, NoResults string
	Disclaimer                                                                                             string
}

var langs = []lang{
	{"en", "English", "README.md", "User manual", "Contents", "Search the manual", "Previous", "Next", "Home",
		"Source code", "Download", "Changelog", "No results",
		"Free software under the GNU AGPL-3.0-or-later, provided \"as is\", without warranty of any kind. " +
			"The author accepts no liability for damage, data loss or incorrect results arising from its use; " +
			"results of biological analyses are not intended for diagnosis or clinical decisions."},
	{"it", "Italiano", "README.it.md", "Manuale d'uso", "Indice", "Cerca nel manuale", "Precedente", "Successivo", "Home",
		"Codice sorgente", "Download", "Novità", "Nessun risultato",
		"Software libero distribuito con la licenza GNU AGPL-3.0-or-later, fornito «così com'è», senza garanzie di alcun tipo. " +
			"L'autore non risponde di danni, perdite di dati o risultati errati derivanti dal suo utilizzo; " +
			"i risultati delle analisi biologiche non sono destinati alla diagnosi né a decisioni cliniche."},
}

type image struct {
	After   string `json:"after"`
	Image   string `json:"image"`
	Caption string `json:"caption"`
}

type chapter struct {
	Title, Slug string
	HTML        template.HTML
	Subs        []sub
}

type sub struct{ Title, ID string }

type page struct {
	L         lang
	Other     lang
	Title     string
	Root      string // percorso relativo alla radice del sito
	OtherURL  string
	Chapters  []chapter
	Current   int // capitolo attuale (-1 = indice o home)
	Body      template.HTML
	Prev      *chapter
	Next      *chapter
	Version   string
	IsManual  bool
	IsHome    bool
	IsDl      bool // pagina Download
	SearchURL string
}

// releaseJSON: JSON dell'ultima release (API di GitHub) per l'elenco
// statico della pagina Download; vuoto = solo l'elenco caricato dal browser.
var releaseJSON string

var md = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

func render(src string) template.HTML {
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		log.Fatal(err)
	}
	return template.HTML(b.String())
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	r := strings.NewReplacer("à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u", "'", "", "’", "")
	s = slugRe.ReplaceAllString(strings.ToLower(r.Replace(s)), "-")
	return strings.Trim(s, "-")
}

var h3Re = regexp.MustCompile(`<h3 id="([^"]+)">(.*?)</h3>`)

// withImages aggiunge le immagini dopo il primo paragrafo dei capitoli o
// delle sezioni indicati (come per il manuale PDF).
func withImages(title, body string, imgs []image, root, lang string) string {
	lines := strings.Split(body, "\n")
	var out []string
	pending := ""
	for _, im := range imgs {
		if im.After == "## "+title {
			pending = figure(im, root, lang)
		}
	}
	inCode := false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			inCode = !inCode
		}
		if !inCode && strings.HasPrefix(l, "### ") {
			for _, im := range imgs {
				if im.After == strings.TrimSpace(l) {
					pending = figure(im, root, lang)
				}
			}
		}
		out = append(out, l)
		// fine del primo paragrafo dopo il titolo: riga vuota dopo testo
		if pending != "" && !inCode && strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "#") &&
			(i+1 == len(lines) || strings.TrimSpace(lines[i+1]) == "") {
			out = append(out, "", pending)
			pending = ""
		}
	}
	return strings.Join(out, "\n")
}

func figure(im image, root, lang string) string {
	file := lang + "-" + im.Image + ".png"
	return fmt.Sprintf(`<figure><a href="%[1]simg/%[2]s"><img src="%[1]simg/%[2]s" alt="" loading="lazy"></a><figcaption>%[3]s</figcaption></figure>`,
		root, file, template.HTMLEscapeString(strings.ReplaceAll(im.Caption, "*", "")))
}

var linkRe = regexp.MustCompile(`href="([^"#:]+)(#[^"]*)?"`)

// readmeHTML: i collegamenti a file del repository puntano a GitHub.
func readmeHTML(path string) template.HTML {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	src := string(b)
	// la riga "Leggi in italiano" / "Read in English" la sostituisce il selettore della lingua
	src = regexp.MustCompile(`\*\[(Leggi in italiano|Read in English)\]\([^)]*\)\*( · )?`).ReplaceAllString(src, "")
	h := string(render(src))
	h = linkRe.ReplaceAllStringFunc(h, func(m string) string {
		g := linkRe.FindStringSubmatch(m)
		return fmt.Sprintf(`href="%s/blob/main/%s%s"`, repo, g[1], g[2])
	})
	return template.HTML(h)
}

type entry struct {
	Title string `json:"t"`
	URL   string `json:"u"`
	Text  string `json:"x"`
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func plain(h string) string {
	s := tagRe.ReplaceAllString(h, " ")
	s = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&", "&quot;", `"`, "&#39;", "'").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func main() {
	out := flag.String("o", "_site", "cartella del sito")
	root := flag.String("root", ".", "radice del repository")
	version := flag.String("version", "", "versione mostrata (default da main.go)")
	flag.StringVar(&releaseJSON, "release", "", "JSON dell'ultima release (API di GitHub) per la pagina Download")
	flag.Parse()
	build(*out, *root, *version)
	fmt.Println("sito scritto in", *out)
}

// build scrive il sito in out dal repository in root.
func build(outDir, rootDir, ver string) {
	out, root, version := &outDir, &rootDir, &ver
	if *version == "" {
		if b, err := os.ReadFile(filepath.Join(*root, "main.go")); err == nil {
			if m := regexp.MustCompile(`const version = "([^"]+)"`).FindSubmatch(b); m != nil {
				*version = string(m[1])
			}
		}
	}
	var images map[string][]image
	if b, err := os.ReadFile(filepath.Join(*root, "docs", "manual", "images.json")); err == nil {
		json.Unmarshal(b, &images)
	}
	tpl := template.Must(template.New("page").Parse(pageTpl))
	write := func(rel string, p *page) {
		var b bytes.Buffer
		if err := tpl.Execute(&b, p); err != nil {
			log.Fatal(err)
		}
		dst := filepath.Join(*out, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, b.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(*out, "img"), 0o755)
	if ents, err := os.ReadDir(filepath.Join(*root, "docs", "manual", "img")); err == nil {
		for _, e := range ents {
			b, _ := os.ReadFile(filepath.Join(*root, "docs", "manual", "img", e.Name()))
			os.WriteFile(filepath.Join(*out, "img", e.Name()), b, 0o644)
		}
	}
	if b, err := os.ReadFile(filepath.Join(*root, "assets", "icon", "pipenode.svg")); err == nil {
		os.WriteFile(filepath.Join(*out, "icon.svg"), b, 0o644)
	}
	os.WriteFile(filepath.Join(*out, "style.css"), []byte(css+lightboxCSS+downloadCSS), 0o644)
	os.WriteFile(filepath.Join(*out, "lightbox.js"), []byte(lightboxJS), 0o644)
	os.WriteFile(filepath.Join(*out, "download.js"), []byte(downloadJS), 0o644)
	rel := loadRelease(releaseJSON)
	os.WriteFile(filepath.Join(*out, "search.js"), []byte(searchJS), 0o644)
	os.WriteFile(filepath.Join(*out, ".nojekyll"), nil, 0o644)

	for li, L := range langs {
		other := langs[1-li]
		title, secs := docs.Sections(L.Code)
		_, otherSecs := docs.Sections(other.Code)
		var chs []chapter
		var index []entry
		for i, s := range secs {
			c := chapter{Title: s.Title, Slug: fmt.Sprintf("%02d-%s", i+1, slug(s.Title))}
			body := withImages(s.Title, s.Body, images[L.Code], "../../", L.Code)
			c.HTML = render(body)
			for _, m := range h3Re.FindAllStringSubmatch(string(c.HTML), -1) {
				c.Subs = append(c.Subs, sub{Title: plain(m[2]), ID: m[1]})
			}
			chs = append(chs, c)
			// ricerca: un elemento per capitolo e uno per sezione
			parts := regexp.MustCompile(`<h3 id="`).Split(string(c.HTML), -1)
			index = append(index, entry{Title: s.Title, URL: c.Slug + ".html", Text: plain(parts[0])})
			for j, p := range parts[1:] {
				if j < len(c.Subs) {
					index = append(index, entry{Title: s.Title + " › " + c.Subs[j].Title, URL: c.Slug + ".html#" + c.Subs[j].ID,
						Text: plain(p[strings.Index(p, ">")+1:])})
				}
			}
		}
		otherSlugs := make([]string, len(otherSecs))
		for i, s := range otherSecs {
			otherSlugs[i] = fmt.Sprintf("%02d-%s", i+1, slug(s.Title))
		}
		ij, _ := json.Marshal(index)
		os.MkdirAll(filepath.Join(*out, L.Code, "manual"), 0o755)
		os.WriteFile(filepath.Join(*out, L.Code, "manual", "search.json"), ij, 0o644)
		os.WriteFile(filepath.Join(*out, L.Code, "manual", "search-data.js"), []byte("window.DP_SEARCH="+string(ij)+";\n"), 0o644)

		base := page{L: L, Other: other, Chapters: chs, Version: *version}
		// home: il README della lingua
		home := base
		home.Title, home.Root, home.Current = "PipeNode Studio", "../", -1
		home.OtherURL = "../" + other.Code + "/index.html"
		home.Body = homeHTML(L, chs, images[L.Code], string(readmeHTML(filepath.Join(*root, L.Readme))))
		home.IsHome = true
		write(L.Code+"/index.html", &home)
		// Download: i file dell'ultima release per sistema operativo
		dl := base
		dl.Title, dl.Root, dl.Current, dl.IsDl = dlText[L.Code]["title"]+" — PipeNode Studio", "../", -1, true
		dl.OtherURL = "../" + other.Code + "/download.html"
		install := ""
		if len(chs) > 1 {
			install = "manual/" + chs[1].Slug + ".html" // secondo capitolo: Installazione
		}
		dl.Body = downloadHTML(L.Code, rel, install)
		write(L.Code+"/download.html", &dl)
		// indice del manuale
		toc := base
		toc.Title, toc.Root, toc.Current, toc.IsManual = title, "../../", -1, true
		toc.OtherURL = "../../" + other.Code + "/manual/index.html"
		var tb strings.Builder
		fmt.Fprintf(&tb, "<h1>%s</h1><ol class=\"toc\">", template.HTMLEscapeString(title))
		for _, c := range chs {
			fmt.Fprintf(&tb, `<li><a href="%s.html">%s</a>`, c.Slug, template.HTMLEscapeString(c.Title))
			if len(c.Subs) > 0 {
				tb.WriteString("<ul>")
				for _, s := range c.Subs {
					fmt.Fprintf(&tb, `<li><a href="%s.html#%s">%s</a></li>`, c.Slug, s.ID, template.HTMLEscapeString(s.Title))
				}
				tb.WriteString("</ul>")
			}
			tb.WriteString("</li>")
		}
		tb.WriteString("</ol>")
		toc.Body = template.HTML(tb.String())
		write(L.Code+"/manual/index.html", &toc)
		// capitoli
		for i := range chs {
			p := base
			p.Title, p.Root, p.Current, p.IsManual = chs[i].Title+" — "+title, "../../", i, true
			p.Body = template.HTML("<h1>" + template.HTMLEscapeString(chs[i].Title) + "</h1>" + string(chs[i].HTML))
			if i < len(otherSlugs) {
				p.OtherURL = "../../" + other.Code + "/manual/" + otherSlugs[i] + ".html"
			}
			if i > 0 {
				p.Prev = &chs[i-1]
			}
			if i+1 < len(chs) {
				p.Next = &chs[i+1]
			}
			write(L.Code+"/manual/"+chs[i].Slug+".html", &p)
		}
	}
	// radice: inglese, o italiano se il browser lo preferisce
	os.WriteFile(filepath.Join(*out, "index.html"), []byte(rootHTML), 0o644)
}

const rootHTML = `<!doctype html>
<html><head><meta charset="utf-8"><title>PipeNode Studio</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<script>location.replace((navigator.language || "").toLowerCase().startsWith("it") ? "it/index.html" : "en/index.html")</script>
</head><body><p><a href="en/index.html">PipeNode Studio — English</a> · <a href="it/index.html">PipeNode Studio — Italiano</a></p></body></html>
`

const pageTpl = `<!doctype html>
<html lang="{{.L.Code}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="icon" href="{{.Root}}icon.svg">
<link rel="stylesheet" href="{{.Root}}style.css">
</head>
<body>
<header>
  <a class="brand" href="{{.Root}}{{.L.Code}}/index.html"><img src="{{.Root}}icon.svg" alt=""> PipeNode Studio</a>
  <nav>
    <a href="{{.Root}}{{.L.Code}}/manual/index.html"{{if .IsManual}} class="on"{{end}}>{{.L.Manual}}</a>
    <a href="{{.Root}}{{.L.Code}}/download.html"{{if .IsDl}} class="on"{{end}}>{{.L.Download}}</a>
    <a href="https://github.com/guidocauli/pipenode-studio/blob/main/CHANGELOG.md">{{.L.Changelog}}</a>
    <a href="https://github.com/guidocauli/pipenode-studio">{{.L.Source}}</a>
    <a class="lang" href="{{.OtherURL}}">{{.Other.Name}}</a>
  </nav>
</header>
<div class="wrap{{if .IsManual}} manual{{end}}{{if .IsHome}} home{{end}}">
{{if .IsManual}}
<aside>
  <input id="q" type="search" placeholder="{{.L.Search}}" autocomplete="off" data-none="{{.L.NoResults}}">
  <div id="results"></div>
  <ol class="chapters">
  {{range $i, $c := .Chapters}}<li{{if eq $i $.Current}} class="on"{{end}}><a href="{{$c.Slug}}.html">{{$c.Title}}</a>
    {{if eq $i $.Current}}{{if $c.Subs}}<ul>{{range $c.Subs}}<li><a href="#{{.ID}}">{{.Title}}</a></li>{{end}}</ul>{{end}}{{end}}</li>
  {{end}}</ol>
</aside>
{{end}}
<main>
{{.Body}}
{{if or .Prev .Next}}<div class="pn">
  {{with .Prev}}<a class="prev" href="{{.Slug}}.html">← {{.Title}}</a>{{else}}<span></span>{{end}}
  {{with .Next}}<a class="next" href="{{.Slug}}.html">{{.Title}} →</a>{{end}}
</div>{{end}}
</main>
</div>
<footer>PipeNode Studio {{.Version}} — Guido Cauli &lt;guido.cauli@gmail.com&gt;<p class="disclaimer">{{.L.Disclaimer}}</p></footer>
{{if .IsManual}}<script src="search-data.js"></script><script src="{{.Root}}search.js"></script>{{end}}
<script src="{{.Root}}lightbox.js"></script>
</body>
</html>
`

const searchJS = `// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Ricerca nel manuale: tutte le parole cercate, nel titolo o nel testo.
(function () {
  var q = document.getElementById('q'), res = document.getElementById('results');
  var data = window.DP_SEARCH || [];
  function esc(s) { return s.replace(/[&<>"]/g, function (c) { return {'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[c]; }); }
  function norm(s) { return s.toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
  q.addEventListener('input', function () {
    var words = norm(q.value).split(/\s+/).filter(Boolean);
    res.innerHTML = '';
    if (!words.length) return;
    var hits = [];
    data.forEach(function (e) {
      var t = norm(e.t), x = norm(e.x), score = 0;
      for (var i = 0; i < words.length; i++) {
        var w = words[i];
        if (t.indexOf(w) >= 0) score += 10; else if (x.indexOf(w) >= 0) score += 1; else return;
      }
      var at = x.indexOf(words[0]), from = Math.max(0, at - 40);
      hits.push({e: e, s: score, snip: at >= 0 ? (from ? '…' : '') + e.x.substr(from, 120) + '…' : ''});
    });
    hits.sort(function (a, b) { return b.s - a.s; });
    if (!hits.length) { res.innerHTML = '<p class="none">' + esc(q.dataset.none) + '</p>'; return; }
    hits.slice(0, 12).forEach(function (h) {
      var a = document.createElement('a');
      a.href = h.e.u;
      a.innerHTML = '<b>' + esc(h.e.t) + '</b><span>' + esc(h.snip) + '</span>';
      res.appendChild(a);
    });
  });
  q.addEventListener('keydown', function (ev) {
    if (ev.key === 'Enter') { var a = res.querySelector('a'); if (a) location.href = a.href; }
    if (ev.key === 'Escape') { q.value = ''; res.innerHTML = ''; }
  });
})();
`

const css = `/* PipeNode Studio — Guido Cauli <guido.cauli@gmail.com> */
:root { --bg: #0e1014; --panel: #161a21; --panel2: #1c212a; --border: #2a313c; --text: #e6e9ef; --muted: #9aa4b2;
  --accent: #4fd1c5; --code: #11151b; --mono: ui-monospace, "JetBrains Mono", "DejaVu Sans Mono", Menlo, Consolas, monospace; }
@media (prefers-color-scheme: light) {
  :root { --bg: #fbfcfd; --panel: #f2f4f7; --panel2: #e9edf2; --border: #d5dbe3; --text: #1b2028; --muted: #5b6573;
    --accent: #0f8c80; --code: #f2f4f7; }
}
* { box-sizing: border-box; }
html { scroll-padding-top: 70px; }
body { margin: 0; background: var(--bg); color: var(--text); font: 16px/1.6 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
a { color: var(--accent); text-decoration: none; }
a:hover { text-decoration: underline; }
header { position: sticky; top: 0; z-index: 2; display: flex; align-items: center; gap: 24px; padding: 10px 24px;
  background: var(--panel); border-bottom: 1px solid var(--border); flex-wrap: wrap; }
.brand { display: flex; align-items: center; gap: 8px; font-weight: 700; font-size: 18px; color: var(--text); }
.brand img { width: 26px; height: 26px; }
nav { display: flex; gap: 18px; flex-wrap: wrap; font-size: 15px; }
nav a { color: var(--muted); }
nav a.on, nav a:hover { color: var(--text); }
nav a.lang { border: 1px solid var(--border); border-radius: 6px; padding: 0 8px; }
.wrap { max-width: 900px; margin: 0 auto; padding: 24px; }
.wrap.manual { max-width: 1240px; display: grid; grid-template-columns: 290px minmax(0, 1fr); gap: 40px; }
aside { position: sticky; top: 70px; align-self: start; max-height: calc(100vh - 90px); overflow: auto; font-size: 14px; padding-right: 6px; }
aside input { width: 100%; padding: 7px 10px; border-radius: 6px; border: 1px solid var(--border); background: var(--panel2); color: var(--text); font: inherit; }
#results a { display: block; padding: 6px 8px; border-radius: 6px; margin-top: 4px; background: var(--panel); color: var(--text); }
#results a span { display: block; color: var(--muted); font-size: 12.5px; }
#results .none { color: var(--muted); }
ol.chapters { list-style: none; padding: 0; margin: 14px 0 0; }
ol.chapters li { margin: 2px 0; }
ol.chapters > li > a { color: var(--muted); display: block; padding: 2px 6px; border-radius: 5px; }
ol.chapters > li.on > a { color: var(--text); background: var(--panel2); font-weight: 600; }
ol.chapters ul { list-style: none; padding-left: 14px; margin: 2px 0 6px; }
ol.chapters ul a { color: var(--muted); font-size: 13px; }
main { min-width: 0; }
h1 { font-size: 30px; line-height: 1.25; margin: 0 0 18px; }
h2 { font-size: 23px; margin: 34px 0 10px; padding-top: 6px; border-top: 1px solid var(--border); }
h3 { font-size: 19px; margin: 28px 0 8px; }
code { font-family: var(--mono); font-size: 0.88em; background: var(--code); border: 1px solid var(--border); border-radius: 4px; padding: 0 4px; }
pre { background: var(--code); border: 1px solid var(--border); border-radius: 8px; padding: 12px 14px; overflow: auto; line-height: 1.45; }
pre code { border: 0; padding: 0; background: none; font-size: 13.5px; }
table { border-collapse: collapse; width: 100%; margin: 12px 0; font-size: 14.5px; display: block; overflow-x: auto; }
th, td { border: 1px solid var(--border); padding: 6px 10px; text-align: left; vertical-align: top; }
th { background: var(--panel); }
figure { margin: 18px 0; }
figure img { max-width: 100%; border: 1px solid var(--border); border-radius: 8px; }
figcaption { color: var(--muted); font-size: 14px; margin-top: 4px; }
ol.toc > li { margin: 6px 0; font-weight: 600; }
ol.toc ul { font-weight: 400; font-size: 15px; }
.pn { display: flex; justify-content: space-between; gap: 16px; margin: 48px 0 12px; padding-top: 16px; border-top: 1px solid var(--border); }
footer { text-align: center; color: var(--muted); font-size: 13px; padding: 30px 0; }
footer .disclaimer { max-width: 760px; margin: 8px auto 0; font-size: 12px; line-height: 1.5; }
.wrap.home { max-width: 1080px; }
.hero h1 { font-size: 40px; margin-bottom: 4px; }
.hero .tagline { font-size: 21px; color: var(--muted); margin-top: 0; }
.cta { display: flex; gap: 10px; flex-wrap: wrap; margin: 20px 0; }
.btn { display: inline-block; padding: 8px 16px; border-radius: 8px; border: 1px solid var(--border); background: var(--panel); color: var(--text); font-weight: 600; }
.btn.primary { background: var(--accent); border-color: var(--accent); color: var(--bg); }
.btn:hover { text-decoration: none; border-color: var(--accent); }
.shot img { box-shadow: 0 8px 30px rgba(0, 0, 0, 0.25); }
.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 16px; margin: 18px 0; }
.card { background: var(--panel); border: 1px solid var(--border); border-radius: 10px; padding: 14px 16px; }
.card h3 { margin: 0 0 6px; font-size: 17px; }
.card p { margin: 6px 0; font-size: 15px; }
.card .links a { display: block; font-size: 14px; }
.gallery { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 18px; }
.gallery figure { margin: 0; }
.readme h2.big { font-size: 26px; }
@media (max-width: 860px) {
  .wrap.manual { display: block; }
  aside { position: static; max-height: none; margin-bottom: 20px; }
}
`
