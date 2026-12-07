// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Porte logiche sui flussi: i record (righe) degli ingressi si confrontano
// per chiave — la riga intera, alcuni campi o la parte trovata da una
// espressione regolare — e si combinano come insiemi:
//
//	union      i record di tutti gli ingressi (OR)
//	intersect  i record del primo ingresso presenti in tutti gli altri (AND)
//	diff       i record del primo ingresso assenti dagli altri
//	xor        i record presenti in un solo ingresso
//	atleast    i record presenti in almeno K ingressi
//
// Senza "keep_dups" ogni chiave compare una volta sola (il primo record).
// Lo stesso algoritmo è scritto in awk (LogicAwk) per gli export: i due
// devono dare lo stesso risultato (TestLogicAwkMatchesGo).
package engine

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// fieldRange è un intervallo di campi (B = -1: fino all'ultimo).
type fieldRange struct{ A, B int }

// parseFieldList legge "1,3", "2-4", "3-" (campi numerati da 1).
func parseFieldList(s string) ([]fieldRange, error) {
	if strings.TrimSpace(s) == "" {
		s = "1" // senza campi indicati: il primo
	}
	var out []fieldRange
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		a, b, isRange := strings.Cut(part, "-")
		x, err := strconv.Atoi(strings.TrimSpace(a))
		if err != nil || x < 1 {
			return nil, errors.New(i18n.T("eng.logic.bad_fields", s))
		}
		y := x
		if isRange {
			if strings.TrimSpace(b) == "" {
				y = -1
			} else if y, err = strconv.Atoi(strings.TrimSpace(b)); err != nil || y < x {
				return nil, errors.New(i18n.T("eng.logic.bad_fields", s))
			}
		}
		out = append(out, fieldRange{x, y})
	}
	if len(out) == 0 {
		return nil, errors.New(i18n.T("eng.logic.bad_fields", s))
	}
	return out, nil
}

func (n *Node) logicOp() string {
	if n.LogicOp == "" {
		return LogicUnion
	}
	return n.LogicOp
}

func (n *Node) keyMode() string {
	if n.Key == "" {
		return "line"
	}
	return n.Key
}

func (n *Node) minCount() int {
	if n.MinCount < 1 {
		return 2
	}
	return n.MinCount
}

// checkLogic controlla i parametri di una porta logica.
func (n *Node) checkLogic() error {
	switch n.logicOp() {
	case LogicUnion, LogicIntersect, LogicDiff, LogicXor, LogicAtLeast:
	default:
		return errors.New(i18n.T("eng.logic.bad_op", n.LogicOp))
	}
	switch n.keyMode() {
	case "line":
	case "fields":
		if _, err := parseFieldList(n.KeyFields); err != nil {
			return err
		}
	case "regex":
		if n.KeyRegex == "" {
			return errors.New(i18n.T("eng.logic.no_regex"))
		}
	default:
		return errors.New(i18n.T("eng.logic.bad_key", n.Key))
	}
	return nil
}

// logicKey estrae la chiave di un record.
type logicKey struct {
	mode   string
	fields []fieldRange
	sep    string
	re     *regexp.Regexp
	ic     bool
	trim   bool
}

