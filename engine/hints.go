// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Messaggi d'errore guidati: dato un nodo fallito, il suo risultato e lo
// stderr, Explain spiega la causa probabile in parole semplici e, quando
// c'è, propone una correzione da applicare con un clic (ApplyFix).
package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Correzioni applicabili da Explain.
const (
	FixOkCode   = "ok_code"   // aggiunge Arg ai codici di uscita accettati
	FixTimeout  = "timeout"   // porta il timeout del nodo ad Arg secondi
	FixMemLimit = "mem_limit" // porta il limite di memoria ad Arg MB
	FixScriptLF = "script_lf" // a capo Unix nel codice dello script
)

// Hint è una spiegazione, con una correzione facoltativa.
type Hint struct {
	Text  string `json:"text"`
	Fix   string `json:"fix,omitempty"`
	Arg   string `json:"arg,omitempty"`
	Label string `json:"label,omitempty"` // testo del pulsante della correzione
}

// programmi per cui il codice 1 non è un errore
var noMatchPrograms = map[string]string{
	"grep": "eng.hint.nomatch_grep", "egrep": "eng.hint.nomatch_grep", "fgrep": "eng.hint.nomatch_grep",
	"zgrep": "eng.hint.nomatch_grep", "rg": "eng.hint.nomatch_grep", "ag": "eng.hint.nomatch_grep", "pcregrep": "eng.hint.nomatch_grep",
	"diff": "eng.hint.nomatch_diff", "cmp": "eng.hint.nomatch_diff", "colordiff": "eng.hint.nomatch_diff",
}

var (
	reModule   = regexp.MustCompile(`(?:ModuleNotFoundError|ImportError): No module named '([^'.]+)`)
	reNoFile   = regexp.MustCompile(`(?:^|[\s:'"])([^\s:'"]+): (?:No such file or directory|File o directory non esistente)`)
	reOpenFile = regexp.MustCompile(`open ([^:]+): no such file or directory`)
	reCmdNF    = regexp.MustCompile(`(?:^|\s)([^\s:]+): (?:command not found|comando non trovato)`)
	reRLoad    = regexp.MustCompile(`there is no package called ['‘]([^'’]+)['’]`)
)

