// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Per ogni su un samplesheet (una riga per campione, colonne con nome) o su
// gruppi di righe con la stessa chiave, ed esecuzione a lotti (più elementi
// in un solo processo o job del cluster).
//
// Samplesheet: la prima riga non vuota è l'intestazione; il separatore è la
// tabulazione se l'intestazione ne contiene una, altrimenti la virgola. I
// campi possono stare tra virgolette ("" per una virgoletta), ma ogni record
// sta su una riga. Ogni riga è un elemento: {item} è il primo campo,
// {col:NOME} il campo della colonna NOME, l'input dell'elemento la riga.
//
// Gruppi: le righe vengono raggruppate per chiave (intera riga, campi o
// espressione regolare, come nelle porte logiche) nell'ordine della prima
// comparsa; {item} è la chiave, l'input dell'elemento le righe del gruppo.

package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	SplitLines       = "lines"
	SplitBlocks      = "blocks"
	SplitFiles       = "files"
	SplitSamplesheet = "samplesheet"
	SplitGroups      = "groups"
)

// MaxBatch è il numero massimo di elementi per lotto.
const MaxBatch = 1000

var colRe = regexp.MustCompile(`\{col:([^{}]+)\}`)

// checkForEach controlla la divisione in elementi e il lotto.
func (n *Node) checkForEach() error {
	switch n.Split {
	case "", SplitLines, SplitBlocks, SplitFiles, SplitSamplesheet:
	case SplitGroups:
		if err := n.checkKey(); err != nil {
			return err
		}
	default:
		return errors.New(i18n.T("eng.foreach.bad_split", n.Split))
	}
	if n.Batch < 0 || n.Batch > MaxBatch {
		return errors.New(i18n.T("eng.foreach.bad_batch", MaxBatch))
	}
	if n.Batch > 1 && n.Body == "pipeline" {
		return errors.New(i18n.T("eng.foreach.batch_pipeline"))
	}
	if n.Split != SplitSamplesheet {
		for _, s := range n.placeholderTexts() {
			if colRe.MatchString(s) {
				return errors.New(i18n.T("eng.foreach.col_needs_sheet"))
			}
		}
	}
	return nil
}

// checkKey controlla la chiave (come nelle porte logiche, senza operazione).
func (n *Node) checkKey() error {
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
		if _, err := regexp.CompilePOSIX(n.KeyRegex); err != nil && !strings.Contains(n.KeyRegex, "{") {
			return errors.New(i18n.T("eng.err.bad_regex") + err.Error())
		}
	default:
		return errors.New(i18n.T("eng.logic.bad_key", n.Key))
	}
	return nil
}

// placeholderTexts sono i testi del corpo in cui valgono i segnaposto
// dell'elemento.
func (n *Node) placeholderTexts() []string {
	out := append([]string{n.Program, n.Pipeline}, n.Args...)
	for _, v := range n.SetVars {
		out = append(out, v)
	}
	return out
}

// sheetColumns sono le colonne usate dal nodo con {col:NOME}, in ordine.
func (n *Node) sheetColumns() []string {
	seen := map[string]bool{}
	var cols []string
	for _, s := range n.placeholderTexts() {
		for _, m := range colRe.FindAllStringSubmatch(s, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				cols = append(cols, m[1])
			}
		}
	}
	sort.Strings(cols)
	return cols
}

// csvFields divide una riga in campi: separatore sep, campi tra virgolette
// con "" per una virgoletta; una virgoletta in un campo senza virgolette
// resta com'è. È lo stesso algoritmo della funzione awk degli export.
func csvFields(line string, sep byte) []string {
	var out []string
	i := 0
	for {
		var f strings.Builder
		if i < len(line) && line[i] == '"' {
			i++
			for i < len(line) {
				if line[i] == '"' {
					if i+1 < len(line) && line[i+1] == '"' {
						f.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				f.WriteByte(line[i])
				i++
			}
			// testo dopo la virgoletta di chiusura, fino al separatore
			for i < len(line) && line[i] != sep {
				f.WriteByte(line[i])
				i++
			}
		} else {
			for i < len(line) && line[i] != sep {
				f.WriteByte(line[i])
				i++
			}
		}
		out = append(out, f.String())
		if i >= len(line) {
			return out
		}
		i++ // separatore
	}
}

// sheetItems divide un samplesheet in elementi.
func (n *Node) sheetItems(data []byte) ([]item, error) {
	var header []string
	var sep byte = ','
	var items []item
	idx := map[string]int{}
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if strings.TrimSpace(l) == "" {
			continue
		}
		if header == nil {
			if strings.Contains(l, "\t") {
				sep = '\t'
			}
			header = csvFields(l, sep)
			for i, h := range header {
				h = strings.TrimSpace(h)
				header[i] = h
				if _, dup := idx[h]; !dup {
					idx[h] = i
				}
			}
			for _, c := range n.sheetColumns() {
				if _, ok := idx[c]; !ok {
					return nil, errors.New(i18n.T("eng.foreach.no_column", c, strings.Join(header, ", ")))
				}
			}
			continue
		}
		f := csvFields(l, sep)
		it := item{text: []byte(l + "\n"), name: f[0], cols: map[string]string{}}
		for name, i := range idx {
			if i < len(f) {
				it.cols[name] = f[i]
			} else {
				it.cols[name] = ""
			}
		}
		items = append(items, it)
	}
	if header == nil {
		return nil, errors.New(i18n.T("eng.foreach.no_header"))
	}
	return items, nil
}

// groupItems raggruppa le righe per chiave, nell'ordine della prima comparsa.
func (n *Node) groupItems(data []byte, subst func(string) string) ([]item, error) {
	k, err := newGroupKey(n, subst)
	if err != nil {
		return nil, err
	}
	var order []string
	groups := map[string]*strings.Builder{}
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if l == "" {
			continue
		}
		key, ok := k.extract(l)
		if !ok {
			continue
		}
		g := groups[key]
		if g == nil {
			g = &strings.Builder{}
			groups[key] = g
			order = append(order, key)
		}
		g.WriteString(l)
		g.WriteByte('\n')
	}
	join := " "
	if k.sep != "" {
		join = k.sep
	}
	items := make([]item, 0, len(order))
	for _, key := range order {
		items = append(items, item{text: []byte(groups[key].String()), name: strings.ReplaceAll(key, "\x1c", join)})
	}
	return items, nil
}

