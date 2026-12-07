// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Traduzione dei comandi di testo più comuni nei tool Galaxy della suite
// "text processing" (bgruening), presenti su usegalaxy.it, .eu e .org.
// Quando un comando non ha un tool equivalente con gli stessi parametri si usa
// tp_awk_tool con un programma awk che ne riproduce il comportamento: il tool
// esegue gawk con FS e OFS impostati a tab, quindi ogni programma generato
// ripristina all'inizio i separatori di awk standard.
package engine

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// gxCall è un passo Galaxy: tool (id breve), stato e nomi di ingresso e uscita.
type gxCall struct {
	tool   string
	state  map[string]any
	in     string // parametro del dataset in ingresso
	out    string // nome dell'uscita
	approx string // differenza nota rispetto al comando originale
}

var errNoGalaxyTool = errors.New("no equivalent tool")

// awkCall restituisce il passo tp_awk_tool che esegue prog con i separatori
// standard di awk (spazi e tab) invece del tab imposto dal tool.
func awkCall(prog string) gxCall {
	return awkCallFS(prog, `" "`, `" "`)
}

func awkCallFS(prog, fs, ofs string) gxCall {
	return gxCall{tool: "tp_awk_tool", in: "infile", out: "outfile",
		state: map[string]any{"code": "BEGIN { FS = " + fs + "; OFS = " + ofs + " }\n" + prog, "variables": []any{}}}
}

// awkString quota una stringa per il codice awk.
func awkString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// Errori della traduzione: chi mostra le note li rende nella lingua attiva.
var (
	errGalaxyQuote  = errors.New("quote")  // i tool text_processing tolgono l'apice singolo dai testi
	errGalaxyOption = errors.New("option") // opzione o forma non supportata
)

func gxOpt(s string) error { return fmt.Errorf("%w: %s", errGalaxyOption, s) }

func galaxySafeText(s string) error {
	// I tool di text processing accettano solo string.printable senza apici.
	for _, r := range s {
		if r == '\'' || r > 126 || (r < 32 && r != '\t' && r != '\n' && r != '\r' && r != '\v' && r != '\f') {
			return errGalaxyQuote
		}
	}
	return nil
}

// translateCommand traduce un programma con i suoi argomenti in uno o più passi.
func translateCommand(prog string, args []string) ([]gxCall, error) {
	base := prog
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	switch base {
	case "grep", "egrep", "fgrep":
		return gxGrep(base, args)
	case "sed":
		return gxSed(args)
	case "awk", "gawk", "mawk":
		return gxAwk(args)
	case "head":
		return gxHeadTail(true, args)
	case "tail":
		return gxHeadTail(false, args)
	case "sort":
		return gxSort(args)
	case "uniq":
		return gxUniq(args)
	case "wc":
		return gxWc(args)
	case "cut":
		return gxCut(args)
	case "tr":
		return gxTr(args)
	case "tac":
		if len(args) > 0 {
			return nil, errNoGalaxyTool
		}
		return []gxCall{{tool: "tp_tac", in: "infile", out: "outfile", state: map[string]any{"separator": map[string]any{"separator_select": "no"}}}}, nil
	case "cat":
		if len(args) > 0 {
			return nil, errNoGalaxyTool
		}
		return nil, nil // passa i dati invariati
	}
	return nil, errNoGalaxyTool
}

