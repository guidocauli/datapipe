//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Ispettore e wizard del nodo Ripeti; campi dei tentativi ripetuti.
package gui

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func checkOf(n *engine.Node) string {
	if n.Check == engine.CheckBefore {
		return engine.CheckBefore
	}
	return engine.CheckAfter
}

func repeatTestOf(n *engine.Node) string {
	if n.Test == "" {
		return "regex"
	}
	return n.Test
}

func repeatTestOpts() []opt {
	return []opt{{engine.TestConverged, i18n.T("gui.repeat.converged")}, {"regex", i18n.T("gui.cond.regex")},
		{"lines", i18n.T("gui.cond.lines")}, {"empty", i18n.T("gui.cond.empty")}, {"exitcode", i18n.T("gui.repeat.exitcode")},
		{"command", i18n.T("gui.cond.command")}}
}

func checkOpts() []opt {
	return []opt{{engine.CheckAfter, i18n.T("gui.repeat.after")}, {engine.CheckBefore, i18n.T("gui.repeat.before")}}
}

// repeatBody: corpo del nodo (come per Per ogni).
func (a *App) repeatBody(box *fyne.Container, n *engine.Node) {
	box.Add(field(i18n.T("gui.foreach.body"), choice([]opt{{"command", i18n.T("gui.foreach.body_command")}, {"script", "script"}, {"pipeline", i18n.T("gui.foreach.body_sub")}}, bodyOf(n),
		func(v string) { n.Body = v; a.pruneEdges(); a.renderInspector(); a.onEdit(true) }), i18n.T("gui.repeat.body_help")))
	switch bodyOf(n) {
	case "script":
		box.Add(field(i18n.T("gui.field.language"), choice(langOpts(), n.Lang, func(v string) { n.Lang = v; a.renderInspector(); a.onEdit(true) }), ""))
		if n.Lang == "custom" || n.Interpreter != "" {
			box.Add(field(i18n.T("gui.field.interpreter"), entry(n.Interpreter, i18n.T("gui.field.interpreter_ph"), true, func(s string) { n.Interpreter = s; a.onEdit(true) }), ""))
		}
		box.Add(field(i18n.T("gui.field.code"), codeEntry(n.Code, 10, func(s string) { n.Code = s; a.onEdit(true) }), i18n.T("gui.repeat.code_help")))
		box.Add(field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.repeat.args_help")))
	case "pipeline":
		a.subFields(box, n)
		box.Add(field(i18n.T("gui.sub.output_node"), entry(n.OutputNode, i18n.T("gui.sub.output_node_ph"), true, func(s string) { n.OutputNode = s; a.onEdit(true) }), ""))
	default:
		box.Add(field(i18n.T("gui.field.program"), a.programEntry(n, "sed"), ""))
		box.Add(field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.repeat.args_help")))
	}
}

// repeatCondition: condizione, verifica, limite dei giri.
func (a *App) repeatCondition(box *fyne.Container, n *engine.Node, header bool, onEdit func()) {
	if header {
		box.Add(fieldLabel(i18n.T("gui.repeat.section")))
	}
	box.Add(field(i18n.T("gui.repeat.check"), choice(checkOpts(), checkOf(n), func(v string) {
		n.Check = v
		if v == engine.CheckAfter {
			n.Check = ""
		}
		onEdit()
	}), i18n.T("gui.repeat.check_help")))
	box.Add(field(i18n.T("gui.repeat.test"), choice(repeatTestOpts(), repeatTestOf(n), func(v string) { n.Test = v; onEdit() }), i18n.T("gui.repeat.test_help")))
	switch repeatTestOf(n) {
	case "regex":
		box.Add(field(i18n.T("gui.cond.expression"), entry(n.Pattern, "ERROR|FATAL", true, func(s string) { n.Pattern = s; a.onEdit(true) }), i18n.T("gui.cond.regex_help")))
	case "exitcode", "lines":
		box.Add(row(
			field(i18n.T("gui.cond.operator"), choice([]opt{{"=", "="}, {"!=", "≠"}, {"<", "<"}, {"<=", "≤"}, {">", ">"}, {">=", "≥"}}, n.Op, func(v string) { n.Op = v; a.onEdit(true) }), ""),
			field(i18n.T("gui.cond.value"), entry(n.Value, i18n.T("gui.cond.value_ph"), true, func(s string) { n.Value = s; a.onEdit(true) }), "")))
	case "command":
		box.Add(field(i18n.T("gui.field.program"), entry(n.TestProgram, "grep", true, func(s string) { n.TestProgram = s; a.onEdit(true) }), ""))
		box.Add(field(i18n.T("gui.field.args"), entry(engine.JoinArgs(n.TestArgs), "-q DONE", true, func(s string) { n.TestArgs = engine.SplitArgs(s); a.onEdit(true) }),
			i18n.T("gui.repeat.command_help")))
	}
	neg := tipCheck(i18n.T("gui.repeat.negate"), i18n.T("gui.repeat.negate_help"), nil)
	neg.SetChecked(n.Negate)
	neg.OnChanged = func(on bool) { n.Negate = on; onEdit() }
	maxFail := tipCheck(i18n.T("gui.repeat.max_fail"), i18n.T("gui.repeat.max_fail_help"), nil)
	maxFail.SetChecked(n.MaxFail)
	maxFail.OnChanged = func(on bool) { n.MaxFail = on; a.onEdit(true) }
	box.Add(neg)
	box.Add(row(
		field(i18n.T("gui.repeat.max_iter"), numEntry(float64(n.MaxIter), strconv.Itoa(engine.DefaultMaxIter), func(v float64, _ bool) {
			n.MaxIter = clampInt(int(v), 0, engine.MaxIterLimit)
			a.onEdit(true)
		}), i18n.T("gui.repeat.max_iter_help", engine.PreviewIters)),
		container.NewVBox(fieldLabel(" "), maxFail)))
	box.Add(help(engine.RepeatSummary(n)))
}

func (a *App) repeatInspector(box *fyne.Container, n *engine.Node) {
	a.repeatBody(box, n)
	a.repeatCondition(box, n, true, func() { a.renderInspector(); a.onEdit(true) })
	if bodyOf(n) != "pipeline" {
		a.condaFields(box, n)
		a.coreFields(box, n, false)
		for _, o := range a.ioFieldsOpt(n, true) {
			box.Add(o)
		}
	}
}

// retryFields: tentativi ripetuti (Comando, Script, Per ogni, Ripeti).
func (a *App) retryFields(box *fyne.Container, n *engine.Node) {
	if !n.CanRetry() {
		return
	}
	box.Add(fieldLabel(i18n.T("gui.retry.section")))
	codes := make([]string, len(n.RetryCodes))
	for i, c := range n.RetryCodes {
		codes[i] = strconv.Itoa(c)
	}
	box.Add(row(
		field(i18n.T("gui.retry.retries"), numEntry(float64(n.Retries), "0", func(v float64, _ bool) {
			n.Retries = clampInt(int(v), 0, engine.MaxRetries)
			a.onEdit(false)
		}), i18n.T("gui.retry.retries_help", engine.MaxRetries)),
		field(i18n.T("gui.retry.codes"), entry(strings.Join(codes, ", "), i18n.T("gui.retry.codes_ph"), false, func(s string) {
			var cs []int
			for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
				if v, err := strconv.Atoi(f); err == nil {
					cs = append(cs, v)
				}
			}
			n.RetryCodes = cs
			a.onEdit(false)
		}), i18n.T("gui.retry.codes_help")),
		field(i18n.T("gui.retry.factor"), numEntry(n.RetryFactor, "1", func(v float64, _ bool) {
			if v < 0 || v > 100 {
				v = 0
			}
			n.RetryFactor = v
			a.onEdit(false)
		}), i18n.T("gui.retry.factor_help"))))
}

func (a *App) wizRepeat(n *engine.Node) []wizStep {
	return []wizStep{
		{title: i18n.T("gui.foreach.body"), build: func(rebuild func()) []fyne.CanvasObject {
			out := []fyne.CanvasObject{choice([]opt{{"command", i18n.T("gui.foreach.body_command")}, {"script", "script"}, {"pipeline", i18n.T("gui.foreach.body_sub")}}, bodyOf(n),
				func(v string) { n.Body = v; rebuild() }), help(i18n.T("gui.repeat.body_help"))}
			switch bodyOf(n) {
			case "script":
				out = append(out, choice(langOpts(), n.Lang, func(v string) { n.Lang = v }),
					field(i18n.T("gui.field.code"), codeEntry(n.Code, 8, func(s string) { n.Code = s }), i18n.T("gui.repeat.code_help")))
			case "pipeline":
				out = append(out, a.pipelineField(n))
			default:
				out = append(out, field(i18n.T("gui.field.program"), a.programEntry(n, "sed"), ""),
					field(i18n.T("gui.field.args"), a.argsEntry(n), i18n.T("gui.repeat.args_help")))
			}
			return out
		}},
		{title: i18n.T("gui.repeat.section"), build: func(rebuild func()) []fyne.CanvasObject {
			box := container.NewVBox()
			a.repeatCondition(box, n, false, rebuild)
			return []fyne.CanvasObject{box}
		}},
	}
}

// repeatSummaryShort è il riassunto del nodo nel canvas.
func repeatSummaryShort(n *engine.Node) string {
	body := strings.TrimSpace(n.Program + " " + engine.JoinArgs(n.Args))
	switch n.Body {
	case "script":
		body = n.Lang + i18n.T("gui.node.script_suffix")
	case "pipeline":
		body = n.Pipeline
	}
	return "↻ " + body
}