func newGroupKey(n *Node, subst func(string) string) (*logicKey, error) {
	cp := *n
	cp.LogicOp = LogicUnion
	return newLogicKey(&cp, subst)
}

// itemExtra sono i segnaposto di un elemento.
func itemExtra(it item, idx int) map[string]string {
	extra := map[string]string{"item": it.name, "index": fmt.Sprint(idx + 1), "file": it.file}
	for k, v := range it.cols {
		extra["col:"+k] = v
	}
	return extra
}

// runBatch esegue più elementi in sequenza. Sul cluster gli elementi
// diventano un solo job (uno script che li esegue uno dopo l'altro), con
// timeout moltiplicato per il numero di elementi; in locale vengono eseguiti
// uno dopo l'altro come elementi singoli.
func (r *Runner) runBatch(ctx context.Context, n *Node, its []item, first int) []itemResult {
	res := make([]itemResult, len(its))
	if !r.onCluster(n) {
		for i := range its {
			if ctx.Err() != nil {
				res[i] = itemResult{fail: ctx.Err().Error(), code: -1}
				continue
			}
			res[i] = r.runItem(ctx, n, its[i], first+i)
		}
		return res
	}
	failAll := func(msg string) []itemResult {
		for i := range res {
			res[i] = itemResult{fail: msg, code: -1}
		}
		return res
	}
	base, err := r.nodeTemp(n, "")
	if err != nil {
		return failAll(err.Error())
	}
	defer os.RemoveAll(base)
	var sh strings.Builder
	sh.WriteString("#!/bin/sh\n")
	dirs := make([]string, len(its))
	for i, it := range its {
		tmp := filepath.Join(base, fmt.Sprintf("item%d", first+i+1))
		dirs[i] = tmp
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return failAll(err.Error())
		}
		inF := filepath.Join(tmp, "in")
		if err := os.WriteFile(inF, it.text, 0o644); err != nil {
			return failAll(err.Error())
		}
		extra := itemExtra(it, first+i)
		extra["tmp"], extra["in"], extra["cpus"] = tmp, inF, strconv.Itoa(maxInt(n.CPUs, 1))
		if n.Output == "file" {
			extra["out"] = filepath.Join(tmp, "out")
		}
		argv, err := r.buildArgv(n, n.Body == "script", tmp, extra)
		if err != nil {
			return failAll(err.Error())
		}
		q := make([]string, len(argv))
		for j, a := range argv {
			q[j] = shq(a)
		}
		stdin := shq(inF)
		if n.Input == "none" || n.Input == "file" {
			stdin = "/dev/null"
		}
		fmt.Fprintf(&sh, "%s < %s > %s 2> %s\necho $? > %s\n", strings.Join(q, " "), stdin,
			shq(filepath.Join(tmp, "stdout")), shq(filepath.Join(tmp, "stderr")), shq(filepath.Join(tmp, "rc")))
	}
	script := filepath.Join(base, "batch.sh")
	if err := os.WriteFile(script, []byte(sh.String()), 0o755); err != nil {
		return failAll(err.Error())
	}
	nb := *n
	nb.Timeout = n.Timeout * float64(len(its))
	pr := r.runProc(ctx, &nb, []string{"sh", script}, nil, false)
	for i := range its {
		tmp := dirs[i]
		ir := itemResult{}
		ir.out, _ = os.ReadFile(filepath.Join(tmp, "stdout"))
		ir.err, _ = os.ReadFile(filepath.Join(tmp, "stderr"))
		b, rerr := os.ReadFile(filepath.Join(tmp, "rc"))
		switch {
		case rerr != nil: // il job si è fermato prima di questo elemento
			ir.code = -1
			switch {
			case pr.err != nil:
				ir.fail = pr.err.Error()
				ir.memLimit = errors.Is(pr.err, ErrMemLimit)
			case pr.timedOut:
				ir.fail, ir.timedOut = "timeout", true
			default:
				ir.fail = i18n.T("eng.foreach.batch_stopped")
			}
		default:
			ir.code, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			if !n.okCode(ir.code) {
				ir.fail = fmt.Sprintf(i18n.T("eng.msg.exit_code"), ir.code)
			}
		}
		if n.Output == "file" && ir.fail == "" {
			o, err := os.ReadFile(filepath.Join(tmp, "out"))
			if err != nil {
				ir.fail = i18n.T("eng.msg.no_out")
			}
			ir.out = o
		}
		if n.CRLFToLF {
			ir.out = bytes.ReplaceAll(ir.out, []byte("\r\n"), []byte("\n"))
		}
		res[i] = ir
	}
	return res
}