// parseFlags legge opzioni brevi raggruppate (-iv), con valore (-n 5, -n5) e
// lunghe (--lines=5); withValue elenca quelle che vogliono un valore ("#" =
// numero diretto come in head -20).
func parseFlags(args []string, withValue string, long map[string]string) (flags map[string][]string, operands []string, err error) {
	flags = map[string][]string{}
	i := 0
	for i < len(args) {
		a := args[i]
		if a == "--" {
			operands = append(operands, args[i+1:]...)
			return
		}
		if strings.HasPrefix(a, "--") {
			name, val, hasVal := strings.Cut(a[2:], "=")
			short, ok := long[name]
			if !ok {
				return nil, nil, gxOpt("--" + name)
			}
			if strings.ContainsRune(withValue, rune(short[0])) && !hasVal {
				if i+1 >= len(args) {
					return nil, nil, gxOpt("--" + name)
				}
				i++
				val = args[i]
			}
			flags[short] = append(flags[short], val)
			i++
			continue
		}
		if !strings.HasPrefix(a, "-") || a == "-" || isNumberArg(a) && !strings.ContainsRune(withValue, '#') {
			operands = append(operands, a)
			i++
			continue
		}
		rs := []rune(a[1:])
		for j := 0; j < len(rs); j++ {
			c := string(rs[j])
			if rs[j] >= '0' && rs[j] <= '9' && strings.ContainsRune(withValue, '#') {
				// -20 come in head -20
				flags["#"] = append(flags["#"], string(rs[j:]))
				break
			}
			if strings.ContainsRune(withValue, rs[j]) {
				val := string(rs[j+1:])
				if val == "" {
					if i+1 >= len(args) {
						return nil, nil, gxOpt("-" + c)
					}
					i++
					val = args[i]
				}
				flags[c] = append(flags[c], val)
				break
			}
			flags[c] = append(flags[c], "")
		}
		i++
	}
	return
}

func isNumberArg(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

func onlyFlags(flags map[string][]string, allowed string) error {
	for k := range flags {
		if !strings.Contains(allowed, k) {
			return gxOpt("-" + k)
		}
	}
	return nil
}

// ------------------------------------------------------------------ grep

func gxGrep(base string, args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "eABC", map[string]string{
		"ignore-case": "i", "invert-match": "v", "extended-regexp": "E", "perl-regexp": "P",
		"fixed-strings": "F", "basic-regexp": "G", "word-regexp": "w", "line-regexp": "x",
		"regexp": "e", "after-context": "A", "before-context": "B", "context": "C", "count": "c"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "ivEPFGwxeABCc"); err != nil {
		return nil, err
	}
	pats := flags["e"]
	if len(pats) == 0 {
		if len(ops) == 0 {
			return nil, gxOpt("pattern")
		}
		pats, ops = ops[:1], ops[1:]
	}
	if len(ops) > 0 {
		return nil, errNoGalaxyTool // file in argomento
	}
	typ := "-G"
	switch {
	case base == "egrep" || flags["E"] != nil:
		typ = "-E"
	case flags["P"] != nil:
		typ = "-P"
	}
	if base == "fgrep" || flags["F"] != nil {
		typ = "-P"
		for i := range pats {
			pats[i] = regexp.QuoteMeta(pats[i])
		}
	}
	// più espressioni (-e … -e …): un'alternativa sola
	var pat string
	for i, p := range pats {
		if strings.Contains(p, "\n") {
			return nil, errNoGalaxyTool // grep tratta ogni riga come un'espressione
		}
		if len(pats) == 1 {
			pat = p
			break
		}
		if i > 0 {
			pat += map[string]string{"-G": `\|`, "-E": "|", "-P": "|"}[typ]
		}
		switch typ {
		case "-G":
			pat += p
		case "-E":
			pat += "(" + p + ")"
		default:
			pat += "(?:" + p + ")"
		}
	}

	if flags["w"] != nil {
		if typ == "-P" {
			pat = `\b(?:` + pat + `)\b`
		} else if typ == "-E" {
			pat = `\<(` + pat + `)\>`
		} else {
			pat = `\<\(` + pat + `\)\>`
		}
	}
	if flags["x"] != nil {
		if typ == "-G" {
			pat = `^\(` + pat + `\)$`
		} else {
			pat = `^(?:` + pat + `)$`
			if typ == "-E" {
				pat = `^(` + strings.TrimPrefix(strings.TrimSuffix(pat, `)$`), `^(?:`) + `)$`
			}
		}
	}
	if err := galaxySafeText(pat); err != nil {
		return nil, err
	}
	num := func(k string) (int, error) {
		v := flags[k]
		if len(v) == 0 {
			return 0, nil
		}
		return strconv.Atoi(v[len(v)-1])
	}
	a, err1 := num("A")
	b, err2 := num("B")
	c, err3 := num("C")
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, gxOpt("-A/-B/-C")
	}
	if c > 0 {
		a, b = maxInt(a, c), maxInt(b, c)
	}
	call := gxCall{tool: "tp_grep_tool", in: "infile", out: "output", state: map[string]any{
		"invert": "", "regex_type": typ, "url_paste": pat, "case_sensitive": "",
		"lines_before": b, "lines_after": a, "color": "NOCOLOR"}}
	if flags["v"] != nil {
		call.state["invert"] = "-v"
	}
	if flags["i"] != nil {
		call.state["case_sensitive"] = "-i"
	}
	if flags["c"] != nil { // conteggio: le righe trovate, senza contesto
		call.state["lines_before"], call.state["lines_after"] = 0, 0
		return []gxCall{call, awkCall("END { print NR }")}, nil
	}
	if a > 0 || b > 0 {
		call.approx = "galaxy.approx.grep_separator"
	}
	return []gxCall{call}, nil
}

