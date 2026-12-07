// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Riconoscimento del formato di un output per le viste dell'anteprima.
package engine

import (
	"encoding/csv"
	"encoding/json"
	"strings"
)

// DetectFormat restituisce "json", "csv", "tsv", "log" o "text".
func DetectFormat(s string) string {
	t := strings.TrimSpace(s)
	if t == "" {
		return "text"
	}
	if (t[0] == '{' || t[0] == '[') && json.Valid([]byte(t)) {
		return "json"
	}
	if isJSONLines(t) {
		return "json"
	}
	lines := strings.Split(t, "\n")
	if len(lines) >= 2 {
		for _, sep := range []rune{'\t', ',', ';'} {
			if delimited(lines, sep) {
				if sep == '\t' {
					return "tsv"
				}
				return "csv"
			}
		}
	}
	lower := strings.ToLower(t)
	if strings.Contains(lower, "error") || strings.Contains(lower, "warn") || strings.Contains(lower, "fail") {
		return "log"
	}
	return "text"
}

func isJSONLines(t string) bool {
	lines := strings.Split(t, "\n")
	if len(lines) < 2 {
		return false
	}
	for i, l := range lines {
		if i >= 50 {
			break
		}
		l = strings.TrimSpace(l)
		if l == "" || l[0] != '{' || !json.Valid([]byte(l)) {
			return false
		}
	}
	return true
}

func delimited(lines []string, sep rune) bool {
	n := len(lines)
	if n > 50 {
		n = 50
	}
	r := csv.NewReader(strings.NewReader(strings.Join(lines[:n], "\n")))
	r.Comma = sep
	r.LazyQuotes = true
	r.FieldsPerRecord = 0
	recs, err := r.ReadAll()
	if err != nil || len(recs) < 2 || len(recs[0]) < 2 {
		return false
	}
	return true
}

// ParseTable legge un CSV o TSV (anche troncato: l'ultima riga parziale si scarta).
func ParseTable(s, format string) [][]string {
	r := csv.NewReader(strings.NewReader(s))
	if format == "tsv" {
		r.Comma = '\t'
	} else {
		// separatore: il più frequente tra virgola e punto e virgola nella prima riga
		first := strings.SplitN(s, "\n", 2)[0]
		if strings.Count(first, ";") > strings.Count(first, ",") {
			r.Comma = ';'
		}
	}
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	var out [][]string
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		out = append(out, rec)
		if len(out) > 5000 {
			break
		}
	}
	return out
}
