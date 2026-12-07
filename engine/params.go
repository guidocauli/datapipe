// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Parametri tipizzati: le variabili di una pipeline possono dichiarare un tipo
// (int, float, bool, choice, file, dir), una descrizione e l'obbligatorietà.
// Il valore si controlla quando lo cambia --set, il nodo Sotto-pipeline che la
// usa (set_vars) o l'interfaccia, e "pipenode check" segnala i default non validi.
package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Tipi dei parametri.
const (
	VarString = "string"
	VarInt    = "int"
	VarFloat  = "float"
	VarBool   = "bool"
	VarChoice = "choice"
	VarFile   = "file"
	VarDir    = "dir"
)

// VarTypes elenca i tipi nell'ordine dell'interfaccia.
var VarTypes = []string{VarString, VarInt, VarFloat, VarBool, VarChoice, VarFile, VarDir}

// Kind è il tipo effettivo della variabile ("" vale string).
func (v *Var) Kind() string {
	if v.Type == "" {
		return VarString
	}
	return v.Type
}

// CheckValue controlla un valore rispetto al tipo e ai limiti della variabile.
func (v *Var) CheckValue(val string) error {
	if val == "" {
		if v.Required {
			return fmt.Errorf(i18n.T("eng.param.required"), v.Name)
		}
		return nil
	}
	bounds := func(f float64) error {
		if v.Min != nil && f < *v.Min {
			return fmt.Errorf(i18n.T("eng.param.min"), v.Name, val, fmtNum(*v.Min))
		}
		if v.Max != nil && f > *v.Max {
			return fmt.Errorf(i18n.T("eng.param.max"), v.Name, val, fmtNum(*v.Max))
		}
		return nil
	}
	switch v.Kind() {
	case VarString, VarFile, VarDir:
		return nil
	case VarInt:
		i, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return fmt.Errorf(i18n.T("eng.param.not_int"), v.Name, val)
		}
		return bounds(float64(i))
	case VarFloat:
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil {
			return fmt.Errorf(i18n.T("eng.param.not_float"), v.Name, val)
		}
		return bounds(f)
	case VarBool:
		if _, ok := ParseBool(val); !ok {
			return fmt.Errorf(i18n.T("eng.param.not_bool"), v.Name, val)
		}
		return nil
	case VarChoice:
		for _, c := range v.Choices {
			if c == val {
				return nil
			}
		}
		return fmt.Errorf(i18n.T("eng.param.not_choice"), v.Name, val, strings.Join(v.Choices, ", "))
	}
	return fmt.Errorf(i18n.T("eng.param.bad_type"), v.Name, v.Type)
}

// ParseBool accetta true/false, yes/no, on/off, 1/0 (maiuscole comprese).
func ParseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "1", "si", "sì":
		return true, true
	case "false", "no", "off", "0":
		return false, true
	}
	return false, false
}

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// VarByName restituisce la variabile con quel nome, o nil.
func (p *Pipeline) VarByName(name string) *Var {
	for i := range p.Vars {
		if p.Vars[i].Name == name {
			return &p.Vars[i]
		}
	}
	return nil
}

// SetVar cambia il valore di una variabile controllandone il tipo; una
// variabile non dichiarata si aggiunge (stringa), come per --set.
func (p *Pipeline) SetVar(name, val string) error {
	if v := p.VarByName(name); v != nil {
		if err := v.CheckValue(val); err != nil {
			return err
		}
		v.Value = val
		return nil
	}
	if !validVar.MatchString(name) {
		return fmt.Errorf(i18n.T("eng.model.bad_var"), name)
	}
	p.Vars = append(p.Vars, Var{Name: name, Value: val})
	return nil
}

// Typed indica se la pipeline dichiara parametri tipizzati o descritti: allora
// è pensata come modulo e un set_vars con un nome sconosciuto è un errore.
func (p *Pipeline) Typed() bool {
	for _, v := range p.Vars {
		if v.Type != "" || v.Desc != "" || v.Required {
			return true
		}
	}
	return false
}

// checkVarDefs controlla la dichiarazione dei parametri (tipo noto, scelte
// presenti, default valido).
func (p *Pipeline) checkVarDefs() error {
	for i := range p.Vars {
		v := &p.Vars[i]
		known := false
		for _, t := range VarTypes {
			if v.Kind() == t {
				known = true
			}
		}
		if !known {
			return fmt.Errorf(i18n.T("eng.param.bad_type"), v.Name, v.Type)
		}
		if v.Kind() == VarChoice && len(v.Choices) == 0 {
			return fmt.Errorf(i18n.T("eng.param.no_choices"), v.Name)
		}
	}
	return nil
}

// ParamProblems elenca i parametri con un valore non valido (default compresi)
// e i file o le cartelle indicati che non esistono.
func (p *Pipeline) ParamProblems() []string {
	var out []string
	for i := range p.Vars {
		v := &p.Vars[i]
		if v.Secret {
			continue
		}
		if err := v.CheckValue(v.Value); err != nil {
			out = append(out, err.Error())
			continue
		}
		if v.Value == "" || (v.Kind() != VarFile && v.Kind() != VarDir) {
			continue
		}
		path := v.Value
		if !filepath.IsAbs(path) && p.Dir != "" {
			path = filepath.Join(p.Dir, path)
		}
		st, err := os.Stat(path)
		switch {
		case err != nil:
			out = append(out, fmt.Sprintf(i18n.T("eng.param.missing"), v.Name, v.Value))
		case v.Kind() == VarDir && !st.IsDir():
			out = append(out, fmt.Sprintf(i18n.T("eng.param.not_dir"), v.Name, v.Value))
		case v.Kind() == VarFile && st.IsDir():
			out = append(out, fmt.Sprintf(i18n.T("eng.param.not_file"), v.Name, v.Value))
		}
	}
	return out
}

// CheckParamValues controlla i valori attuali dei parametri (tipo, limiti,
// obbligatori): un run non parte con un parametro non valido.
func (p *Pipeline) CheckParamValues() error {
	for i := range p.Vars {
		v := &p.Vars[i]
		if v.Secret {
			continue
		}
		if err := v.CheckValue(v.Value); err != nil {
			return err
		}
	}
	return nil
}

// ApplySetVars applica i set_vars di un nodo Sotto-pipeline (già sostituiti)
// alla pipeline figlia: tipi controllati, parametri obbligatori presenti e,
// per una pipeline con parametri dichiarati, nessun nome sconosciuto. Un
// percorso relativo passato a un parametro file o dir vale rispetto alla
// cartella del padre (parentDir), non a quella della figlia.
func (sub *Pipeline) ApplySetVars(set map[string]string, parentDir string) error {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	strict := sub.Typed()
	for _, k := range keys {
		if strict && sub.VarByName(k) == nil {
			return fmt.Errorf(i18n.T("eng.param.unknown"), k)
		}
		val := set[k]
		if v := sub.VarByName(k); v != nil && (v.Kind() == VarFile || v.Kind() == VarDir) && val != "" &&
			parentDir != "" && !filepath.IsAbs(val) && !strings.HasPrefix(val, "~") {
			val = filepath.Join(parentDir, val)
		}
		if err := sub.SetVar(k, val); err != nil {
			return err
		}
	}
	for i := range sub.Vars {
		v := &sub.Vars[i]
		if v.Required && v.Value == "" && !v.Secret {
			return fmt.Errorf(i18n.T("eng.param.required"), v.Name)
		}
	}
	return nil
}
