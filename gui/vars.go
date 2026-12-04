//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Pannello variabili: valori, cursori, limiti.
package gui

import (
	"github.com/guidocauli/datapipe/i18n"

	"fmt"
	"regexp"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/guidocauli/datapipe/engine"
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
	items := []fyne.CanvasObject{container.NewBorder(nil, nil, nil, container.NewHBox(sweep, del), name), val, a.secretControls(v, val)}
	var slider *widget.Slider
	if v.Min != nil && v.Max != nil && *v.Max > *v.Min {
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
	val.OnChanged = a.varValueChanged(v, slider)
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

	items = append(items, container.NewBorder(nil, nil, nil, apply,
		container.NewGridWithColumns(3, limit(&v.Min, "min"), limit(&v.Max, "max"), limit(&v.Step, i18n.T("gui.vars.step")))))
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
	dialog.ShowForm(i18n.T("gui.vars.new"), i18n.T("common.add"), i18n.T("common.cancel"), []*widget.FormItem{
		widget.NewFormItem(i18n.T("common.name"), e),
	}, func(ok bool) {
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
