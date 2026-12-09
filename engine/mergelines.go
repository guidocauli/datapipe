// PipeNode Studio — Guido Cauli
//
// Unione riga per riga: la riga i dell'uscita unisce le righe i dei rami
// attivi, nell'ordine delle porte d'ingresso, con un separatore scelto
// (come paste, ma con un separatore di più caratteri). I rami più corti
// contribuiscono righe vuote.
package engine

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// MergeLines è la modalità dell'Unione riga per riga.
const MergeLines = "lines"

// MergeSep è il separatore effettivo: le sequenze \t, \n, \r e \\ diventano
// i caratteri corrispondenti; vuoto = tabulazione.
func MergeSep(s string) string {
	if s == "" {
		return "\t"
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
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

// ZipLines unisce riga per riga i lettori in w.
func ZipLines(w io.Writer, rs []io.Reader, sep string) error {
	scs := make([]*bufio.Reader, len(rs))
	for i, r := range rs {
		scs[i] = bufio.NewReaderSize(r, 64<<10)
	}
	done := make([]bool, len(rs))
	bw := bufio.NewWriterSize(w, 64<<10)
	for {
		any := false
		parts := make([]string, len(scs))
		for i, sc := range scs {
			if done[i] {
				continue
			}
			line, err := sc.ReadString('\n')
			if line != "" {
				any = true
				parts[i] = strings.TrimRight(line, "\r\n")
			}
			if err != nil {
				if err != io.EOF {
					return err
				}
				done[i] = true
			}
		}
		if !any {
			break
		}
		bw.WriteString(strings.Join(parts, sep))
		bw.WriteByte('\n')
	}
	return bw.Flush()
}

func (r *Runner) execMergeLines(n *Node, active []inPkt, sample bool) *Outcome {
	var rs []io.Reader
	code := 0
	for _, ip := range active {
		rc, err := ip.pkt.Open()
		if err != nil {
			return fail(err.Error())
		}
		defer rc.Close()
		rs = append(rs, rc)
		code = ip.pkt.Code
	}
	sw := &spoolWriter{}
	if err := ZipLines(sw, rs, MergeSep(n.JoinSep)); err != nil {
		return fail(err.Error())
	}
	pk, err := sw.packet(code, sample)
	if err != nil {
		return fail(err.Error())
	}
	return ok(pk, Result{Message: fmt.Sprintf(i18n.T("eng.msg.zip"), len(active))})
}

// zipAwk unisce riga per riga i file indicati (separatore in PNS_SEP):
// usato dagli export per la shell e da CWL.
const zipAwk = `BEGIN { sep = ENVIRON["PNS_SEP"]; n = ARGC - 1
  for (;;) { any = 0; line = ""
    for (i = 1; i <= n; i++) { s = ""; if ((getline s < ARGV[i]) > 0) { any = 1; sub(/\r$/, "", s) }; line = (i > 1 ? line sep : "") s }
    if (!any) break; print line } }`