func newLogicKey(n *Node, subst func(string) string) (*logicKey, error) {
	if err := n.checkLogic(); err != nil {
		return nil, err
	}
	k := &logicKey{mode: n.keyMode(), sep: SepFromText(subst(n.KeySep)), ic: n.IgnoreCase, trim: n.TrimSpace}
	switch k.mode {
	case "fields":
		f, err := parseFieldList(subst(n.KeyFields))
		if err != nil {
			return nil, err
		}
		k.fields = f
	case "regex":
		// ERE POSIX (corrispondenza più lunga a sinistra), come awk negli export.
		re, err := regexp.CompilePOSIX(subst(n.KeyRegex))
		if err != nil {
			return nil, errors.New(i18n.T("eng.err.bad_regex") + err.Error())
		}
		k.re = re
	}
	return k, nil
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// extract restituisce la chiave; ok = false se il record non ha chiave
// (espressione regolare senza corrispondenza).
func (k *logicKey) extract(rec string) (string, bool) {
	s := strings.TrimSuffix(rec, "\r")
	var key string
	switch k.mode {
	case "regex":
		if k.ic {
			s = asciiLower(s)
		}
		loc := k.re.FindStringIndex(s)
		if loc == nil {
			return "", false
		}
		key = s[loc[0]:loc[1]]
	case "fields":
		var f []string
		if k.sep == "" {
			f = strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' })
		} else {
			f = strings.Split(s, k.sep)
		}
		var parts []string
		for _, fr := range k.fields {
			b := fr.B
			if b < 0 {
				b = len(f)
			}
			for i := fr.A; i <= b; i++ {
				if i <= len(f) {
					parts = append(parts, f[i-1])
				} else {
					parts = append(parts, "")
				}
			}
		}
		key = strings.Join(parts, "\x1c")
	default:
		key = s
	}
	if k.trim {
		key = strings.Trim(key, " \t")
	}
	if k.ic && k.mode != "regex" {
		key = asciiLower(key)
	}
	return key, true
}

// LogicStats riassume il risultato di una porta logica.
type LogicStats struct {
	In  []int // record letti per ingresso
	Out int
}

// RunLogic combina gli ingressi (nell'ordine delle porte; nil = ramo non
// attivo, cioè vuoto) e scrive i record risultanti in w.
func RunLogic(n *Node, inputs []io.Reader, subst func(string) string, w io.Writer) (LogicStats, error) {
	st := LogicStats{In: make([]int, len(inputs))}
	key, err := newLogicKey(n, subst)
	if err != nil {
		return st, err
	}
	type rec struct {
		line string
		key  string
		in   int
	}
	var recs []rec
	count := map[string]int{}
	seen := map[string]int{} // chiave -> ultimo ingresso contato (+1)
	for i, r := range inputs {
		if r == nil {
			continue
		}
		br := bufio.NewReaderSize(r, 64<<10)
		for {
			line, err := br.ReadString('\n')
			if line == "" && err != nil {
				if err != io.EOF {
					return st, err
				}
				break
			}
			line = strings.TrimSuffix(line, "\n") // il \r resta, come in awk
			st.In[i]++
			k, ok := key.extract(line)
			if !ok {
				continue
			}
			recs = append(recs, rec{line, k, i})
			if seen[k] != i+1 {
				seen[k] = i + 1
				count[k]++
			}
		}
	}
	op, total, kmin := n.logicOp(), len(inputs), n.minCount()
	done := map[string]bool{}
	bw := bufio.NewWriter(w)
	for _, r := range recs {
		c := count[r.key]
		var keep bool
		switch op {
		case LogicUnion:
			keep = true
		case LogicIntersect:
			keep = r.in == 0 && c == total
		case LogicDiff:
			keep = r.in == 0 && c == 1
		case LogicXor:
			keep = c == 1
		case LogicAtLeast:
			keep = c >= kmin
		}
		if !keep {
			continue
		}
		if !n.KeepDups {
			if done[r.key] {
				continue
			}
			done[r.key] = true
		}
		bw.WriteString(r.line)
		bw.WriteByte('\n')
		st.Out++
	}
	return st, bw.Flush()
}

// LogicSummary descrive l'operazione in una riga (nodi, export).
func LogicSummary(n *Node) string {
	op := i18n.T("eng.logic.op." + n.logicOp())
	if n.logicOp() == LogicAtLeast {
		op = fmt.Sprintf(op, n.minCount())
	}
	switch n.keyMode() {
	case "fields":
		sep := SepToText(n.KeySep)
		if sep == "" {
			return op + " · " + i18n.T("eng.logic.by_fields_ws", n.KeyFields)
		}
		return op + " · " + i18n.T("eng.logic.by_fields", n.KeyFields, sep)
	case "regex":
		return op + " · " + i18n.T("eng.logic.by_regex", n.KeyRegex)
	}
	return op
}

// ------------------------------------------------------------------ awk

// LogicAwk restituisce il programma awk (POSIX, anche mawk) equivalente al
// nodo. Si invoca con -v N=<ingressi> e gli argomenti fi=1 file1 fi=2 file2 …,
// con LC_ALL=C perché tolower lavori sui soli caratteri ASCII come in Go.
func LogicAwk(n *Node, subst func(string) string) (string, error) {
	key, err := newLogicKey(n, subst)
	if err != nil {
		return "", err
	}
	b2i := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "BEGIN {\n    OP = %s; MODE = %s; SEP = %s; RE = %s\n    IC = %d; TRIM = %d; KEEP = %d; K = %d\n",
		awkString(n.logicOp()), awkString(key.mode), awkString(key.sep), awkString(subst(n.KeyRegex)),
		b2i(key.ic), b2i(key.trim), b2i(n.KeepDups), n.minCount())
	fmt.Fprintf(&sb, "    NS = %d\n", len(key.fields))
	for i, f := range key.fields {
		fmt.Fprintf(&sb, "    SA[%d] = %d; SB[%d] = %d\n", i+1, f.A, i+1, f.B)
	}
	sb.WriteString("}\n" + awkKeyFunc + `{
    k = key($0)
    if (nomatch) next
    n++; line[n] = $0; lk[n] = k; lf[n] = fi
    if (!((k, fi) in seen)) { seen[k, fi] = 1; cnt[k]++ }
}
END {
    for (i = 1; i <= n; i++) {
        k = lk[i]; c = cnt[k]
        if (OP == "union") ok = 1
        else if (OP == "intersect") ok = (lf[i] == 1 && c == N)
        else if (OP == "diff") ok = (lf[i] == 1 && c == 1)
        else if (OP == "xor") ok = (c == 1)
        else ok = (c >= K)
        if (!ok) continue
        if (!KEEP) { if (k in done) continue; done[k] = 1 }
        print line[i]
    }
}
`)
	return sb.String(), nil
}

