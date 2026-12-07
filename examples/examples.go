// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Package examples incorpora gli esempi nel programma, così "Apri esempio…"
// (GUI, editor web) e "pipenode examples" funzionano su ogni piattaforma
// anche senza i file installati: gli esempi si copiano nella cartella
// dell'utente (~/PipeNodeStudio/examples), dove si eseguono e si salvano.
package examples

import (
	"bufio"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed index.json en it advanced bio
var files embed.FS

// FS restituisce gli esempi incorporati (en/, it/, advanced/, bio/).
func FS() fs.FS { return files }

// Gruppi, nell'ordine in cui si mostrano.
const (
	GroupBasic    = "basic"
	GroupAdvanced = "advanced"
	GroupBio      = "bio"
)

var Groups = []string{GroupBasic, GroupAdvanced, GroupBio}

// Example è una pipeline di esempio.
type Example struct {
	Group       string `json:"group"`
	Lang        string `json:"lang"`
	File        string `json:"file"`        // nome del file
	Path        string `json:"path"`        // percorso relativo alla cartella degli esempi (con /)
	Title       string `json:"title"`       // campo name della pipeline
	Description string `json:"description"` // commento iniziale del file
}

func groupDir(group, lang string) string {
	if group == GroupBasic {
		return lang
	}
	return group + "/" + lang
}

// List restituisce gli esempi in una lingua (en o it; altrimenti en).
func List(lang string) []Example {
	if lang != "it" {
		lang = "en"
	}
	order := map[string]int{}
	if b, err := files.ReadFile("index.json"); err == nil {
		var idx map[string][]map[string]any
		if json.Unmarshal(b, &idx) == nil {
			for _, items := range idx {
				for i, it := range items {
					if f, ok := it[lang].(string); ok {
						order[f] = i + 1
					}
				}
			}
		}
	}
	var out []Example
	for _, g := range Groups {
		dir := groupDir(g, lang)
		ents, err := fs.ReadDir(files, dir)
		if err != nil {
			continue
		}
		var list []Example
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".pipe.yaml") {
				continue
			}
			p := dir + "/" + e.Name()
			ex := Example{Group: g, Lang: lang, File: e.Name(), Path: p}
			ex.Title, ex.Description = header(p)
			if ex.Title == "" {
				ex.Title = strings.TrimSuffix(e.Name(), ".pipe.yaml")
			}
			list = append(list, ex)
		}
		sort.SliceStable(list, func(i, j int) bool {
			oi, oj := order[list[i].File], order[list[j].File]
			if oi == 0 {
				oi = 1 << 20
			}
			if oj == 0 {
				oj = 1 << 20
			}
			if oi != oj {
				return oi < oj
			}
			return list[i].File < list[j].File
		})
		out = append(out, list...)
	}
	return out
}

// header legge il commento iniziale (descrizione) e il campo name.
func header(p string) (title, desc string) {
	f, err := files.Open(p)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	inComment := true
	for sc.Scan() {
		l := sc.Text()
		if inComment && strings.HasPrefix(l, "#") {
			lines = append(lines, strings.TrimSpace(strings.TrimPrefix(l, "#")))
			continue
		}
		inComment = false
		if strings.HasPrefix(l, "name:") {
			title = strings.Trim(strings.TrimSpace(strings.TrimPrefix(l, "name:")), `"'`)
			break
		}
	}
	desc = strings.Join(lines, " ")
	if i := strings.Index(desc, "—"); i >= 0 && strings.HasPrefix(desc, "PipeNode Studio") {
		desc = strings.TrimSpace(desc[i+len("—"):])
	}
	if desc != "" {
		desc = strings.ToUpper(desc[:1]) + desc[1:]
	}
	return title, desc
}

// UserDir è la cartella degli esempi dell'utente: PNS_EXAMPLES, se
// impostata, altrimenti ~/PipeNodeStudio/examples.
func UserDir() (string, error) {
	if d := os.Getenv("PNS_EXAMPLES"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "PipeNodeStudio", "examples"), nil
}

// skip esclude i risultati e lo stato locale dei run (se presenti nel sorgente).
func skip(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == "results" || part == ".pipenode" || part == ".datapipe" {
			return true
		}
	}
	return false
}

// Install copia gli esempi in dest. Senza overwrite i file già presenti non
// si toccano (le modifiche dell'utente restano); restituisce i file copiati.
func Install(dest string, overwrite bool) (int, error) {
	if dest == "" {
		return 0, errors.New("examples: empty destination")
	}
	n := 0
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		if skip(p) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		target := filepath.Join(dest, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !overwrite {
			if _, err := os.Lstat(target); err == nil {
				return nil
			}
		}
		b, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(p, ".sh") || strings.HasSuffix(p, ".py") || strings.HasSuffix(p, ".R") {
			mode = 0o755
		}
		if err := os.WriteFile(target, b, mode); err != nil {
			return err
		}
		n++
		return nil
	})
	return n, err
}

// Open installa gli esempi (solo i file mancanti, o tutti con overwrite)
// nella cartella dell'utente e restituisce il percorso locale dell'esempio.
func Open(ex Example, overwrite bool) (string, error) {
	dir, err := UserDir()
	if err != nil {
		return "", err
	}
	if _, err := Install(dir, overwrite); err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.FromSlash(path.Clean(ex.Path))), nil
}

// Find cerca un esempio per nome di file (con o senza .pipe.yaml) o per
// percorso relativo, in entrambe le lingue.
func Find(name string) (Example, bool) {
	name = strings.TrimSuffix(filepath.ToSlash(name), ".pipe.yaml")
	for _, lang := range []string{"en", "it"} {
		for _, ex := range List(lang) {
			if strings.TrimSuffix(ex.File, ".pipe.yaml") == name || strings.TrimSuffix(ex.Path, ".pipe.yaml") == name {
				return ex, true
			}
		}
	}
	return Example{}, false
}
