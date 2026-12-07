// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Confronto riga per riga tra due output (diff unificato semplice).
package engine

import (
	"fmt"
	"strings"
)

type DiffLine struct {
	Op   byte // ' ', '-', '+'
	Text string
}

const maxDiffLines = 4000

// LineDiff calcola le differenze tra a e b con la sottosequenza comune più lunga.
func LineDiff(a, b string) ([]DiffLine, bool) {
	al := splitLines(a)
	bl := splitLines(b)
	truncated := false
	if len(al) > maxDiffLines {
		al, truncated = al[:maxDiffLines], true
	}
	if len(bl) > maxDiffLines {
		bl, truncated = bl[:maxDiffLines], true
	}
	// Prefisso e suffisso comuni accorciano la tabella.
	pre := 0
	for pre < len(al) && pre < len(bl) && al[pre] == bl[pre] {
		pre++
	}
	suf := 0
	for suf < len(al)-pre && suf < len(bl)-pre && al[len(al)-1-suf] == bl[len(bl)-1-suf] {
		suf++
	}
	am, bm := al[pre:len(al)-suf], bl[pre:len(bl)-suf]
	n, m := len(am), len(bm)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if am[i] == bm[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var out []DiffLine
	for _, l := range al[:pre] {
		out = append(out, DiffLine{' ', l})
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && am[i] == bm[j]:
			out = append(out, DiffLine{' ', am[i]})
			i++
			j++
		case j < m && (i == n || lcs[i][j+1] >= lcs[i+1][j]):
			out = append(out, DiffLine{'+', bm[j]})
			j++
		default:
			out = append(out, DiffLine{'-', am[i]})
			i++
		}
	}
	for _, l := range al[len(al)-suf:] {
		out = append(out, DiffLine{' ', l})
	}
	return out, truncated
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// FormatDiff mostra solo le righe cambiate con context righe intorno.
func FormatDiff(d []DiffLine, context int) (string, int, int) {
	add, del := 0, 0
	keep := make([]bool, len(d))
	for i, l := range d {
		if l.Op != ' ' {
			if l.Op == '+' {
				add++
			} else {
				del++
			}
			for k := i - context; k <= i+context; k++ {
				if k >= 0 && k < len(d) {
					keep[k] = true
				}
			}
		}
	}
	var sb strings.Builder
	gap := false
	for i, l := range d {
		if !keep[i] {
			gap = true
			continue
		}
		if gap && sb.Len() > 0 {
			sb.WriteString("@@\n")
		}
		gap = false
		fmt.Fprintf(&sb, "%c %s\n", l.Op, l.Text)
	}
	return sb.String(), add, del
}