// ------------------------------------------------------------------ sed

// breToEre converte un'espressione regolare base (BRE) in estesa (ERE): il
// tool di Galaxy esegue sempre sed -r.
func breToEre(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if c == '\\' && i+1 < len(rs) {
			n := rs[i+1]
			if strings.ContainsRune("(){}+?|", n) {
				b.WriteRune(n)
			} else {
				b.WriteRune(c)
				b.WriteRune(n)
			}
			i++
			continue
		}
		if strings.ContainsRune("(){}+?|", c) {
			b.WriteRune('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func gxSed(args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "e", map[string]string{
		"quiet": "n", "silent": "n", "regexp-extended": "E", "expression": "e"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "nErse"); err != nil {
		return nil, err
	}
	scripts := flags["e"]
	if len(scripts) == 0 {
		if len(ops) == 0 {
			return nil, gxOpt("script")
		}
		scripts, ops = ops[:1], ops[1:]
	}
	if len(ops) > 0 {
		return nil, errNoGalaxyTool
	}
	code := strings.Join(scripts, "\n")
	if flags["E"] == nil && flags["r"] == nil {
		code = breToEre(code)
	}
	if err := galaxySafeText(code); err != nil {
		return nil, err
	}
	adv := map[string]any{"adv_opts_selector": "basic"}
	if flags["n"] != nil {
		adv = map[string]any{"adv_opts_selector": "advanced", "silent": "-n"}
	}
	return []gxCall{{tool: "tp_sed_tool", in: "infile", out: "output", state: map[string]any{"code": code, "adv_opts": adv}}}, nil
}

// ------------------------------------------------------------------ awk

var awkVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func gxAwk(args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "Fvf", map[string]string{"field-separator": "F", "assign": "v"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "Fv"); err != nil {
		return nil, err
	}
	if len(ops) != 1 {
		return nil, errNoGalaxyTool // programma da file o file in argomento
	}
	var pre strings.Builder
	for _, a := range flags["v"] {
		name, val, ok := strings.Cut(a, "=")
		if !ok || !awkVarName.MatchString(name) {
			return nil, gxOpt("-v " + a)
		}
		// -v assegna una "strnum": un numero resta numero nei confronti.
		if _, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			fmt.Fprintf(&pre, "BEGIN { %s = %s }\n", name, strings.TrimSpace(val))
		} else {
			fmt.Fprintf(&pre, "BEGIN { %s = %s }\n", name, awkString(val))
		}
	}
	fs := `" "`
	if v := flags["F"]; len(v) > 0 {
		f := v[len(v)-1]
		if f == "t" || f == `\t` {
			f = "\t"
		}
		fs = awkString(f)
	}
	code := pre.String() + ops[0]
	if err := galaxySafeText(code); err != nil {
		return nil, err
	}
	return []gxCall{awkCallFS(code, fs, `" "`)}, nil
}

