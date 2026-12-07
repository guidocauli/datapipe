// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Export della pipeline come script bash autonomo.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// shq quota una stringa per bash con apici singoli.
func shq(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func bashVar(name string) string { return "V_" + name }

func portVar(node, port string) string {
	return "A_" + sanitize(node) + "_" + sanitize(port)
}

var nonIdent = regexp.MustCompile(`[^A-Za-z0-9_]`)

func sanitize(s string) string { return nonIdent.ReplaceAllString(s, "_") }

var placeholderRe = regexp.MustCompile(`\{(var:[A-Za-z_][A-Za-z0-9_]*|dir|tmp|cpus|in[0-9]*|out)\}`)

// bashWord traduce un argomento con segnaposto in una parola bash.
func bashWord(s string, files map[string]string, tmp string) string {
	var sb strings.Builder
	last := 0
	for _, m := range placeholderRe.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > last {
			sb.WriteString(shq(s[last:m[0]]))
		}
		name := s[m[2]:m[3]]
		switch {
		case strings.HasPrefix(name, "var:"):
			sb.WriteString(`"${` + bashVar(name[4:]) + `}"`)
		case name == "dir":
			sb.WriteString(`"${DIR}"`)
		case name == "tmp":
			sb.WriteString(`"` + tmp + `"`)
		case name == "cpus":
			sb.WriteString(`"${PNS_CPUS:-1}"`)
		default:
			if f, ok := files[name]; ok {
				sb.WriteString(`"` + f + `"`)
			} else {
				sb.WriteString(`"/dev/null"`)
			}
		}
		last = m[1]
	}
	if last < len(s) {
		sb.WriteString(shq(s[last:]))
	}
	if sb.Len() == 0 {
		return "''"
	}
	return sb.String()
}

var bashOps = map[string]string{"": "-eq", "=": "-eq", "==": "-eq", "!=": "-ne", "<": "-lt", "<=": "-le", ">": "-gt", ">=": "-ge"}

// ExportBash genera uno script bash equivalente alla pipeline (modalità completa).
func ExportBash(p *Pipeline, version string) (string, error) {
	s, _, err := exportBashPlan(p, version)
	return s, err
}

type nodeBlock struct {
	node *Node
	code string
}

