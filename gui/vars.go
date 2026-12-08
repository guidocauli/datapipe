//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Pannello variabili: valori, cursori, limiti.
package gui

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/pipenode-studio/engine"
)

var varName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func fptr(v float64) *float64 { return &v }

func (a *App) renderVars() {
	a.varsBox.RemoveAll()
	if len(a.p.Vars) == 0 {
		l := widget.NewLabel(i18n.T("gui.vars.none"))
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.LowImportance
		a.varsBox.Add(l)
		a.refreshLeft()
		return
	}
	for i := range a.p.Vars {
		a.varsBox.Add(a.varCard(i))
	}
	a.refreshLeft()
}

func (a *App) refreshLeft() {
	a.varsBox.Refresh()
	if a.leftBox != nil {
		a.leftBox.Refresh()
	}
}

func (a *App) varCard(i int) fyne.CanvasObject {
	v := &a.p.Vars[i]
	name := styledText("{var:"+v.Name+"}", 12, colAccent, fyne.TextStyle{Monospace: true})
	del := tipButton("×", i18n.T("gui.tip.del_var"), func() {
		a.p.Vars = append(a.p.Vars[:i], a.p.Vars[i+1:]...)
		a.renderVars()
		a.afterGraphChange()
	})
	del.Importance = widget.LowImportance
	val := widget.NewEntry()
	val.TextStyle = fyne.TextStyle{Monospace: true}
	val.SetText(v.Value)
	if v.Secret {
		val = widget.NewPasswordEntry()
		val.SetPlaceHolder(i18n.T("gui.vars.secret_ph"))
	}
	sweep := tipButton(i18n.T("gui.vars.sweep"), i18n.T("gui.tip.sweep"), func() { a.sweepDialog(v) })
	sweep.Importance = widget.LowImportance
	props := tipButton("⚙", i18n.T("gui.tip.var_props"), func() { a.varProps(v) })
	props.Importance = widget.LowImportance
	head := container.NewBorder(nil, nil, nil, container.NewHBox(props, sweep, del), name)
	items := []fyne.CanvasObject{head}
	if info := varInfo(v); info != "" {
		l := widget.NewLabel(info)
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.LowImportance
		items = append(items, l)
	}
	// valore: casella per bool, scelta per choice, campo di testo negli altri casi
	bad := widget.NewLabel("")
	bad.Importance = widget.DangerImportance
	bad.Wrapping = fyne.TextWrapWord
	showBad := func() {
		if err := v.CheckValue(v.Value); err != nil && !v.Secret {
			bad.SetText(err.Error())
			bad.Show()
		} else {
			bad.Hide()
		}
	}
	switch {
	case !v.Secret && v.Kind() == engine.VarBool:
		on, _ := engine.ParseBool(v.Value)
		chk := widget.NewCheck(i18n.T("gui.vars.true"), func(b bool) {
			v.Value = strconv.FormatBool(b)
			showBad()
			a.markDirty()
			a.graph.Refresh()
			a.scheduleRun(150 * time.Millisecond)
		})
		chk.SetChecked(on)
		if v.Value == "" {
			v.Value = "false"
		}
		items = append(items, chk)
	case !v.Secret && v.Kind() == engine.VarChoice:
		sel := widget.NewSelect(v.Choices, nil)
		sel.SetSelected(v.Value)
		sel.OnChanged = func(c string) {
			v.Value = c
			showBad()
			a.markDirty()
			a.graph.Refresh()
			a.scheduleRun(150 * time.Millisecond)
		}
		items = append(items, sel)
	default:
		items = append(items, val)
	}
	items = append(items, bad, a.secretControls(v, val))
	showBad()
	var slider *widget.Slider
	numeric := v.Kind() == engine.VarString || v.Kind() == engine.VarInt || v.Kind() == engine.VarFloat
	if numeric && v.Min != nil && v.Max != nil && *v.Max > *v.Min {
		slider = widget.NewSlider(*v.Min, *v.Max)
		if v.Step != nil && *v.Step > 0 {
			slider.Step = *v.Step
		} else {
			slider.Step = 1
		}
		if f, err := strconv.ParseFloat(v.Value, 64); err == nil {
			slider.SetValue(f)
		}
		slider.OnChanged = func(f float64) {
			s := strconv.FormatFloat(f, 'f', -1, 64)
			if s == v.Value {
				return
			}
			v.Value = s
			val.OnChanged = nil
			val.SetText(s)
			val.OnChanged = a.varValueChanged(v, nil)
			a.markDirty()
			a.graph.Refresh()
			a.scheduleRun(150 * time.Millisecond)
		}
		items = append(items, slider)
	}
	val.OnChanged = func(t string) { a.varValueChanged(v, slider)(t); showBad() }
	limit := func(p **float64, ph string) *widget.Entry {
		txt := ""
		if *p != nil {
			txt = strconv.FormatFloat(**p, 'f', -1, 64)
		}
		e := widget.NewEntry()
		e.SetText(txt)
		e.SetPlaceHolder(ph)
		e.OnSubmitted = func(s string) { a.setLimit(p, s) }
		e.OnChanged = func(s string) {
			if s == "" {
				*p = nil
			} else if f, err := strconv.ParseFloat(s, 64); err == nil {
				*p = fptr(f)
			}
			a.markDirty()
		}
		return e
	}
	apply := tipButton("↻", i18n.T("gui.tip.apply_limits"), func() { a.renderVars() })
	apply.Importance = widget.LowImportance

	if numeric {
		items = append(items, container.NewBorder(nil, nil, nil, apply,
			container.NewGridWithColumns(3, limit(&v.Min, "min"), limit(&v.Max, "max"), limit(&v.Step, i18n.T("gui.vars.step")))))
	}
	bg := canvas.NewRectangle(colPanel2)
	bg.CornerRadius = 8
	bg.StrokeColor = colBorder
	bg.StrokeWidth = 1
	return container.NewPadded(container.NewStack(bg, container.NewPadded(container.NewVBox(items...))))
}