// ------------------------------------------------------------------ head e tail

func gxHeadTail(head bool, args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "n#", map[string]string{"lines": "n"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "n#"); err != nil {
		return nil, err
	}
	if len(ops) > 0 {
		return nil, errNoGalaxyTool
	}
	val := "10"
	if v := flags["n"]; len(v) > 0 {
		val = v[len(v)-1]
	} else if v := flags["#"]; len(v) > 0 {
		val = v[len(v)-1]
	}
	comp := ""
	switch {
	case head && strings.HasPrefix(val, "-"):
		comp, val = "-", val[1:]
	case !head && strings.HasPrefix(val, "+"):
		comp, val = "+", val[1:]
	}
	n, err := strconv.Atoi(val)
	if err != nil || n < 0 {
		return nil, gxOpt("-n " + val)
	}
	if head {
		return []gxCall{{tool: "tp_head_tool", in: "infile", out: "outfile", state: map[string]any{"complement": comp, "count": n}}}, nil
	}
	return []gxCall{{tool: "tp_tail_tool", in: "infile", out: "outfile", state: map[string]any{"complement": comp, "num_lines": n}}}, nil
}

// ------------------------------------------------------------------ sort

// gxSort riproduce sort con gawk (asort e confronto personalizzato): il tool
// di ordinamento di Galaxy lavora per colonne e richiede dati tabellari.
func gxSort(args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "kt", map[string]string{
		"numeric-sort": "n", "reverse": "r", "unique": "u", "ignore-case": "f",
		"key": "k", "field-separator": "t", "ignore-leading-blanks": "b", "general-numeric-sort": "g", "stable": "s"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "nrufktbgs"); err != nil {
		return nil, err
	}
	if len(ops) > 0 {
		return nil, errNoGalaxyTool
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	has := func(k string) bool { return flags[k] != nil }
	// opzioni globali; una chiave con opzioni proprie usa solo quelle (GNU sort)
	gnum, grev, gfold, gblank := b2i(has("n") || has("g")), b2i(has("r")), b2i(has("f")), b2i(has("b"))
	keys := []string{fmt.Sprintf("KS[1] = 0; KE[1] = 0; KN[1] = %d; KR[1] = %d; KF[1] = %d; KB[1] = %d", gnum, grev, gfold, gblank)}
	if v := flags["k"]; len(v) > 0 {
		keys = nil
		for _, spec := range v {
			var opts string
			field := func(part string) (int, error) {
				num := strings.TrimRight(part, "nrbfg")
				opts += part[len(num):]
				n, err := strconv.Atoi(num)
				if err != nil || n < 1 {
					return 0, gxOpt("-k " + spec)
				}
				return n, nil
			}
			a, b, hasEnd := strings.Cut(spec, ",")
			k1, err := field(a)
			if err != nil {
				return nil, err
			}
			k2 := 0
			if hasEnd {
				if k2, err = field(b); err != nil || k2 < k1 {
					return nil, gxOpt("-k " + spec)
				}
			}
			kn, kr, kf, kb := gnum, grev, gfold, gblank
			if opts != "" {
				kn = b2i(strings.ContainsAny(opts, "ng"))
				kr = b2i(strings.Contains(opts, "r"))
				kf = b2i(strings.Contains(opts, "f"))
				kb = b2i(strings.Contains(opts, "b"))
			}
			n := len(keys) + 1
			keys = append(keys, fmt.Sprintf("KS[%d] = %d; KE[%d] = %d; KN[%d] = %d; KR[%d] = %d; KF[%d] = %d; KB[%d] = %d",
				n, k1, n, k2, n, kn, n, kr, n, kf, n, kb))
		}
	}
	sep := `""` // campi separati dagli spazi, con gli spazi iniziali
	if v := flags["t"]; len(v) > 0 {
		f := v[len(v)-1]
		if len([]rune(f)) != 1 {
			return nil, gxOpt("-t " + f)
		}
		sep = awkString(f)
	}
	prog := fmt.Sprintf(`BEGIN { NK = %d; REV = %d; UNIQ = %d; STABLE = %d; T = %s
    %s }
{ line[NR] = $0 }
function key(s, k,    n, i, out, p, f) {
    if (KS[k] == 0) out = s
    else {
        n = 0
        if (T == "") {
            while (s != "") { match(s, /^[ \t]*[^ \t]*/); f[++n] = substr(s, 1, RLENGTH); s = substr(s, RLENGTH + 1) }
        } else {
            while ((p = index(s, T)) > 0) { f[++n] = substr(s, 1, p - 1); s = substr(s, p + 1) }
            f[++n] = s
        }
        out = ""
        for (i = KS[k]; i <= n && (KE[k] == 0 || i <= KE[k]); i++) out = out (i > KS[k] ? T : "") f[i]
    }
    if (KB[k]) sub(/^[ \t]+/, "", out)
    return out
}
function keycmp(a, b,    k, x, y, c) {
    for (k = 1; k <= NK; k++) {
        x = key(a, k); y = key(b, k)
        if (KN[k]) { x = x + 0; y = y + 0 }
        else if (KF[k]) { x = toupper(x) ""; y = toupper(y) "" }
        else { x = x ""; y = y "" }
        c = x < y ? -1 : (x > y ? 1 : 0)
        if (c != 0) return KR[k] ? -c : c
    }
    return 0
}
function cmp(i1, v1, i2, v2,    c) {
    c = keycmp(v1, v2)
    if (c == 0 && !UNIQ && !STABLE) {
        c = (v1 "") < (v2 "") ? -1 : ((v1 "") > (v2 "") ? 1 : 0)
        if (REV) c = -c
    }
    if (c == 0) c = (i1 + 0 < i2 + 0) ? -1 : ((i1 + 0 > i2 + 0) ? 1 : 0)
    return c
}
END {
    n = asort(line, out, "cmp")
    for (i = 1; i <= n; i++) {
        if (UNIQ && i > 1 && keycmp(out[i], prev) == 0) continue
        print out[i]
        prev = out[i]
    }
}`, len(keys), grev, b2i(has("u")), b2i(has("s")), sep, strings.Join(keys, "\n    "))
	if err := galaxySafeText(prog); err != nil {
		return nil, err
	}
	call := awkCall(prog)
	call.approx = "galaxy.approx.sort"
	return []gxCall{call}, nil
}

// ------------------------------------------------------------------ uniq

func gxUniq(args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "", map[string]string{
		"count": "c", "repeated": "d", "unique": "u", "ignore-case": "i"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "cdui"); err != nil {
		return nil, err
	}
	if len(ops) > 0 {
		return nil, errNoGalaxyTool
	}
	b := func(k string) int {
		if flags[k] != nil {
			return 1
		}
		return 0
	}
	prog := fmt.Sprintf(`BEGIN { C = %d; D = %d; U = %d; I = %d }
function emit() {
    if ((D && cnt < 2) || (U && cnt > 1)) return
    if (C) printf "%%7d %%s\n", cnt, prev
    else print prev
}
{
    k = I ? tolower($0) : $0
    if (NR > 1 && k == pk) { cnt++; next }
    if (NR > 1) emit()
    prev = $0; pk = k; cnt = 1
}
END { if (NR) emit() }`, b("c"), b("d"), b("u"), b("i"))
	return []gxCall{awkCall(prog)}, nil
}

// ------------------------------------------------------------------ wc

func gxWc(args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "", map[string]string{"lines": "l", "words": "w"})
	if err != nil {
		return nil, err
	}
	if len(ops) > 0 || len(flags) != 1 {
		return nil, errNoGalaxyTool
	}
	switch {
	case flags["l"] != nil:
		return []gxCall{awkCall(`{ n += (RT == "\n") } END { print n + 0 }`)}, nil
	case flags["w"] != nil:
		return []gxCall{awkCall(`{ n += NF } END { print n + 0 }`)}, nil
	}
	return nil, errNoGalaxyTool
}