// exportBashPlan genera lo script e, a parte, il blocco di codice di ogni nodo.
func exportBashPlan(p *Pipeline, version string) (string, []nodeBlock, error) {
	var blocks []nodeBlock
	order, err := p.Validate()
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	w := func(format string, a ...interface{}) { fmt.Fprintf(&b, format, a...) }

	w("#!/usr/bin/env bash\n")
	w(i18n.T("exp.generated"), version)
	if p.Name != "" {
		w("# Pipeline: %s\n", strings.ReplaceAll(p.Name, "\n", " "))
	}
	w("%s", i18n.T("exp.regex_note"))
	w("set -u\n")
	w("T=$(mktemp -d) || exit 1\ntrap 'rm -rf \"$T\"' EXIT\n")
	w("DIR=${PNS_DIR:-%s}\n", shq(p.Dir))
	w("cd \"$DIR\" || exit 1\n\n")
	if len(p.Vars) > 0 {
		w("%s", i18n.T("exp.vars_header"))
		for _, v := range p.Vars {
			if v.Secret {
				w(i18n.T("exp.secret_var"), bashVar(v.Name), v.Name, v.Name)
				continue
			}
			w("%s=${%s:-%s}\n", bashVar(v.Name), v.Name, shq(v.Value))
		}
		w("\n")
	}
	w("%s", i18n.T("exp.fail_func"))
	for _, n := range order {
		if n.Conda != "" {
			w("%s", condaBashFunc)
			break
		}
	}

	// Stato delle porte e file dei dati.
	files := map[string]string{} // "nodo.porta" -> file
	var flags []string
	for _, n := range order {
		for _, port := range n.OutPorts() {
			flags = append(flags, portVar(n.ID, port)+"=0")
		}
		w("RC_%s=0\n", sanitize(n.ID))
	}
	sort.Strings(flags)
	w("%s\n\n", strings.Join(flags, " "))

	edgeTo := map[string]string{}
	for _, e := range p.Edges {
		edgeTo[e.To] = e.From
	}

	for _, n := range order {
		id := sanitize(n.ID)
		blkStart := b.Len()
		w("# --- %s (%s)\n", strings.ReplaceAll(n.Name(), "\n", " "), n.Type)
		// Condizione di esecuzione.
		var conds []string
		inFiles := map[string]string{}
		for _, port := range n.InPorts() {
			src, ok := edgeTo[n.ID+"."+port]
			if !ok {
				inFiles[port] = "/dev/null"
				continue
			}
			sn, sp := splitRef(src)
			conds = append(conds, fmt.Sprintf(`[ "$%s" = 1 ]`, portVar(sn, sp)))
			inFiles[port] = files[src]
		}
		joiner := " && "
		if n.Type == TypeMerge || n.Type == TypeLogic {
			joiner = " || "
		}
		indent := ""
		if len(conds) > 0 {
			w("if %s; then\n", strings.Join(conds, joiner))
			indent = "  "
		}
		tmp := "$T/" + id + ".d"
		if n.Frozen {
			exportFrozen(w, p, n, indent, files)
		} else {
			switch n.Type {
			case TypeInput:
				f := "$T/" + id + ".out"
				if n.Source == SourceCommand || n.Source == SourceStream {
					exportSource(w, n, indent, id, tmp, f)
				} else if n.Source == "text" {
					w("%scat > \"%s\" <<'PNS_EOF_%s'\n%s\nPNS_EOF_%s\n", indent, f, id, strings.TrimSuffix(n.Text, "\n"), id)
					if !strings.HasSuffix(n.Text, "\n") {
						w("%struncate -s -1 \"%s\" 2>/dev/null || true\n", indent, f)
					}
				} else {
					w("%scp -- %s \"%s\" || fail %s\n", indent, bashWord(n.Path, nil, tmp), f, shq(n.ID))
				}
				w("%s%s=1\n", indent, portVar(n.ID, "out"))
				files[n.ID+".out"] = f

			case TypeCommand, TypeScript:
				if n.Parallel != 0 && n.Parallel != 1 {
					w(i18n.T("exp.parallel_note"), indent)
				}
				w("%smkdir -p \"%s\"\n", indent, tmp)
				w("%sexport PNS_CPUS=%d DATAPIPE_CPUS=%d\n", indent, maxInt(n.CPUs, 1), maxInt(n.CPUs, 1))
				argFiles := map[string]string{}
				for port, f := range inFiles {
					argFiles[port] = f
				}
				outF := "$T/" + id + ".out"
				errF := "$T/" + id + ".err"
				fileOut := "$T/" + id + ".outfile"
				if n.Output == "file" {
					argFiles["out"] = fileOut
				}
				var argv []string
				custom := false
				switch {
				case n.Host != "" && sshNeedsFiles(n):
					sshFilesExport(w, n, indent, id, tmp, inFiles, outF, errF, fileOut)
					custom = true
				case n.Host != "":
					argv = sshWords(w, n, indent, id, tmp)
				case n.Container != "":
					// I file del nodo vanno nella sua cartella, montata in /pd.
					cmap := map[string]string{"tmp": "/pd", "dir": "/work"}
					for port, f := range inFiles {
						if f != "/dev/null" {
							w("%scp -- \"%s\" \"%s/%s\"\n", indent, f, tmp, port)
						}
						cmap[port] = "/pd/" + port
					}
					if n.Output == "file" {
						cmap["out"] = "/pd/out"
						fileOut = tmp + "/out"
					}
					argv = containerWords(w, n, indent, id, tmp, cmap)
				default:
					if n.Type == TypeScript {
						sp := tmp + "/script" + scriptExt[n.Lang]
						w("%scat > \"%s\" <<'PNS_EOF_%s'\n%s\nPNS_EOF_%s\n", indent, sp, id, strings.TrimSuffix(n.Code, "\n"), id)
						interp := n.Interpreter
						if interp == "" {
							if c, ok := interpreters[n.Lang]; ok {
								interp = c[0]
							}
						}
						argv = append(argv, shq(interp))
						if n.Lang == "pwsh" {
							argv = append(argv, "-NoProfile", "-File")
						}
						argv = append(argv, `"`+sp+`"`)
					} else {
						argv = append(argv, bashWord(n.Program, nil, tmp))
					}
					for _, a := range n.Args {
						argv = append(argv, bashWord(a, argFiles, tmp))
					}
					if n.Conda != "" {
						argv = append([]string{"dp_env_run", bashWord(n.Conda, nil, tmp)}, argv...)
					}
				}
				stdin := "/dev/null"
				if n.Input != "none" && n.Input != "file" {
					stdin = inFiles["in"]
				}
				envs := ""
				if len(n.Env) > 0 && n.Host == "" {
					keys := make([]string, 0, len(n.Env))
					for k := range n.Env {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, k := range keys {
						envs += k + "=" + bashWord(n.Env[k], nil, tmp) + " "
					}
				}
				if !custom {
					w("%s%s%s < \"%s\" > \"%s\" 2> \"%s\"\n", indent, envs, strings.Join(argv, " "), stdin, outF, errF)
					w("%sRC_%s=$?\n", indent, id)
				}
				codes := n.OkCodes
				if len(codes) == 0 {
					codes = []int{0}
				}
				var cs []string
				for _, c := range codes {
					cs = append(cs, fmt.Sprint(c))
				}
				w("%scase $RC_%s in %s) ;; *) cat \"%s\" >&2; fail %s ;; esac\n", indent, id, strings.Join(cs, "|"), errF, shq(n.ID))
				if n.Output == "file" {
					w("%smv -f \"%s\" \"%s\" || fail %s\n", indent, fileOut, outF, shq(n.ID))
				}
				if n.CRLFToLF {
					w("%ssed -i 's/\\r$//' \"%s\"\n", indent, outF)
				}
				w("%s%s=1; %s=1\n", indent, portVar(n.ID, "out"), portVar(n.ID, "err"))
				files[n.ID+".out"] = outF
				files[n.ID+".err"] = errF

			case TypeCondition:
				in := inFiles["in"]
				srcRC := "0"
				if src, ok := edgeTo[n.ID+".in"]; ok {
					sn, _ := splitRef(src)
					srcRC = "$RC_" + sanitize(sn)
				}
				var test string
				switch n.Test {
				case "regex", "":
					test = fmt.Sprintf(`grep -Eq -- %s "%s"`, bashWord(n.Pattern, nil, tmp), in)
				case "exitcode":
					test = fmt.Sprintf(`[ "%s" %s %s ]`, srcRC, bashOps[n.Op], bashWord(n.Value, nil, tmp))
				case "lines":
					test = fmt.Sprintf(`[ "$(awk 'END{print NR}' "%s")" %s %s ]`, in, bashOps[n.Op], bashWord(n.Value, nil, tmp))
				case "empty":
					test = fmt.Sprintf(`[ ! -s "%s" ]`, in)
				case "command":
					var argv []string
					argv = append(argv, bashWord(n.Program, nil, tmp))
					for _, a := range n.Args {
						argv = append(argv, bashWord(a, nil, tmp))
					}
					test = fmt.Sprintf(`%s < "%s" > /dev/null 2>&1`, strings.Join(argv, " "), in)
				}
				w("%sif %s; then %s=1; else %s=1; fi\n", indent, test, portVar(n.ID, "true"), portVar(n.ID, "false"))
				w("%sRC_%s=%s\n", indent, id, srcRC)
				files[n.ID+".true"] = in
				files[n.ID+".false"] = in

			case TypeLogic:
				f := "$T/" + id + ".out"
				// le variabili entrano con il valore attuale
				prog, err := LogicAwk(n, func(s string) string {
					return varRe.ReplaceAllStringFunc(s, func(m string) string {
						name := varRe.FindStringSubmatch(m)[1]
						for _, v := range p.Vars {
							if v.Name == name && !v.Secret {
								return v.Value
							}
						}
						return ""
					})
				})
				if err != nil {
					return "", nil, fmt.Errorf("%s: %w", n.Name(), err)
				}
				pf := tmp + ".awk"
				w(i18n.T("exp.logic_note"), indent, LogicSummary(n))
				w("%scat > \"%s\" <<'PNS_EOF_%s'\n%sPNS_EOF_%s\n", indent, pf, id, prog, id)
				var args []string
				k := 0
				for _, port := range n.InPorts() {
					src, ok := edgeTo[n.ID+"."+port]
					if !ok {
						continue
					}
					k++
					sn, sp := splitRef(src)
					// un ramo non attivo vale come ingresso vuoto
					args = append(args, fmt.Sprintf("fi=%d \"$( [ \"$%s\" = 1 ] && echo \"%s\" || echo /dev/null )\"", k, portVar(sn, sp), files[src]))
				}
				w("%sLC_ALL=C awk -v N=%d -f \"%s\" %s > \"%s\" || fail %s\n", indent, k, pf, strings.Join(args, " "), f, shq(n.ID))
				w("%s%s=1\n", indent, portVar(n.ID, "out"))
				files[n.ID+".out"] = f

			case TypeMerge:
				f := "$T/" + id + ".out"
				w("%s: > \"%s\"\n", indent, f)
				first := true
				for _, port := range n.InPorts() {
					src, ok := edgeTo[n.ID+"."+port]
					if !ok {
						continue
					}
					sn, sp := splitRef(src)
					if n.Mode == "concat" {
						w("%s[ \"$%s\" = 1 ] && cat \"%s\" >> \"%s\"\n", indent, portVar(sn, sp), files[src], f)
					} else {
						kw := "elif"
						if first {
							kw = "if"
						}
						w("%s%s [ \"$%s\" = 1 ]; then cat \"%s\" > \"%s\"; RC_%s=$RC_%s\n", indent, kw, portVar(sn, sp), files[src], f, id, sanitize(sn))
						first = false
					}
				}
				if n.Mode != "concat" && !first {
					w("%sfi\n", indent)
				}
				w("%s%s=1\n", indent, portVar(n.ID, "out"))
				files[n.ID+".out"] = f

			case TypeSub:
				outF := "$T/" + id + ".out"
				errF := "$T/" + id + ".err"
				sets := ""
				keys := make([]string, 0, len(n.SetVars))
				for k := range n.SetVars {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					sets += " --set " + shq(k+"=") + bashWord(n.SetVars[k], nil, tmp)
				}
				w(i18n.T("exp.sub_note"), indent)
				result := " --result"
				if n.OutputNode != "" {
					result = " --result-node " + shq(n.OutputNode)
				}
				w("%spipenode run %s -q%s -i \"%s\"%s > \"%s\" 2> \"%s\" || { cat \"%s\" >&2; fail %s; }\n",
					indent, bashWord(exportSubRef(n.Pipeline, p.Dir), nil, tmp), result, inFiles["in"], sets, outF, errF, errF, shq(n.ID))
				w("%sRC_%s=0; %s=1; %s=1\n", indent, id, portVar(n.ID, "out"), portVar(n.ID, "err"))
				files[n.ID+".out"] = outF
				files[n.ID+".err"] = errF

			case TypeForEach:
				outF := "$T/" + id + ".out"
				errF := "$T/" + id + ".err"
				w("%smkdir -p \"%s\"; : > \"%s\"; : > \"%s\"\n", indent, tmp, outF, errF)
				// Sorgente degli elementi, separati da NUL.
				var feed string
				switch n.Split {
				case "files":
					feed = fmt.Sprintf(`for f in %s; do [ -f "$f" ] && printf '%%s\0' "$f"; done`, globWord(n.Glob))
				case "blocks":
					feed = fmt.Sprintf(`awk 'BEGIN{RS=""}{printf "%%s%%c", $0, 0}' "%s"`, inFiles["in"])
				default:
					feed = fmt.Sprintf(`awk 'length{printf "%%s%%c", $0, 0}' "%s"`, inFiles["in"])
				}
				itemFiles := map[string]string{"in": tmp + "/item", "item": "${ITEM}", "index": "${IDX}", "file": "${FILE}"}
				if n.Output == "file" {
					itemFiles["out"] = tmp + "/itemout"
				}
				var argv []string
				switch n.Body {
				case "pipeline":
					argv = []string{"pipenode", "run", bashWord(exportSubRef(n.Pipeline, p.Dir), nil, tmp), "-q", "-i", `"` + tmp + `/item"`}
				case "script":
					sp := tmp + "/script" + scriptExt[n.Lang]
					w("%scat > \"%s\" <<'PNS_EOF_%s'\n%s\nPNS_EOF_%s\n", indent, sp, id, strings.TrimSuffix(n.Code, "\n"), id)
					interp := n.Interpreter
					if interp == "" {
						if c, ok := interpreters[n.Lang]; ok {
							interp = c[0]
						}
					}
					argv = []string{shq(interp), `"` + sp + `"`}
				default:
					argv = []string{bashWord(n.Program, nil, tmp)}
				}
				if n.Body != "pipeline" {
					for _, a := range n.Args {
						argv = append(argv, itemWord(a, itemFiles, tmp))
					}
					if n.Conda != "" {
						argv = append([]string{"dp_env_run", bashWord(n.Conda, nil, tmp)}, argv...)
					}
				}
				codes := n.OkCodes
				if len(codes) == 0 {
					codes = []int{0}
				}
				var cs []string
				for _, c := range codes {
					cs = append(cs, fmt.Sprint(c))
				}
				stdin := `"` + tmp + `/item"`
				if n.Input == "none" || n.Input == "file" {
					stdin = "/dev/null"
				}
				out := `>> "` + outF + `"`
				if n.Output == "file" {
					out = "> /dev/null"
				}
				w("%sIDX=0\n", indent)
				w("%swhile IFS= read -r -d '' ITEM; do\n", indent)
				w("%s  IDX=$((IDX+1)); FILE=\"\"\n", indent)
				if n.Split == "files" {
					w("%s  FILE=\"$ITEM\"; cp -- \"$ITEM\" \"%s/item\"\n", indent, tmp)
				} else {
					w("%s  printf '%%s\\n' \"$ITEM\" > \"%s/item\"\n", indent, tmp)
				}
				w("%s  %s < %s %s 2>> \"%s\"\n", indent, strings.Join(argv, " "), stdin, out, errF)
				w("%s  rc=$?; case $rc in %s) ;; *) cat \"%s\" >&2; fail %s ;; esac\n", indent, strings.Join(cs, "|"), errF, shq(n.ID))
				if n.Output == "file" {
					w("%s  cat \"%s/itemout\" >> \"%s\"\n", indent, tmp, outF)
				}
				w("%sdone < <(%s)\n", indent, feed)
				w("%sRC_%s=0; %s=1; %s=1\n", indent, id, portVar(n.ID, "out"), portVar(n.ID, "err"))
				files[n.ID+".out"] = outF
				files[n.ID+".err"] = errF

			case TypeOutput:
				dest := bashWord(n.Path, nil, tmp)
				w("%smkdir -p \"$(dirname -- %s)\" && cp -- \"%s\" %s || fail %s\n", indent, dest, inFiles["in"], dest, shq(n.ID))
				w(i18n.T("exp.written"), indent, dest)
			}
		}
		if len(conds) > 0 {
			w("fi\n")
		}
		w("\n")
		blocks = append(blocks, nodeBlock{node: n, code: b.String()[blkStart:]})
	}
	// Senza nodi Output, come "pipenode run": l'output dei nodi finali va su stdout.
	hasOutput := false
	used := map[string]bool{}
	for _, n := range order {
		if n.Type == TypeOutput {
			hasOutput = true
		}
	}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		used[fn] = true
	}
	if !hasOutput {
		var sinks []string
		for _, n := range order {
			if !used[n.ID] {
				sinks = append(sinks, n.ID)
			}
		}
		sort.Strings(sinks)
		w("%s", i18n.T("exp.final_outputs"))
		for _, id := range sinks {
			n := p.NodeByID(id)
			first := true
			for _, port := range []string{"out", "true", "false"} {
				f, ok := files[id+"."+port]
				if !ok || !contains(n.OutPorts(), port) {
					continue
				}
				kw := "elif"
				if first {
					kw = "if"
				}
				w("%s [ \"$%s\" = 1 ]; then cat \"%s\"\n", kw, portVar(id, port), f)
				first = false
			}
			if !first {
				w("fi\n")
			}
		}
	}
	w("exit 0\n")
	return b.String(), blocks, nil
}

