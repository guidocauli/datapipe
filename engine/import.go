// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Import di un one-liner di shell come catena di nodi.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Programmi che modificano il sistema o la rete: diventano nodi con effetti.
var effectPrograms = map[string]bool{
	"tee": true, "rm": true, "mv": true, "cp": true, "dd": true, "mkdir": true, "touch": true,
	"chmod": true, "chown": true, "ln": true, "install": true, "rsync": true, "scp": true,
	"sftp": true, "truncate": true, "shred": true, "kill": true, "pkill": true, "systemctl": true,
}

// Programmi che leggono dalla rete o dal tempo: non deterministici.
var nondetPrograms = map[string]bool{
	"curl": true, "wget": true, "ssh": true, "date": true, "dig": true, "host": true, "nslookup": true,
	"ping": true, "shuf": true, "uuidgen": true, "mktemp": true, "ps": true, "top": true, "df": true,
	"free": true, "uptime": true, "who": true, "w": true, "ss": true, "netstat": true, "ip": true,
}

// Programmi il cui risultato dipende dall'input intero.
var fullInputPrograms = map[string]bool{
	"sort": true, "wc": true, "tail": true, "tac": true, "column": true, "uniq": false,
}

// Programmi per cui exit code 1 non è un errore.
var okOnePrograms = map[string]bool{"grep": true, "egrep": true, "fgrep": true, "rg": true, "diff": true, "cmp": true}

// scan restituisce, per ogni carattere, se è fuori dagli apici (e non preceduto da backslash).
func scan(s string) ([]rune, []bool) {
	rs, top, _ := scanQuotes(s)
	return rs, top
}

// scanQuotes è come scan e dice anche quali caratteri stanno tra apici singoli
// (dove la shell non espande niente).
func scanQuotes(s string) ([]rune, []bool, []bool) {
	rs := []rune(s)
	top := make([]bool, len(rs))
	single := make([]bool, len(rs))
	var q rune
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case q == '\'':
			if c == '\'' {
				q = 0
			} else {
				single[i] = true
			}
		case q == '"':
			if c == '\\' && i+1 < len(rs) {
				i++
			} else if c == '"' {
				q = 0
			}
		case c == '\\' && i+1 < len(rs):
			i++
		case c == '\'' || c == '"':
			q = c
		default:
			top[i] = true
		}
	}
	return rs, top, single
}

// splitPipe divide la riga sui | di primo livello; ok è false se ci sono
// costrutti che non si possono scomporre (&&, ||, ;, sottoshell, a capo).
func splitPipe(s string) ([]string, bool) {
	rs, top := scan(s)
	var parts []string
	start := 0
	ok := true
	for i, c := range rs {
		if !top[i] {
			continue
		}
		switch c {
		case '|':
			if i+1 < len(rs) && rs[i+1] == '|' || i > 0 && rs[i-1] == '|' {
				ok = false
				continue
			}
			if i > 0 && rs[i-1] == '>' { // >|
				continue
			}
			parts = append(parts, string(rs[start:i]))
			start = i + 1
		case ';', '\n', '(', ')', '{', '}':
			ok = false
		case '&':
			if !(i > 0 && rs[i-1] == '>') && !(i+1 < len(rs) && rs[i+1] == '>') {
				ok = false
			}
		}
	}
	parts = append(parts, string(rs[start:]))
	return parts, ok
}

// needsShell dice se un segmento usa funzioni della shell (variabili, glob,
// sostituzioni, redirezioni particolari) e va quindi in un nodo Script.
func needsShell(seg string) bool {
	rs, top, single := scanQuotes(seg)
	for i, c := range rs {
		if !top[i] {
			// Le variabili tra apici doppi vengono comunque espanse; tra apici singoli no.
			if !single[i] && (c == '$' || c == '`') {
				return true
			}
			continue
		}
		switch c {
		case '$', '`', '*', '?', '[', '~':
			return true
		case '>':
			if i+1 < len(rs) && (rs[i+1] == '&' || rs[i+1] == '>') {
				return true
			}
			if i > 0 && rs[i-1] >= '0' && rs[i-1] <= '9' {
				return true
			}
		}
	}
	return false
}

type redirect struct {
	in, out string
}

// takeRedirects estrae "< file" e "> file" di primo livello dagli argomenti.
func takeRedirects(words []string) ([]string, redirect, error) {
	var r redirect
	var out []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "<" || w == ">":
			if i+1 >= len(words) {
				return nil, r, fmt.Errorf(i18n.T("eng.import.redir_no_file"), w)
			}
			if w == "<" {
				r.in = words[i+1]
			} else {
				r.out = words[i+1]
			}
			i++
		case strings.HasPrefix(w, "<") && len(w) > 1:
			r.in = w[1:]
		case strings.HasPrefix(w, ">") && len(w) > 1:
			r.out = w[1:]
		default:
			out = append(out, w)
		}
	}
	return out, r, nil
}

