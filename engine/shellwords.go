// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import "strings"

// SplitArgs divide una riga di argomenti con le regole di quoting di bash
// (apici singoli, doppi, backslash), senza espansioni.
func SplitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var q rune
	has := false
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			} else if c == '\\' && q == '"' && i+1 < len(rs) && strings.ContainsRune(`"\$`+"`", rs[i+1]) {
				i++
				cur.WriteRune(rs[i])
			} else {
				cur.WriteRune(c)
			}
		case c == '\'' || c == '"':
			q, has = c, true
		case c == ' ' || c == '\t' || c == '\n':
			if cur.Len() > 0 || has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		case c == '\\' && i+1 < len(rs):
			i++
			cur.WriteRune(rs[i])
		default:
			cur.WriteRune(c)
		}
	}
	if cur.Len() > 0 || has {
		out = append(out, cur.String())
	}
	return out
}

// JoinArgs ricompone gli argomenti quotando dove serve.
func JoinArgs(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		switch {
		case a == "":
			parts[i] = "''"
		case strings.ContainsAny(a, " \t\n'\"\\$`|&;<>()*?[]#~"):
			parts[i] = shq(a)
		default:
			parts[i] = a
		}
	}
	return strings.Join(parts, " ")
}