// globWord traduce un pattern di file in una parola bash che espande il glob.
func globWord(pat string) string {
	var sb strings.Builder
	for _, part := range placeholderSplit(pat) {
		if part.ph != "" {
			sb.WriteString(part.ph)
			continue
		}
		// I caratteri del glob restano fuori dagli apici.
		lit := part.lit
		var cur strings.Builder
		flush := func() {
			if cur.Len() > 0 {
				sb.WriteString(shq(cur.String()))
				cur.Reset()
			}
		}
		for _, c := range lit {
			if c == '*' || c == '?' || c == '[' || c == ']' {
				flush()
				sb.WriteRune(c)
			} else {
				cur.WriteRune(c)
			}
		}
		flush()
	}
	return sb.String()
}

type wordPart struct{ lit, ph string }

func placeholderSplit(s string) []wordPart {
	var out []wordPart
	last := 0
	for _, m := range placeholderRe.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > last {
			out = append(out, wordPart{lit: s[last:m[0]]})
		}
		name := s[m[2]:m[3]]
		switch {
		case strings.HasPrefix(name, "var:"):
			out = append(out, wordPart{ph: `"${` + bashVar(name[4:]) + `}"`})
		case name == "dir":
			out = append(out, wordPart{ph: `"${DIR}"`})
		default:
			out = append(out, wordPart{lit: s[m[0]:m[1]]})
		}
		last = m[1]
	}
	if last < len(s) {
		out = append(out, wordPart{lit: s[last:]})
	}
	return out
}

