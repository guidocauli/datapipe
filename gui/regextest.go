//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Tester delle espressioni regolari: l'espressione si prova su un campione
// (di solito i dati che arrivano al nodo) e le corrispondenze si vedono
// evidenziate riga per riga, con i gruppi della prima corrispondenza.
// Dialetti: RE2 (Go: condizioni), ERE POSIX (porte logiche, awk) e grep
// (-E, -P, BRE), quest'ultimo provato con il grep del sistema.
package gui

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/i18n"
)

const (
	flavorRE2   = "re2"
	flavorPOSIX = "posix"
	flavorGrepE = "grep-E"
	flavorGrepP = "grep-P"
	flavorGrepG = "grep-G"
)

func flavorOpts() []opt {
	return []opt{
		{flavorRE2, i18n.T("gui.regex.flavor_re2")},
		{flavorPOSIX, i18n.T("gui.regex.flavor_posix")},
		{flavorGrepE, "grep -E"},
		{flavorGrepP, "grep -P"},
		{flavorGrepG, i18n.T("gui.regex.flavor_bre")},
	}
}

type regexTest struct {
	pattern    string
	flavor     string
	ignoreCase bool
	sample     string
	apply      func(pattern string, ignoreCase bool) // nil: solo prova
}

// regexMatch è una corrispondenza: posizione in byte nel testo.
type regexMatch struct{ start, end int }

type regexResult struct {
	matches []regexMatch
	groups  []string
	err     error
}

const maxSample = 64 << 10

// testRegex trova le corrispondenze riga per riga.
func testRegex(ctx context.Context, flavor, pat string, ic bool, text string) regexResult {
	if pat == "" {
		return regexResult{}
	}
	switch flavor {
	case flavorGrepE, flavorGrepP, flavorGrepG:
		return grepMatches(ctx, flavor, pat, ic, text)
	}
	var re *regexp.Regexp
	var err error
	if flavor == flavorPOSIX {
		// come le porte logiche: la riga va in minuscolo, l'espressione no
		re, err = regexp.CompilePOSIX(pat)
	} else {
		if ic {
			pat = "(?i)" + pat
		}
		re, err = regexp.Compile(pat)
	}
	if err != nil {
		return regexResult{err: err}
	}
	var res regexResult
	off := 0
	for _, line := range strings.SplitAfter(text, "\n") {
		l := strings.TrimSuffix(line, "\n")
		subject := l
		if flavor == flavorPOSIX && ic {
			subject = strings.ToLower(l) // come le porte logiche: la riga in minuscolo
		}
		for _, m := range re.FindAllStringSubmatchIndex(subject, -1) {
			if m[1] == m[0] && len(res.matches) > 0 && res.matches[len(res.matches)-1].end == off+m[0] {
				continue
			}
			res.matches = append(res.matches, regexMatch{off + m[0], off + m[1]})
			if res.groups == nil && len(m) > 2 {
				for g := 2; g+1 < len(m); g += 2 {
					if m[g] < 0 {
						res.groups = append(res.groups, "")
					} else {
						res.groups = append(res.groups, subject[m[g]:m[g+1]])
					}
				}
			}
		}
		off += len(line)
	}
	return res
}

// grepMatches usa il grep del sistema: -o -b dà la posizione di ogni corrispondenza.
func grepMatches(ctx context.Context, flavor, pat string, ic bool, text string) regexResult {
	prog, err := exec.LookPath("grep")
	if err != nil {
		return regexResult{err: fmt.Errorf("%s", i18n.T("gui.regex.no_grep"))}
	}
	args := []string{"-o", "-b", "-" + strings.TrimPrefix(flavor, "grep-")}
	if ic {
		args = append(args, "-i")
	}
	args = append(args, "-e", pat)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Stdin = strings.NewReader(text)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		return regexResult{} // nessuna corrispondenza
	}
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return regexResult{err: fmt.Errorf("%s", msg)}
	}
	var res regexResult
	for _, l := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		o, m, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		start, err := strconv.Atoi(o)
		if err != nil || start+len(m) > len(text) {
			continue
		}
		res.matches = append(res.matches, regexMatch{start, start + len(m)})
	}
	return res
}

// highlight costruisce i segmenti del campione con le corrispondenze in evidenza.
func highlight(text string, ms []regexMatch) []widget.RichTextSegment {
	var segs []widget.RichTextSegment
	plain := func(s string) {
		if s != "" {
			segs = append(segs, &widget.TextSegment{Text: s, Style: widget.RichTextStyle{Inline: true, TextStyle: fyne.TextStyle{Monospace: true}}})
		}
	}
	last := 0
	for _, m := range ms {
		if m.start < last || m.end > len(text) {
			continue
		}
		plain(text[last:m.start])
		hit := text[m.start:m.end]
		if hit == "" {
			hit = "‸"
		}
		segs = append(segs, &widget.TextSegment{Text: hit, Style: widget.RichTextStyle{Inline: true,
			ColorName: theme.ColorNamePrimary, TextStyle: fyne.TextStyle{Monospace: true, Bold: true, Underline: true}}})
		last = m.end
	}
	plain(text[last:])
	// I segmenti vanno a capo solo sui \n del testo.
	var out []widget.RichTextSegment
	for _, s := range segs {
		ts := s.(*widget.TextSegment)
		parts := strings.Split(ts.Text, "\n")
		for i, p := range parts {
			if p != "" {
				c := *ts
				c.Text = p
				out = append(out, &c)
			}
			if i < len(parts)-1 {
				out = append(out, &widget.TextSegment{Text: "", Style: widget.RichTextStyleParagraph})
			}
		}
	}
	return out
}