// Explain spiega l'errore di un nodo. stderr è il testo degli errori del
// programma (anche parziale); timeout è il timeout dell'anteprima in secondi.
func Explain(n *Node, r Result, stderr string, timeout float64) []Hint {
	if n == nil || (r.Status != StError && r.Status != StBlocked) {
		return nil
	}
	if r.Status == StBlocked {
		return []Hint{{Text: i18n.T("eng.hint.blocked")}}
	}
	var hs []Hint
	add := func(h Hint) {
		for _, x := range hs {
			if x.Text == h.Text {
				return
			}
		}
		hs = append(hs, h)
	}
	msg := r.Message
	all := stderr + "\n" + msg
	low := strings.ToLower(all)
	prog := filepath.Base(n.Program)
	if strings.HasSuffix(strings.ToLower(prog), ".exe") {
		prog = prog[:len(prog)-4]
	}
	local := n.Host == "" && n.Container == "" && n.Conda == ""

	// nessuna corrispondenza: per grep e diff il codice 1 non è un errore
	if key, ok := noMatchPrograms[prog]; ok && r.ExitCode == 1 && strings.TrimSpace(stderr) == "" && !r.TimedOut {
		add(Hint{Text: i18n.T(key), Fix: FixOkCode, Arg: "1", Label: i18n.T("eng.hint.fix_okcode")})
	}
	// timeout dell'anteprima o del nodo
	if r.TimedOut || strings.HasSuffix(msg, "timeout") || strings.Contains(msg, ": timeout") {
		cur := n.Timeout
		if cur <= 0 {
			cur = timeout
		}
		next := cur * 4
		if next < 60 {
			next = 60
		}
		arg := strconv.FormatFloat(next, 'f', -1, 64)
		if r.Mode == ModeSample {
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.timeout_preview"), fmtNum(cur)), Fix: FixTimeout, Arg: arg,
				Label: fmt.Sprintf(i18n.T("eng.hint.fix_timeout"), arg)})
		} else {
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.timeout_full"), fmtNum(cur)), Fix: FixTimeout, Arg: arg,
				Label: fmt.Sprintf(i18n.T("eng.hint.fix_timeout"), arg)})
		}
	}
	// limite di memoria del nodo o processo ucciso (spesso per memoria)
	switch {
	case r.MemLimit:
		next := strconv.Itoa(max(n.MemLimit*2, 256))
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.memlimit"), n.MemLimit), Fix: FixMemLimit, Arg: next,
			Label: fmt.Sprintf(i18n.T("eng.hint.fix_memlimit"), next)})
	case r.ExitCode == 137 || (r.ExitCode == -1 && strings.Contains(stderr, "Killed")) || strings.Contains(msg, "signal: killed"):
		add(Hint{Text: i18n.T("eng.hint.killed")})
	}
	// programma che non c'è
	if (r.ExitCode == 127 || strings.Contains(low, "executable file not found") || strings.Contains(msg, fmt.Sprintf(i18n.T("eng.err.prog_not_found"), n.Program))) &&
		n.Program != "" && n.Type != TypeScript {
		switch {
		case n.Conda != "":
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.notfound_conda"), n.Program, n.Conda)})
		case local:
			if _, err := exec.LookPath(n.Program); err != nil || r.ExitCode == 127 {
				add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.notfound"), n.Program)})
			}
		case n.Host != "":
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.notfound_ssh"), n.Program, n.Host)})
		case n.Container != "":
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.notfound_container"), n.Program, n.Container)})
		}
	}
	// bash scrive $'nome\r' per un comando con l'a capo di Windows: è il caso CRLF sotto
	crlf := strings.Contains(stderr, `\r'`) || strings.Contains(stderr, "\r: command not found")
	if m := reCmdNF.FindStringSubmatch(stderr); m != nil && !crlf {
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.cmd_notfound"), strings.Trim(m[1], "'"))})
	}
	// script scritto con gli a capo di Windows
	if crlf ||
		(n.Type == TypeScript && strings.Contains(n.Code, "\r\n") && strings.Contains(low, "syntax error")) {
		h := Hint{Text: i18n.T("eng.hint.crlf")}
		if n.Type == TypeScript {
			h.Fix, h.Label = FixScriptLF, i18n.T("eng.hint.fix_crlf")
		}
		add(h)
	}
	// permessi
	if r.ExitCode == 126 || strings.Contains(low, "permission denied") && !strings.Contains(all, "(publickey") {
		add(Hint{Text: i18n.T("eng.hint.permission")})
	}
	if strings.Contains(low, "exec format error") {
		add(Hint{Text: i18n.T("eng.hint.exec_format")})
	}
	// moduli e pacchetti mancanti
	if m := reModule.FindStringSubmatch(stderr); m != nil {
		if n.Conda != "" {
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.pymodule_conda"), m[1], n.Conda)})
		} else {
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.pymodule"), m[1])})
		}
	}
	if m := reRLoad.FindStringSubmatch(stderr); m != nil {
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.rpackage"), m[1])})
	}
	// file che non esistono
	if m := reNoFile.FindStringSubmatch(stderr); m != nil {
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.nofile"), m[1])})
	} else if m := reOpenFile.FindStringSubmatch(msg); m != nil {
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.nofile"), m[1])})
	}
	// awk e jq
	if (prog == "awk" || prog == "gawk" || prog == "mawk") && strings.Contains(low, "syntax error") {
		add(Hint{Text: i18n.T("eng.hint.awk_syntax")})
	}
	if prog == "jq" && (strings.Contains(stderr, "parse error") || strings.Contains(stderr, "Invalid numeric literal") || strings.Contains(stderr, "Invalid literal")) {
		add(Hint{Text: i18n.T("eng.hint.jq_input")})
	}
	if strings.Contains(stderr, "UnicodeDecodeError") {
		add(Hint{Text: i18n.T("eng.hint.encoding")})
	}
	// SSH
	if n.Host != "" {
		switch {
		case strings.Contains(stderr, "Permission denied (publickey"):
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.ssh_key"), n.Host)})
		case strings.Contains(stderr, "Host key verification failed"):
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.ssh_hostkey"), n.Host)})
		case strings.Contains(stderr, "Could not resolve hostname"):
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.ssh_resolve"), n.Host)})
		case strings.Contains(stderr, "Connection refused") || strings.Contains(stderr, "Connection timed out") || strings.Contains(stderr, "No route to host"):
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.ssh_connect"), n.Host)})
		}
	}
	// container
	if n.Container != "" && (strings.Contains(low, "manifest unknown") || strings.Contains(low, "pull access denied") ||
		strings.Contains(low, "image not known") || strings.Contains(low, "unable to find image") || strings.Contains(low, "repository does not exist")) {
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.image"), n.Container)})
	}
	// ambiente conda
	if n.Conda != "" && (strings.Contains(all, "PackagesNotFoundError") || strings.Contains(all, "nothing provides") ||
		strings.Contains(low, "could not solve") || strings.Contains(all, "LibMambaUnsatisfiableError")) {
		add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.conda_solve"), n.Conda)})
	}
	// file di input del nodo Input
	if n.Type == TypeInput && (n.Source == "" || n.Source == SourceFile) && len(hs) == 0 {
		if _, err := os.Stat(n.Path); err != nil && strings.Contains(low, "no such file") {
			add(Hint{Text: fmt.Sprintf(i18n.T("eng.hint.nofile"), n.Path)})
		}
	}
	// output troppo grande per un nodo che legge tutto
	if strings.Contains(msg, i18n.T("eng.msg.too_big_preview")) && !n.HasFlag("full_input") {
		add(Hint{Text: i18n.T("eng.hint.too_big")})
	}
	return hs
}

// ApplyFix applica al nodo la correzione proposta da un Hint.
func ApplyFix(n *Node, fix, arg string) bool {
	switch fix {
	case FixOkCode:
		c, err := strconv.Atoi(arg)
		if err != nil {
			return false
		}
		if len(n.OkCodes) == 0 {
			n.OkCodes = []int{0}
		}
		for _, x := range n.OkCodes {
			if x == c {
				return true
			}
		}
		n.OkCodes = append(n.OkCodes, c)
		return true
	case FixTimeout:
		f, err := strconv.ParseFloat(arg, 64)
		if err != nil || f <= 0 {
			return false
		}
		n.Timeout = f
		return true
	case FixMemLimit:
		m, err := strconv.Atoi(arg)
		if err != nil || m <= 0 {
			return false
		}
		n.MemLimit = m
		return true
	case FixScriptLF:
		n.Code = strings.ReplaceAll(n.Code, "\r\n", "\n")
		return true
	}
	return false
}