var itemRe = regexp.MustCompile(`\{(item|index|file)\}`)

// itemWord è come bashWord, ma conosce anche {item}, {index} e {file}.
func itemWord(s string, files map[string]string, tmp string) string {
	if !itemRe.MatchString(s) {
		return bashWord(s, files, tmp)
	}
	var sb strings.Builder
	last := 0
	for _, m := range itemRe.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > last {
			sb.WriteString(bashWord(s[last:m[0]], files, tmp))
		}
		sb.WriteString(`"` + files[s[m[2]:m[3]]] + `"`)
		last = m[1]
	}
	if last < len(s) {
		sb.WriteString(bashWord(s[last:], files, tmp))
	}
	return sb.String()
}

func exportFrozen(w func(string, ...interface{}), p *Pipeline, n *Node, indent string, files map[string]string) {
	id := sanitize(n.ID)
	rel := n.FrozenFile
	if rel == "" {
		rel = filepath.ToSlash(FrozenPath(n.ID))
	}
	stem := strings.TrimSuffix(rel, filepath.Ext(rel))
	var meta FrozenMeta
	if b, err := os.ReadFile(filepath.Join(p.Dir, filepath.FromSlash(stem)+".json")); err == nil {
		json.Unmarshal(b, &meta)
	}
	if len(meta.Ports) == 0 {
		meta.Ports = []string{"out"}
	}
	sort.Strings(meta.Ports)
	w(i18n.T("exp.frozen_note"), indent)
	for _, port := range meta.Ports {
		src := rel
		if port != "out" {
			src = stem + "." + port
		}
		f := "$T/" + id + "." + port
		w("%scp -- \"$DIR/%s\" \"%s\" || fail %s\n", indent, src, f, shq(n.ID))
		w("%s%s=1\n", indent, portVar(n.ID, port))
		files[n.ID+"."+port] = f
	}
	w("%sRC_%s=%d\n", indent, id, meta.Code)
}