// awkCSV è la funzione awk csv(line, f, sep) equivalente a csvFields.
const awkCSV = `function csv(line, f, sep,    n, i, c, L, fld) {
    n = 0; i = 1; L = length(line)
    while (1) {
        fld = ""
        if (substr(line, i, 1) == "\"") {
            i++
            while (i <= L) {
                c = substr(line, i, 1)
                if (c == "\"") {
                    if (substr(line, i + 1, 1) == "\"") { fld = fld "\""; i += 2; continue }
                    i++; break
                }
                fld = fld c; i++
            }
        }
        while (i <= L && substr(line, i, 1) != sep) { fld = fld substr(line, i, 1); i++ }
        f[++n] = fld
        if (i > L) return n
        i++
    }
}
`

// SheetAwk è il programma awk che divide un samplesheet: per ogni riga
// scrive, separati da NUL, il primo campo, la riga e i valori delle colonne
// cols. Una colonna assente ferma la lettura con un messaggio su stderr e
// crea il file indicato da -v E=… .
func SheetAwk(cols []string) string {
	var sb strings.Builder
	sb.WriteString("BEGIN {\n")
	fmt.Fprintf(&sb, "    NC = %d; MCOL = %s; MHEAD = %s\n", len(cols), awkString(i18n.T("eng.foreach.no_column")+"\n"), awkString(i18n.T("eng.foreach.no_header")+"\n"))
	for i, c := range cols {
		fmt.Fprintf(&sb, "    COL[%d] = %s\n", i+1, awkString(c))
	}
	sb.WriteString("}\n" + awkCSV + `{ sub(/\r$/, "") }
/^[ \t]*$/ { next }
!head {
    head = 1
    SEP = index($0, "\t") ? "\t" : ","
    nh = csv($0, h, SEP); names = ""
    for (i = 1; i <= nh; i++) {
        gsub(/^[ \t]+|[ \t]+$/, "", h[i])
        if (!(h[i] in idx)) idx[h[i]] = i
        names = names (i > 1 ? ", " : "") h[i]
    }
    for (j = 1; j <= NC; j++)
        if (!(COL[j] in idx)) {
            printf MCOL, COL[j], names > "/dev/stderr"
            printf "" > E; bad = 1; exit 1
        }
    next
}
{
    n = csv($0, f, SEP)
    printf "%s%c%s%c", f[1], 0, $0, 0
    for (j = 1; j <= NC; j++) { i = idx[COL[j]]; printf "%s%c", (i <= n ? f[i] : ""), 0 }
}
END { if (!head && !bad) { printf "%s", MHEAD > "/dev/stderr"; printf "" > E; exit 1 } }
`)
	return sb.String()
}

// GroupAwk è il programma awk che raggruppa le righe per chiave: per ogni
// gruppo, nell'ordine della prima comparsa, scrive la chiave e le righe
// (senza l'ultimo a capo), separate da NUL. Da eseguire con LC_ALL=C.
func GroupAwk(n *Node, subst func(string) string) (string, error) {
	key, err := newGroupKey(n, subst)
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
	fmt.Fprintf(&sb, "BEGIN {\n    MODE = %s; SEP = %s; RE = %s\n    IC = %d; TRIM = %d\n    NS = %d\n",
		awkString(key.mode), awkString(key.sep), awkString(subst(n.KeyRegex)), b2i(key.ic), b2i(key.trim), len(key.fields))
	for i, f := range key.fields {
		fmt.Fprintf(&sb, "    SA[%d] = %d; SB[%d] = %d\n", i+1, f.A, i+1, f.B)
	}
	sb.WriteString("}\n" + awkKeyFunc + `{ sub(/\r$/, "") }
$0 == "" { next }
{
    k = key($0)
    if (nomatch) next
    if (!(k in g)) { ord[++ng] = k; g[k] = $0 }
    else g[k] = g[k] "\n" $0
}
END {
    J = (SEP == "" ? " " : SEP)
    for (i = 1; i <= ng; i++) {
        k = ord[i]; m = split(k, part, "\034"); it = part[1]
        for (j = 2; j <= m; j++) it = it J part[j]
        if (m == 0) it = ""
        printf "%s%c%s%c", it, 0, g[k], 0
    }
}
`)
	return sb.String(), nil
}