// ------------------------------------------------------------------ cut

// cutSelector traduce una lista di campi (1,3-5,7-) in un'espressione awk su i.
func cutSelector(list string) (string, error) {
	var parts []string
	for _, r := range strings.Split(list, ",") {
		a, b, isRange := strings.Cut(r, "-")
		switch {
		case !isRange:
			n, err := strconv.Atoi(a)
			if err != nil || n < 1 {
				return "", gxOpt(list)
			}
			parts = append(parts, fmt.Sprintf("i == %d", n))
		case a == "":
			n, err := strconv.Atoi(b)
			if err != nil {
				return "", gxOpt(list)
			}
			parts = append(parts, fmt.Sprintf("i <= %d", n))
		case b == "":
			n, err := strconv.Atoi(a)
			if err != nil {
				return "", gxOpt(list)
			}
			parts = append(parts, fmt.Sprintf("i >= %d", n))
		default:
			x, err1 := strconv.Atoi(a)
			y, err2 := strconv.Atoi(b)
			if err1 != nil || err2 != nil {
				return "", gxOpt(list)
			}
			parts = append(parts, fmt.Sprintf("(i >= %d && i <= %d)", x, y))
		}
	}
	return strings.Join(parts, " || "), nil
}

func gxCut(args []string) ([]gxCall, error) {
	flags, ops, err := parseFlags(args, "fdc", map[string]string{"fields": "f", "delimiter": "d", "characters": "c", "only-delimited": "s"})
	if err != nil {
		return nil, err
	}
	if err := onlyFlags(flags, "fdcs"); err != nil {
		return nil, err
	}
	if len(ops) > 0 {
		return nil, errNoGalaxyTool
	}
	if v := flags["c"]; len(v) > 0 {
		sel, err := cutSelector(v[len(v)-1])
		if err != nil {
			return nil, err
		}
		return []gxCall{awkCall(fmt.Sprintf(`{ out = ""; for (i = 1; i <= length($0); i++) if (%s) out = out substr($0, i, 1); print out }`, sel))}, nil
	}
	v := flags["f"]
	if len(v) == 0 {
		return nil, gxOpt("-f")
	}
	sel, err := cutSelector(v[len(v)-1])
	if err != nil {
		return nil, err
	}
	d := "\t"
	if dv := flags["d"]; len(dv) > 0 {
		d = dv[len(dv)-1]
		if len([]rune(d)) != 1 {
			return nil, gxOpt("-d " + d)
		}
	}
	only := 0
	if flags["s"] != nil {
		only = 1
	}
	// separazione letterale con index(): nessuna espressione regolare
	prog := fmt.Sprintf(`BEGIN { D = %s; ONLY = %d }
{
    if (index($0, D) == 0) { if (!ONLY) print; next }
    n = 0; s = $0
    while ((p = index(s, D)) > 0) { f[++n] = substr(s, 1, p - 1); s = substr(s, p + 1) }
    f[++n] = s
    out = ""; sep = ""
    for (i = 1; i <= n; i++) if (%s) { out = out sep f[i]; sep = D }
    print out
}`, awkString(d), only, sel)
	return []gxCall{awkCall(prog)}, nil
}

// ------------------------------------------------------------------ tr

func gxTr(args []string) ([]gxCall, error) {
	if len(args) != 2 {
		return nil, errNoGalaxyTool
	}
	lower := map[string]bool{"a-z": true, "[:lower:]": true, "[a-z]": true}
	upper := map[string]bool{"A-Z": true, "[:upper:]": true, "[A-Z]": true}
	switch {
	case upper[args[0]] && lower[args[1]]:
		return []gxCall{awkCall(`{ print tolower($0) }`)}, nil
	case lower[args[0]] && upper[args[1]]:
		return []gxCall{awkCall(`{ print toupper($0) }`)}, nil
	}
	return nil, errNoGalaxyTool
}