// sshEnvWords restituisce env, PNS_CPUS e le variabili del nodo, per il lato remoto.
func sshEnvWords(n *Node, files map[string]string, tmp string) []string {
	words := append([]string{"env"}, cpusEnv(maxInt(n.CPUs, 1))...)
	keys := make([]string, 0, len(n.Env))
	for k := range n.Env {
		if envName.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		words = append(words, shq(k+"=")+bashWord(n.Env[k], files, tmp))
	}
	return words
}

func remoteInterpName(n *Node) string {
	interp := n.Interpreter
	if interp == "" {
		interp = "python3"
		if n.Lang != "python" {
			if c, ok := interpreters[n.Lang]; ok {
				interp = c[0]
			}
		}
	}
	return interp
}

// sshWords prepara il comando remoto (espanso e quotato localmente con printf %q).
func sshWords(w func(string, ...interface{}), n *Node, indent, id, tmp string) []string {
	var args []string
	for _, a := range n.Args {
		args = append(args, bashWord(a, nil, tmp))
	}
	env := strings.Join(sshEnvWords(n, nil, tmp), " ")
	rv := "R_" + id
	if n.Type == TypeScript {
		b64 := base64.StdEncoding.EncodeToString([]byte(n.Code))
		prefix := fmt.Sprintf(`t=$(mktemp) && printf %%s %s | base64 -d > "$t" && `, shq(b64))
		run := shq(remoteInterpName(n)) + ` "$t"`
		suffix := `; rc=$?; rm -f "$t"; exit $rc`
		a := ""
		if len(args) > 0 {
			a = "; printf ' %q' " + strings.Join(args, " ")
		}
		w("%s%s=$(printf '%%s' %s; printf '%%q ' %s; printf '%%s' %s%s; printf '%%s' %s)\n", indent, rv, shq(prefix), env, shq(run), a, shq(suffix))
	} else {
		w("%s%s=$(printf '%%q ' %s %s %s)\n", indent, rv, env, bashWord(n.Program, nil, tmp), strings.Join(args, " "))
	}
	var argv []string
	for _, a := range SSHArgs(n) {
		argv = append(argv, shq(a))
	}
	return append(argv, bashWord(n.Host, nil, tmp), "--", `"$`+rv+`"`)
}