// ImportShell converte un one-liner in nodi e archi. Gli id usano prefix;
// stdinConnected indica che il primo comando riceverà dati da un nodo esistente.
func ImportShell(line string, prefix string, x0, y0 float64, stdinConnected bool) (*Pipeline, error) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "$ ")
	if line == "" {
		return nil, errors.New(i18n.T("eng.import.empty"))
	}
	p := &Pipeline{Version: FormatVersion}
	k := 0
	nextID := func() string { k++; return fmt.Sprintf("%s%d", prefix, k) }
	x := x0
	place := func(n *Node) {
		n.Pos = [2]float64{x, y0}
		x += 270
		p.Nodes = append(p.Nodes, n)
	}
	link := func(from, to *Node) {
		if from != nil {
			p.Edges = append(p.Edges, Edge{From: from.ID + "." + from.OutPorts()[0], To: to.ID + ".in"})
		}
	}

	segs, ok := splitPipe(line)
	if !ok {
		n := &Node{ID: nextID(), Type: TypeScript, Label: i18n.T("eng.import.shell_cmd"), Lang: "bash", Code: line + "\n",
			Input: "stdin", Output: "stdout"}
		if !stdinConnected {
			n.Input = "none"
		}
		place(n)
		return p, nil
	}
	var prev *Node
	for i, seg := range segs {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			return nil, fmt.Errorf(i18n.T("eng.import.empty_seg"), i+1)
		}
		first := i == 0
		last := i == len(segs)-1
		if needsShell(seg) {
			n := &Node{ID: nextID(), Type: TypeScript, Label: shortLabel(seg), Lang: "bash", Code: seg + "\n",
				Input: "stdin", Output: "stdout"}
			if first && !stdinConnected {
				n.Input = "none"
			}
			place(n)
			link(prev, n)
			prev = n
			continue
		}
		words, rd, err := takeRedirects(SplitArgs(seg))
		if err != nil {
			return nil, err
		}
		if len(words) == 0 {
			return nil, fmt.Errorf(i18n.T("eng.import.no_cmd"), i+1)
		}
		if rd.in != "" {
			in := &Node{ID: nextID(), Type: TypeInput, Label: filepath.Base(rd.in), Source: "file", Path: rd.in}
			place(in)
			link(prev, in)
			prev = in
		}
		prog, args := words[0], words[1:]
		// "cat file" all'inizio diventa un nodo Input.
		if first && rd.in == "" && prog == "cat" && len(args) == 1 && !strings.HasPrefix(args[0], "-") {
			in := &Node{ID: nextID(), Type: TypeInput, Label: filepath.Base(args[0]), Source: "file", Path: args[0]}
			place(in)
			prev = in
		} else {
			n := &Node{ID: nextID(), Type: TypeCommand, Label: prog, Program: prog, Args: args,
				Input: "stdin", Output: "stdout"}
			if first && rd.in == "" && !stdinConnected {
				n.Input = "none"
			}
			base := filepath.Base(prog)
			if okOnePrograms[base] {
				n.OkCodes = []int{0, 1}
			}
			if effectPrograms[base] {
				n.Flags = append(n.Flags, FlagEffects)
			}
			if nondetPrograms[base] {
				n.Flags = append(n.Flags, FlagNondeterministic)
			}
			if fullInputPrograms[base] {
				n.Flags = append(n.Flags, FlagFullInput)
			}
			place(n)
			link(prev, n)
			prev = n
		}
		if rd.out != "" {
			if !last {
				return nil, fmt.Errorf(i18n.T("eng.import.redir_middle"), i+1)
			}
			o := &Node{ID: nextID(), Type: TypeOutput, Label: filepath.Base(rd.out), Path: rd.out}
			place(o)
			link(prev, o)
			prev = o
		}
	}
	return p, nil
}

func shortLabel(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return "Script"
	}
	return f[0]
}

// Merge aggiunge i nodi e gli archi di frag a p, rinominando gli id in conflitto.
// Restituisce la mappa vecchio id -> nuovo id.
func (p *Pipeline) Merge(frag *Pipeline) map[string]string {
	ren := map[string]string{}
	for _, n := range frag.Nodes {
		id := n.ID
		for i := 2; p.NodeByID(id) != nil; i++ {
			id = fmt.Sprintf("%s_%d", n.ID, i)
		}
		ren[n.ID] = id
		c := *n
		c.ID = id
		p.Nodes = append(p.Nodes, &c)
	}
	for _, e := range frag.Edges {
		fn, fp := splitRef(e.From)
		tn, tp := splitRef(e.To)
		p.Edges = append(p.Edges, Edge{From: ren[fn] + "." + fp, To: ren[tn] + "." + tp})
	}
	return ren
}
