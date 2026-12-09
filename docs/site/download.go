// PipeNode Studio — Guido Cauli
//
// Pagina Download del sito: i file dell'ultima release di GitHub, ordinati
// per sistema operativo. L'elenco è generato con il sito (da un JSON della
// release passato con -release) e aggiornato nel browser dall'API di GitHub,
// così resta attuale anche quando il sito non viene ricostruito; i
// collegamenti scaricano direttamente i file.
package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"regexp"
	"strings"
)

const latestAPI = "https://api.github.com/repos/guidocauli/pipenode-studio/releases/latest"

// release è la parte della risposta dell'API di GitHub che serve alla pagina.
type release struct {
	Tag       string  `json:"tag_name"`
	Published string  `json:"published_at"`
	Assets    []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// dlRule assegna un file a un sistema con una descrizione; le regole sono
// condivise con lo script della pagina (stesso ordine, stessa priorità).
type dlRule struct {
	Re    string `json:"re"`
	Group string `json:"g"`
	Label string `json:"l"` // chiave di dlText
}

var dlRules = []dlRule{
	{`^pipenode-windows-setup\.exe$`, "windows", "win_setup"},
	{`^pipenode-windows\.zip$`, "windows", "win_zip"},
	{`^pipenode-macos\.pkg$`, "macos", "mac_pkg"},
	{`^pipenode-macos\.dmg$`, "macos", "mac_dmg"},
	{`^pipenode-macos-app\.zip$`, "macos", "mac_app"},
	{`^pipenode-macos\.zip$`, "macos", "mac_cli"},
	{`_amd64\.deb$`, "linux", "deb_x64"},
	{`_arm64\.deb$`, "linux", "deb_arm"},
	{`\.x86_64\.rpm$`, "linux", "rpm_x64"},
	{`\.aarch64\.rpm$`, "linux", "rpm_arm"},
	{`-x86_64\.pkg\.tar\.zst$`, "linux", "arch_x64"},
	{`-aarch64\.pkg\.tar\.zst$`, "linux", "arch_arm"},
	{`^pipenode-linux\.tar\.gz$`, "linux", "linux_tgz"},
	{`-src\.tar\.gz$`, "other", "src"},
	{`-bin\.tar\.gz$`, "other", "bin"},
	{`-manual\.pdf$`, "other", "pdf_en"},
	{`-manuale\.pdf$`, "other", "pdf_it"},
}

var dlGroups = []string{"windows", "macos", "linux", "other"}

// dlText sono i testi della pagina nelle due lingue.
var dlText = map[string]map[string]string{
	"en": {
		"title": "Download", "intro": "The files of the latest release, ordered by operating system. The download starts directly.",
		"version": "Version", "released": "released on", "loading": "Loading the list of files…",
		"error":   "The list of files could not be loaded now: please try again in a few minutes.",
		"yours":   "Your system",
		"windows": "Windows", "macos": "macOS", "linux": "Linux", "other": "Source code and manuals",
		"win_setup": "Installer (Windows 10/11, 64-bit)", "win_zip": "Portable package (zip)",
		"mac_pkg": "Installer (.pkg, Apple silicon and Intel)", "mac_dmg": "Disk image (.dmg, Apple silicon and Intel)",
		"mac_app": "Application (zip, Apple silicon and Intel)", "mac_cli": "Command line and browser editor (zip)",
		"deb_x64": "Debian, Ubuntu (.deb, x86-64)", "deb_arm": "Debian, Ubuntu (.deb, ARM64)",
		"rpm_x64": "RHEL, AlmaLinux, Fedora (.rpm, x86-64)", "rpm_arm": "RHEL, AlmaLinux, Fedora (.rpm, ARM64)",
		"arch_x64": "Arch Linux (x86-64)", "arch_arm": "Arch Linux (ARM64)",
		"linux_tgz": "Portable package (tar.gz)", "src": "Source code", "bin": "All the packages built on Linux",
		"pdf_en": "User manual (English, PDF)", "pdf_it": "User manual (Italian, PDF)",
		"install":      "Installation",
		"install_text": "Debian and Ubuntu: `sudo apt install ./<file>.deb` · RHEL, AlmaLinux, Fedora: `sudo dnf install ./<file>.rpm` · Arch: `sudo pacman -U <file>.pkg.tar.zst` · Windows: run the installer · macOS: open the `.pkg` (not notarised: right click → Open). The packages install their dependencies and the examples; the details are in the manual.",
		"manual":       "Installation in the manual",
	},
	"it": {
		"title": "Download", "intro": "I file dell'ultima release, ordinati per sistema operativo. Lo scaricamento parte direttamente.",
		"version": "Versione", "released": "pubblicata il", "loading": "Caricamento dell'elenco dei file…",
		"error":   "Non è stato possibile caricare l'elenco dei file: riprovare tra qualche minuto.",
		"yours":   "Il sistema in uso",
		"windows": "Windows", "macos": "macOS", "linux": "Linux", "other": "Codice sorgente e manuali",
		"win_setup": "Programma di installazione (Windows 10/11, 64 bit)", "win_zip": "Pacchetto portabile (zip)",
		"mac_pkg": "Programma di installazione (.pkg, Apple silicon e Intel)", "mac_dmg": "Immagine disco (.dmg, Apple silicon e Intel)",
		"mac_app": "Applicazione (zip, Apple silicon e Intel)", "mac_cli": "Riga di comando ed editor nel browser (zip)",
		"deb_x64": "Debian, Ubuntu (.deb, x86-64)", "deb_arm": "Debian, Ubuntu (.deb, ARM64)",
		"rpm_x64": "RHEL, AlmaLinux, Fedora (.rpm, x86-64)", "rpm_arm": "RHEL, AlmaLinux, Fedora (.rpm, ARM64)",
		"arch_x64": "Arch Linux (x86-64)", "arch_arm": "Arch Linux (ARM64)",
		"linux_tgz": "Pacchetto portabile (tar.gz)", "src": "Codice sorgente", "bin": "Tutti i pacchetti compilati su Linux",
		"pdf_en": "Manuale d'uso (inglese, PDF)", "pdf_it": "Manuale d'uso (italiano, PDF)",
		"install":      "Installazione",
		"install_text": "Debian e Ubuntu: `sudo apt install ./<file>.deb` · RHEL, AlmaLinux, Fedora: `sudo dnf install ./<file>.rpm` · Arch: `sudo pacman -U <file>.pkg.tar.zst` · Windows: eseguire il programma di installazione · macOS: aprire il `.pkg` (non notarizzato: clic destro → Apri). I pacchetti installano le dipendenze e gli esempi; i dettagli sono nel manuale.",
		"manual":       "Installazione nel manuale",
	},
}

// loadRelease legge il JSON della release (vuoto o illeggibile: nil).
func loadRelease(path string) *release {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var r release
	if json.Unmarshal(b, &r) != nil || r.Tag == "" || len(r.Assets) == 0 {
		return nil
	}
	return &r
}

var dlRes = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(dlRules))
	for i, r := range dlRules {
		out[i] = regexp.MustCompile(r.Re)
	}
	return out
}()