// sshFilesExport scrive un nodo SSH con file: archivio tar in andata e ritorno,
// come nel motore. Imposta RC_<id>, lo stdout in outF e {out} in fileOut.
func sshFilesExport(w func(string, ...interface{}), n *Node, indent, id, tmp string, inFiles map[string]string, outF, errF, fileOut string) {
	dv := "D_" + id
	x, back := tmp+"/x", tmp+"/r"
	w("%s%s=/tmp/pipenode-$$-$RANDOM$RANDOM\n", indent, dv)
	w("%srm -rf \"%s\" \"%s\"; mkdir -p \"%s\" \"%s\"\n", indent, x, back, x, back)
	rdir := `$` + dv
	files := map[string]string{"out": rdir + "/out"}
	useStdin := n.Input != "none" && n.Input != "file"
	if useStdin {
		w("%scp -- \"%s\" \"%s/stdin\"\n", indent, inFiles["in"], x)
	}
	ports := make([]string, 0, len(inFiles))
	for port := range inFiles {
		ports = append(ports, port)
	}
	sort.Strings(ports)
	for _, port := range ports {
		files[port] = rdir + "/" + port
		used := port == "in" && n.Input == "file"
		for _, a := range append(append([]string{}, n.Args...), envValues(n)...) {
			used = used || strings.Contains(a, "{"+port+"}")
		}
		if used {
			w("%scp -- \"%s\" \"%s/%s\"\n", indent, inFiles[port], x, port)
		}
	}
	var words []string
	words = append(words, sshEnvWords(n, files, rdir)...)
	if n.Type == TypeScript {
		name := "script" + scriptExt[n.Lang]
		w("%scat > \"%s/%s\" <<'PNS_EOF_%s'\n%s\nPNS_EOF_%s\n", indent, x, name, id, strings.TrimSuffix(n.Code, "\n"), id)
		words = append(words, shq(remoteInterpName(n)), `"`+rdir+"/"+name+`"`)
	} else {
		words = append(words, bashWord(n.Program, nil, rdir))
	}
	for _, a := range n.Args {
		words = append(words, bashWord(a, files, rdir))
	}
	rv := "R_" + id
	w("%s%s=$(printf '%%q ' %s)\n", indent, rv, strings.Join(words, " "))
	// Lo script remoto è quello del motore, con cartella e comando inseriti qui.
	const dirMark, cmdMark = "\x00DIR\x00", "\x00CMD\x00"
	script := sshFilesScript(dirMark, cmdMark, useStdin)
	script = strings.Replace(script, shq(dirMark), `"`+dirMark+`"`, 1)
	parts := strings.SplitN(script, dirMark, 2)
	rest := strings.SplitN(parts[1], cmdMark, 2)
	sv := "S_" + id
	w("%s%s=%s\"$%s\"%s\"$%s\"%s\n", indent, sv, shq(parts[0]), dv, shq(rest[0]), rv, shq(rest[1]))
	w("%s%s=$(printf '%%s' \"$%s\" | base64 | tr -d '\\n')\n", indent, "B_"+id, sv)
	var ssh []string
	for _, a := range SSHArgs(n) {
		ssh = append(ssh, shq(a))
	}
	w("%s( cd \"%s\" && tar -cf - . ) | %s %s -- \"sh -c \\\"\\$(echo $B_%s | base64 -d)\\\"\" > \"%s.tar\" 2> \"%s\"\n",
		indent, x, strings.Join(ssh, " "), bashWord(n.Host, nil, tmp), id, back, errF)
	w("%sRC_%s=255\n", indent, id)
	w("%sif tar -xf \"%s.tar\" -C \"%s\" 2>/dev/null && [ -f \"%s/rc\" ]; then\n", indent, back, back, back)
	w("%s  RC_%s=$(cat \"%s/rc\"); mv -f \"%s/stdout\" \"%s\"\n", indent, id, back, back, outF)
	w("%s  [ -f \"%s/out\" ] && mv -f \"%s/out\" \"%s\"\n", indent, back, back, fileOut)
	w("%selse\n%s  : > \"%s\"\n%sfi\n", indent, indent, outF, indent)
}

