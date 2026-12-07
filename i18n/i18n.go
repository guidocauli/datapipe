// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Traduzioni dell'interfaccia. I testi stanno in locales/<lingua>.json come
// coppie chiave → testo; T restituisce il testo nella lingua attiva, con
// l'inglese come riserva. Lingue: italiano (it) e inglese (en).
//
// La lingua si sceglie con PNS_LANG, poi con le variabili di locale
// (LC_ALL, LC_MESSAGES, LANG, LANGUAGE) o con le impostazioni del sistema
// su Windows e macOS: italiano per un sistema italiano, inglese altrimenti.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

//go:embed locales/*.json
var files embed.FS

const (
	Italian  = "it"
	English  = "en"
	Fallback = English
)

var (
	mu       sync.RWMutex
	current  string
	catalogs = map[string]map[string]string{}
)

func init() {
	entries, err := files.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		b, err := files.ReadFile("locales/" + e.Name())
		if err != nil {
			panic(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			panic(fmt.Sprintf("i18n: %s: %v", e.Name(), err))
		}
		catalogs[strings.TrimSuffix(e.Name(), ".json")] = m
	}
	current = Detect()
}

// Normalize riduce un nome di locale (it_IT.UTF-8, en-US…) a una lingua
// supportata, o "" se non lo è.
func Normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "_-.@:"); i >= 0 {
		s = s[:i]
	}
	if _, ok := catalogs[s]; ok {
		return s
	}
	return ""
}

// Detect individua la lingua dall'ambiente e dal sistema.
func Detect() string {
	if l := Normalize(envLang()); l != "" {
		return l
	}
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if s := os.Getenv(v); s != "" && s != "C" && s != "POSIX" {
			if l := Normalize(s); l != "" {
				return l
			}
			return Fallback
		}
	}
	for _, s := range systemLocales() {
		if l := Normalize(s); l != "" {
			return l
		}
	}
	return Fallback
}

// SetLang imposta la lingua; "" o una lingua non supportata tornano a quella
// rilevata dal sistema.
func SetLang(l string) {
	n := Normalize(l)
	if n == "" {
		n = Detect()
	}
	mu.Lock()
	current = n
	mu.Unlock()
}

// Lang restituisce la lingua attiva.
func Lang() string {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Langs elenca le lingue disponibili.
func Langs() []string {
	var out []string
	for l := range catalogs {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// T restituisce il testo di key nella lingua attiva. Con argomenti, il testo
// è usato come formato di fmt.Sprintf.
func T(key string, args ...any) string {
	s := lookup(Lang(), key)
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// In è come T ma in una lingua data.
func In(lang, key string, args ...any) string {
	s := lookup(lang, key)
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

func lookup(lang, key string) string {
	if s, ok := catalogs[lang][key]; ok {
		return s
	}
	if s, ok := catalogs[Fallback][key]; ok {
		return s
	}
	if s, ok := catalogs[Italian][key]; ok {
		return s
	}
	return key
}

// Catalog restituisce una copia del catalogo di una lingua (per l'editor web),
// limitata alle chiavi con il prefisso indicato ("" = tutte).
func Catalog(lang, prefix string) map[string]string {
	out := map[string]string{}
	for k, v := range catalogs[Fallback] {
		if strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	for k, v := range catalogs[lang] {
		if strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	return out
}

// Keys restituisce le chiavi di una lingua (per i test di completezza).
func Keys(lang string) []string {
	var out []string
	for k := range catalogs[lang] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// envLang è PNS_LANG o, per le configurazioni di DataPipe, DATAPIPE_LANG
// (si legge prima che il programma copi le variabili del nome precedente).
func envLang() string {
	if v := os.Getenv("PNS_LANG"); v != "" {
		return v
	}
	return os.Getenv("DATAPIPE_LANG")
}