// classify restituisce gruppo ed etichetta di un file.
func classify(name string) (string, string) {
	for i, re := range dlRes {
		if re.MatchString(name) {
			return dlRules[i].Group, dlRules[i].Label
		}
	}
	return "other", ""
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// downloadList è l'elenco dei file per sistema (stesso markup dello script).
func downloadList(code string, r *release) string {
	T := dlText[code]
	esc := template.HTMLEscapeString
	var b strings.Builder
	fmt.Fprintf(&b, `<p class="dl-ver">%s <b>%s</b>`, esc(T["version"]), esc(strings.TrimPrefix(r.Tag, "v")))
	if len(r.Published) >= 10 {
		fmt.Fprintf(&b, ` — %s %s`, esc(T["released"]), esc(r.Published[:10]))
	}
	b.WriteString(`</p>`)
	for _, g := range dlGroups {
		var rows []string
		for _, ru := range dlRules {
			if ru.Group != g {
				continue
			}
			for _, a := range r.Assets {
				if gg, l := classify(a.Name); gg == g && l == ru.Label {
					rows = append(rows, dlRow(T[l], a))
				}
			}
		}
		for _, a := range r.Assets { // file non previsti dalle regole
			if gg, l := classify(a.Name); gg == g && l == "" {
				rows = append(rows, dlRow(a.Name, a))
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, `<section class="dl-group" data-os="%s"><h2>%s</h2><ul class="dl">%s</ul></section>`, g, esc(T[g]), strings.Join(rows, ""))
	}
	return b.String()
}

func dlRow(label string, a asset) string {
	esc := template.HTMLEscapeString
	return fmt.Sprintf(`<li><a href="%s" download><span class="dl-label">%s</span><span class="dl-file">%s</span><span class="dl-size">%s</span></a></li>`,
		esc(a.URL), esc(label), esc(a.Name), esc(humanSize(a.Size)))
}

// downloadHTML è il corpo della pagina Download; manual è l'indirizzo del
// capitolo sull'installazione ("" se assente).
func downloadHTML(code string, r *release, manual string) template.HTML {
	T := dlText[code]
	esc := template.HTMLEscapeString
	var b strings.Builder
	fmt.Fprintf(&b, `<h1>%s</h1><p>%s</p>`, esc(T["title"]), esc(T["intro"]))
	b.WriteString(`<div id="dl-list">`)
	if r != nil {
		b.WriteString(downloadList(code, r))
	} else {
		fmt.Fprintf(&b, `<p class="dl-msg">%s</p>`, esc(T["loading"]))
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<h2>%s</h2><p>%s</p>`, esc(T["install"]), inline(T["install_text"]))
	if manual != "" {
		fmt.Fprintf(&b, `<p><a class="btn" href="%s">%s</a></p>`, esc(manual), esc(T["manual"]))
	}
	cfg, _ := json.Marshal(map[string]interface{}{"api": latestAPI, "rules": dlRules, "text": T, "groups": dlGroups})
	fmt.Fprintf(&b, `<script>window.PNS_DL=%s;</script><script src="../download.js"></script>`, cfg)
	return template.HTML(b.String())
}

// downloadJS aggiorna l'elenco dall'API di GitHub ed evidenzia il sistema in uso.
const downloadJS = `// PipeNode Studio — Guido Cauli
// Pagina Download: elenco dei file dell'ultima release, dall'API di GitHub.
(function () {
  var C = window.PNS_DL, box = document.getElementById('dl-list');
  if (!C || !box) return;
  var T = C.text, rules = C.rules.map(function (r) { return {re: new RegExp(r.re), g: r.g, l: r.l}; });
  function esc(s) { return String(s).replace(/[&<>"]/g, function (c) { return {'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[c]; }); }
  function size(n) { return n >= 1048576 ? (n / 1048576).toFixed(1) + ' MB' : n >= 1024 ? Math.round(n / 1024) + ' KB' : n + ' B'; }
  function classify(name) { for (var i = 0; i < rules.length; i++) if (rules[i].re.test(name)) return rules[i]; return {g: 'other', l: ''}; }
  function row(label, a) {
    return '<li><a href="' + esc(a.browser_download_url) + '" download><span class="dl-label">' + esc(label) +
      '</span><span class="dl-file">' + esc(a.name) + '</span><span class="dl-size">' + size(a.size) + '</span></a></li>';
  }
  function mine() {
    var p = ((navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || navigator.userAgent || '').toLowerCase();
    if (p.indexOf('win') >= 0) return 'windows';
    if (p.indexOf('mac') >= 0) return 'macos';
    if (p.indexOf('linux') >= 0 || p.indexOf('x11') >= 0 || p.indexOf('bsd') >= 0) return 'linux';
    return '';
  }
  // il sistema in uso: primo ed evidenziato
  function mark() {
    var os = mine(), sec = os && box.querySelector('.dl-group[data-os="' + os + '"]');
    if (!sec) return;
    sec.classList.add('mine');
    var h = sec.querySelector('h2');
    if (h && !h.querySelector('.dl-yours')) h.insertAdjacentHTML('beforeend', ' <span class="dl-yours">' + esc(T.yours) + '</span>');
    var ver = box.querySelector('.dl-ver');
    box.insertBefore(sec, ver ? ver.nextSibling : box.firstChild);
  }
  function render(r) {
    var html = '<p class="dl-ver">' + esc(T.version) + ' <b>' + esc(r.tag_name.replace(/^v/, '')) + '</b>' +
      (r.published_at ? ' — ' + esc(T.released) + ' ' + esc(r.published_at.slice(0, 10)) : '') + '</p>';
    C.groups.forEach(function (g) {
      var rows = [];
      rules.forEach(function (ru) {
        if (ru.g !== g) return;
        r.assets.forEach(function (a) { var c = classify(a.name); if (c.g === g && c.l === ru.l) rows.push(row(T[ru.l], a)); });
      });
      r.assets.forEach(function (a) { var c = classify(a.name); if (c.g === g && !c.l) rows.push(row(a.name, a)); });
      if (rows.length) html += '<section class="dl-group" data-os="' + g + '"><h2>' + esc(T[g]) + '</h2><ul class="dl">' + rows.join('') + '</ul></section>';
    });
    box.innerHTML = html;
    mark();
  }
  mark();
  fetch(C.api, {headers: {Accept: 'application/vnd.github+json'}})
    .then(function (res) { if (!res.ok) throw new Error(res.status); return res.json(); })
    .then(function (r) { if (r && r.tag_name && r.assets && r.assets.length) render(r); })
    .catch(function () {
      if (!box.querySelector('.dl-group')) box.innerHTML = '<p class="dl-msg">' + esc(T.error) + '</p>';
    });
})();
`

const downloadCSS = `
.dl-ver { color: var(--muted); }
.dl-group h2 { display: flex; align-items: center; gap: 10px; }
.dl-yours { font-size: 13px; font-weight: 600; color: var(--bg); background: var(--accent); border-radius: 10px; padding: 1px 9px; }
.dl-group.mine ul.dl a { border-color: var(--accent); }
ul.dl { list-style: none; padding: 0; margin: 10px 0 0; display: grid; gap: 8px; }
ul.dl a { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 16px; padding: 10px 14px; border: 1px solid var(--border);
  border-radius: 8px; background: var(--panel); color: var(--text); }
ul.dl a:hover { text-decoration: none; border-color: var(--accent); background: var(--panel2); }
.dl-label { font-weight: 600; }
.dl-file { grid-column: 1; font-family: var(--mono); font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
.dl-size { grid-column: 2; grid-row: 1 / span 2; align-self: center; color: var(--muted); font-size: 14px; white-space: nowrap; }
.dl-msg { color: var(--muted); }
`