func envValues(n *Node) []string {
	var v []string
	for _, s := range n.Env {
		v = append(v, s)
	}
	return v
}

// containerWords prepara podman/docker run con la cartella del nodo in /pd.
func containerWords(w func(string, ...interface{}), n *Node, indent, id, tmp string, cmap map[string]string) []string {
	rt := n.Runtime
	if rt == "" {
		rt = "podman"
	}
	argv := []string{shq(rt), "run", "--rm", "-i"}
	if !n.ContainerNet {
		argv = append(argv, "--network=none")
	}
	argv = append(argv, "-v", `"`+tmp+`:/pd:z"`, "-v", `"$DIR:/work:ro,z"`, "-w", "/work")
	argv = append(argv, bashWord(n.Container, nil, tmp))
	if n.Type == TypeScript {
		name := "script" + scriptExt[n.Lang]
		w("%scat > \"%s/%s\" <<'PNS_EOF_%s'\n%s\nPNS_EOF_%s\n", indent, tmp, name, id, strings.TrimSuffix(n.Code, "\n"), id)
		interp, _ := remoteInterp(n)
		argv = append(argv, shq(interp), "/pd/"+name)
	} else {
		argv = append(argv, containerWord(n.Program, cmap))
	}
	for _, a := range n.Args {
		argv = append(argv, containerWord(a, cmap))
	}
	return argv
}