// awkKeyFunc è la funzione awk key(s) che estrae la chiave di un record come
// logicKey.extract (variabili MODE, SEP, RE, IC, TRIM, NS, SA, SB; nomatch = 1
// se l'espressione regolare non trova nulla).
const awkKeyFunc = `function key(s,    k, i, j, a, b, m, t, p, f, first) {
    sub(/\r$/, "", s)
    nomatch = 0
    if (MODE == "regex") {
        if (IC) s = tolower(s)
        if (!match(s, RE)) { nomatch = 1; return "" }
        k = substr(s, RSTART, RLENGTH)
    } else if (MODE == "fields") {
        if (SEP == "") m = split(s, f, /[ \t]+/)
        else {
            m = 0; t = s
            while ((p = index(t, SEP)) > 0) { f[++m] = substr(t, 1, p - 1); t = substr(t, p + length(SEP)) }
            f[++m] = t
        }
        if (SEP == "") {
            # come strings.FieldsFunc: niente campi vuoti all'inizio e alla fine
            j = 0
            for (i = 1; i <= m; i++) if (f[i] != "") g[++j] = f[i]
            m = j
            for (i = 1; i <= m; i++) f[i] = g[i]
        }
        k = ""; first = 1
        for (j = 1; j <= NS; j++) {
            a = SA[j]; b = SB[j]
            if (b < 0) b = m
            for (i = a; i <= b; i++) { k = k (first ? "" : "\034") (i <= m ? f[i] : ""); first = 0 }
        }
    } else k = s
    if (TRIM) gsub(/^[ \t]+|[ \t]+$/, "", k)
    if (IC && MODE != "regex") k = tolower(k)
    return k
}
`

// logicReaders apre i pacchetti degli ingressi (nil = vuoto).
func logicReaders(pkts []*Packet) ([]io.Reader, func(), error) {
	var closers []io.Closer
	rs := make([]io.Reader, len(pkts))
	for i, p := range pkts {
		if p == nil {
			rs[i] = bytes.NewReader(nil)
			continue
		}
		rc, err := p.Open()
		if err != nil {
			for _, c := range closers {
				c.Close()
			}
			return nil, nil, err
		}
		closers = append(closers, rc)
		rs[i] = rc
	}
	return rs, func() {
		for _, c := range closers {
			c.Close()
		}
	}, nil
}

// SepFromText interpreta le sequenze \t e \\ di un separatore scritto in un
// campo di testo (una tabulazione non si vede e non si digita facilmente).
func SepFromText(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// SepToText è l'inverso di SepFromText, per mostrare il separatore.
func SepToText(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\t", `\t`).Replace(s)
}