// regexTester apre la finestra del tester.
func (a *App) regexTester(rt regexTest) {
	if rt.flavor == "" {
		rt.flavor = flavorRE2
	}
	if strings.TrimSpace(rt.sample) == "" {
		rt.sample = i18n.T("gui.regex.sample_default")
	}
	if len(rt.sample) > maxSample {
		rt.sample = rt.sample[:maxSample]
	}
	pat := widget.NewEntry()
	pat.TextStyle = fyne.TextStyle{Monospace: true}
	pat.SetText(rt.pattern)
	pat.SetPlaceHolder("ERROR|FATAL")
	flavor := rt.flavor
	ic := tipCheck(i18n.T("gui.logic.ignore_case"), i18n.T("gui.regex.ic_help"), nil)
	ic.SetChecked(rt.ignoreCase)
	sample := widget.NewMultiLineEntry()
	sample.TextStyle = fyne.TextStyle{Monospace: true}
	sample.Wrapping = fyne.TextWrapOff
	sample.SetText(rt.sample)
	sample.SetMinRowsVisible(7)
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	groups := widget.NewLabel("")
	groups.Wrapping = fyne.TextWrapWord
	groups.Importance = widget.LowImportance
	view := widget.NewRichText()
	view.Wrapping = fyne.TextWrapOff
	flavorHelp := widget.NewLabel("")
	flavorHelp.Wrapping = fyne.TextWrapWord
	flavorHelp.Importance = widget.LowImportance

	var gen int
	update := func() {
		gen++
		my := gen
		p, f, i, txt := pat.Text, flavor, ic.Checked, sample.Text
		flavorHelp.SetText(i18n.T("gui.regex.help." + strings.ReplaceAll(f, "-", "_")))
		go func() {
			res := testRegex(context.Background(), f, p, i, txt)
			fyne.Do(func() {
				if my != gen {
					return // arrivato tardi: c'è già una prova più recente
				}
				view.Segments = highlight(txt, res.matches)
				view.Refresh()
				switch {
				case res.err != nil:
					status.Importance = widget.DangerImportance
					status.SetText(i18n.T("gui.regex.error", res.err.Error()))
				case p == "":
					status.Importance = widget.LowImportance
					status.SetText(i18n.T("gui.regex.empty"))
				default:
					lines := map[int]bool{}
					for _, m := range res.matches {
						lines[strings.Count(txt[:m.start], "\n")] = true
					}
					total := strings.Count(strings.TrimSuffix(txt, "\n"), "\n") + 1
					status.Importance = widget.SuccessImportance
					if len(res.matches) == 0 {
						status.Importance = widget.WarningImportance
					}
					status.SetText(i18n.T("gui.regex.count", len(res.matches), len(lines), total))
				}
				status.Refresh()
				if len(res.groups) > 0 {
					var parts []string
					for i, g := range res.groups {
						parts = append(parts, fmt.Sprintf("$%d = %q", i+1, g))
					}
					groups.SetText(i18n.T("gui.regex.groups") + strings.Join(parts, "   "))
				} else {
					groups.SetText("")
				}
			})
		}()
	}
	var timer *time.Timer
	debounce := func(string) {
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(150*time.Millisecond, func() { fyne.Do(update) })
	}
	pat.OnChanged = debounce
	sample.OnChanged = debounce
	ic.OnChanged = func(bool) { update() }
	flavorSel := choice(flavorOpts(), flavor, func(v string) { flavor = v; update() })

	top := container.NewVBox(
		field(i18n.T("gui.regex.pattern"), pat, ""),
		container.NewBorder(nil, nil, widget.NewLabel(i18n.T("gui.regex.flavor")), ic, flavorSel),
		flavorHelp,
		field(i18n.T("gui.regex.sample"), sample, i18n.T("gui.regex.sample_help")),
		status, groups,
		fieldLabel(i18n.T("gui.regex.result")),
	)
	content := container.NewBorder(top, nil, nil, nil, container.NewScroll(view))
	var d dialog.Dialog
	if rt.apply != nil {
		d = dialog.NewCustomConfirm(i18n.T("gui.regex.title"), i18n.T("gui.regex.apply"), i18n.T("common.cancel"), content, func(ok bool) {
			if ok {
				rt.apply(pat.Text, ic.Checked)
			}
		}, a.win)
	} else {
		d = dialog.NewCustom(i18n.T("gui.regex.title"), i18n.T("common.close"), content, a.win)
	}
	d.Resize(fyne.NewSize(820, 640))
	d.Show()
	update()
}