// containerWord sostituisce i segnaposto con i percorsi visti dal container.
func containerWord(s string, cmap map[string]string) string {
	for k, v := range cmap {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return bashWord(s, nil, "")
}

// exportSource scrive la lettura di un Input da comando o da stream, con i
// limiti di righe, byte e secondi (timeout, head).
func exportSource(w func(string, ...interface{}), n *Node, indent, id, tmp, f string) {
	var first string
	if n.Source == SourceCommand {
		words := []string{bashWord(n.Program, nil, tmp)}
		for _, a := range n.Args {
			words = append(words, bashWord(a, nil, tmp))
		}
		first = strings.Join(words, " ") + " < /dev/null"
	} else {
		first = "cat -- " + bashWord(n.Path, nil, tmp)
	}
	limited := n.LimitSeconds > 0 || n.LimitLines > 0 || n.LimitBytes > 0
	if n.LimitSeconds > 0 {
		first = fmt.Sprintf("timeout %g %s", n.LimitSeconds, first)
	}
	stages := []string{first}
	if n.LimitLines > 0 {
		stages = append(stages, fmt.Sprintf("head -n %d", n.LimitLines))
	}
	if n.LimitBytes > 0 {
		stages = append(stages, fmt.Sprintf("head -c %d", n.LimitBytes))
	}
	errF := "$T/" + id + ".err"
	w("%s%s 2> \"%s\" > \"%s\"\n", indent, strings.Join(stages, " | "), errF, f)
	w("%sRC_%s=${PIPESTATUS[0]}\n", indent, id)
	codes := n.OkCodes
	if len(codes) == 0 || n.Source == SourceStream {
		codes = []int{0}
	}
	var cs []string
	for _, c := range codes {
		cs = append(cs, fmt.Sprint(c))
	}
	if limited {
		// fermato dal tempo (124) o dalla chiusura della pipe (141): fine normale
		cs = append(cs, "124", "141")
	}
	w("%scase $RC_%s in %s) RC_%s=0 ;; *) cat \"%s\" >&2; fail %s ;; esac\n", indent, id, strings.Join(cs, "|"), id, errF, shq(n.ID))
}

// condaBashFunc crea (alla prima esecuzione) e usa l'ambiente conda di un nodo,
// con le stesse regole di PipeNode Studio: lockfile della piattaforma se c'è, cartella
// che dipende dal contenuto del file, quindi ambienti condivisi con PipeNode Studio.
// exportSubRef: negli export un modulo o un file con vincolo di versione
// diventa il percorso della versione scelta ora, così lo script resta lo stesso
// anche se la libreria cambia.
func exportSubRef(ref, dir string) string {
	r := ParseSubRef(ref)
	if strings.Contains(ref, "{") || (!r.Module && r.Constraint == "") {
		return ref
	}
	if path, err := ResolveSub(ref, dir); err == nil {
		return path
	}
	return ref
}

const condaBashFunc = `dp_env_run() { # ambiente conda del nodo: dp_env_run file.yml comando...
  local env=$1; shift
  local mm=${PNS_CONDA:-$(command -v micromamba || command -v mamba || command -v conda)}
  [ -n "$mm" ] || { echo "micromamba, mamba o conda non trovato" >&2; return 127; }
  local plat; case "$(uname -s)-$(uname -m)" in
    Linux-x86_64) plat=linux-64;; Linux-aarch64|Linux-arm64) plat=linux-aarch64;;
    Darwin-arm64) plat=osx-arm64;; Darwin-x86_64) plat=osx-64;; *) plat=unknown;; esac
  local spec=$env lock="${env%.*}.$plat.lock"
  [ -f "$lock" ] && spec=$lock
  local cache=${XDG_CACHE_HOME:-$HOME/.cache}/pipenode
  [ -d "$cache" ] || [ ! -d "${XDG_CACHE_HOME:-$HOME/.cache}/datapipe" ] || cache=${XDG_CACHE_HOME:-$HOME/.cache}/datapipe
  local root=${PNS_CONDA_DIR:-$cache/conda}
  local prefix=$root/$( (sha256sum "$spec" 2>/dev/null || shasum -a 256 "$spec") | cut -c1-16)
  if [ ! -e "$prefix/.pipenode-ready" ] && [ ! -e "$prefix/.datapipe-ready" ]; then
    mkdir -p "$root"
    case "$(basename "$mm")" in
      micromamba*) "$mm" create -y -q -p "$prefix" -f "$spec" >&2 ;;
      *) if [ "$spec" = "$lock" ]; then "$mm" create -y -q -p "$prefix" --file "$spec" >&2
         else "$mm" env create -q -p "$prefix" -f "$spec" >&2; fi ;;
    esac || return 1
    echo "$spec" > "$prefix/.pipenode-ready"
  fi
  case "$(basename "$mm")" in
    micromamba*) "$mm" run -p "$prefix" "$@" ;;
    *) "$mm" run --no-capture-output -p "$prefix" "$@" ;;
  esac
}

`