func (a *App) setLimit(p **float64, s string) {
	if s == "" {
		*p = nil
	} else if f, err := strconv.ParseFloat(s, 64); err == nil {
		*p = fptr(f)
	}
	a.markDirty()
	a.renderVars()
}

func (a *App) varValueChanged(v *engine.Var, slider *widget.Slider) func(string) {
	return func(s string) {
		v.Value = s
		if slider != nil {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				cb := slider.OnChanged
				slider.OnChanged = nil
				slider.SetValue(f)
				slider.OnChanged = cb
			}
		}
		a.markDirty()
		a.graph.Refresh()
		a.scheduleRun(250 * time.Millisecond)
	}
}

func (a *App) addVar() {
	e := widget.NewEntry()
	e.SetPlaceHolder(i18n.T("gui.vars.name_ph"))
	a.tutEntry("var.name", e)
	defer a.dlgOpened("var")
	dialog.ShowForm(i18n.T("gui.vars.new"), i18n.T("common.add"), i18n.T("common.cancel"), []*widget.FormItem{
		widget.NewFormItem(i18n.T("common.name"), e),
	}, func(ok bool) {
		defer a.dlgClosed("var")
		if !ok {
			return
		}
		name := e.Text
		if !varName.MatchString(name) {
			dialog.ShowInformation(i18n.T("gui.vars.bad_name"), i18n.T("gui.vars.bad_name_help"), a.win)
			return
		}
		for _, v := range a.p.Vars {
			if v.Name == name {
				dialog.ShowInformation(i18n.T("gui.vars.dup_title"), fmt.Sprintf(i18n.T("gui.vars.dup"), name), a.win)
				return
			}
		}
		a.p.Vars = append(a.p.Vars, engine.Var{Name: name})
		a.markDirty()
		a.renderVars()
	}, a.win)
}

// varInfo riassume tipo, obbligatorietà e descrizione di un parametro.
func varInfo(v *engine.Var) string {
	var parts []string
	if v.Type != "" && v.Type != engine.VarString {
		parts = append(parts, i18n.T("gui.vars.type."+v.Kind()))
	}
	if v.Required {
		parts = append(parts, i18n.T("gui.vars.required_short"))
	}
	s := strings.Join(parts, " · ")
	if v.Desc != "" {
		if s != "" {
			s += " — "
		}
		s += v.Desc
	}
	return s
}

// varProps modifica tipo, scelte, descrizione e obbligatorietà di un parametro.
func (a *App) varProps(v *engine.Var) {
	labels := make([]string, len(engine.VarTypes))
	for i, t := range engine.VarTypes {
		labels[i] = i18n.T("gui.vars.type." + t)
	}
	typ := widget.NewSelect(labels, nil)
	typ.SetSelectedIndex(indexOf(engine.VarTypes, v.Kind()))
	choices := widget.NewEntry()
	choices.SetText(strings.Join(v.Choices, ", "))
	choices.SetPlaceHolder(i18n.T("gui.vars.choices_ph"))
	desc := widget.NewEntry()
	desc.SetText(v.Desc)
	desc.SetPlaceHolder(i18n.T("gui.vars.desc_ph"))
	req := widget.NewCheck(i18n.T("gui.vars.required"), nil)
	req.SetChecked(v.Required)
	help := widget.NewLabel(i18n.T("gui.vars.props_help"))
	help.Wrapping = fyne.TextWrapWord
	help.Importance = widget.LowImportance
	syncChoices := func() {
		if engine.VarTypes[max(typ.SelectedIndex(), 0)] == engine.VarChoice {
			choices.Enable()
		} else {
			choices.Disable()
		}
	}
	typ.OnChanged = func(string) { syncChoices() }
	syncChoices()
	d := dialog.NewForm(i18n.T("gui.vars.props_title")+" {var:"+v.Name+"}", i18n.T("common.ok"), i18n.T("common.cancel"), []*widget.FormItem{
		widget.NewFormItem(i18n.T("gui.vars.type"), typ),
		widget.NewFormItem(i18n.T("gui.vars.choices"), choices),
		widget.NewFormItem(i18n.T("gui.vars.desc"), desc),
		widget.NewFormItem("", req),
		widget.NewFormItem("", help),
	}, func(ok bool) {
		if !ok {
			return
		}
		t := engine.VarTypes[max(typ.SelectedIndex(), 0)]
		var cs []string
		for _, c := range strings.Split(choices.Text, ",") {
			if c = strings.TrimSpace(c); c != "" {
				cs = append(cs, c)
			}
		}
		if t == engine.VarChoice && len(cs) == 0 {
			dialog.ShowInformation(i18n.T("gui.vars.props_title"), fmt.Sprintf(i18n.T("eng.param.no_choices"), v.Name), a.win)
			return
		}
		if t == engine.VarString {
			t = ""
		}
		v.Type, v.Desc, v.Required = t, strings.TrimSpace(desc.Text), req.Checked
		v.Choices = nil
		if v.Kind() == engine.VarChoice {
			v.Choices = cs
			if !contains(cs, v.Value) {
				v.Value = cs[0]
			}
		}
		if v.Kind() == engine.VarBool {
			b, _ := engine.ParseBool(v.Value)
			v.Value = strconv.FormatBool(b)
		}
		a.markDirty()
		a.renderVars()
		a.scheduleRun(0)
	}, a.win)
	d.Resize(fyne.NewSize(480, 0))
	d.Show()
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}
