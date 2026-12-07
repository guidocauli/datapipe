// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Moduli: pipeline versionate riusabili come sotto-pipeline.
//
// Un nodo Sotto-pipeline (o il corpo di un Per ogni) indica la pipeline con
//
//	pipeline: analisi/qc.pipe.yaml            un file (relativo alla pipeline)
//	pipeline: analisi/qc.pipe.yaml@^1.2       un file, con un vincolo sulla versione
//	pipeline: module:fastq-qc                 un modulo della libreria, ultima versione
//	pipeline: module:fastq-qc@~1.4            la versione più recente che soddisfa il vincolo
//
// La libreria è l'insieme delle cartelle (nell'ordine): "modules" accanto alla
// pipeline, quelle di DATAPIPE_MODULES (separate come il PATH) e
// ~/.config/datapipe/modules. In ogni cartella un modulo è
//
//	<nome>/<versione>/module.pipe.yaml   versione pubblicata, con i suoi file
//	<nome>/<versione>.pipe.yaml          versione pubblicata, file singolo
//	<nome>.pipe.yaml                     versione indicata nel campo "version"
//
// "datapipe module publish" (o "Pubblica come modulo") scrive la prima forma
// copiando anche i file locali che la pipeline usa.
package engine

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guidocauli/datapipe/i18n"
)

// ModulePrefix introduce un riferimento a un modulo della libreria.
const ModulePrefix = "module:"

// ModuleFile è il nome del file della pipeline in una versione pubblicata.
const ModuleFile = "module.pipe.yaml"

var (
	validModule  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	semverRe     = regexp.MustCompile(`^v?(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:-([0-9A-Za-z.-]+))?$`)
	constraintRe = regexp.MustCompile(`^[\^~<>=!*0-9xX.,\s v-]*[0-9*xX]$`)
)

// SemVer è una versione major.minor.patch[-pre].
type SemVer struct {
	Major, Minor, Patch int
	Pre                 string
	// parti indicate (1, 2 o 3): "1.2" vale come 1.2.x nei vincoli
	parts int
}

// ParseSemVer interpreta una versione; mancando minor o patch valgono 0.
func ParseSemVer(s string) (SemVer, error) {
	m := semverRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return SemVer{}, fmt.Errorf(i18n.T("eng.module.bad_version"), s)
	}
	v := SemVer{Pre: m[4], parts: 1}
	v.Major, _ = strconv.Atoi(m[1])
	if m[2] != "" {
		v.Minor, _ = strconv.Atoi(m[2])
		v.parts = 2
	}
	if m[3] != "" {
		v.Patch, _ = strconv.Atoi(m[3])
		v.parts = 3
	}
	return v, nil
}

func (v SemVer) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

// Compare restituisce -1, 0 o 1; una pre-release precede la versione finale.
func (v SemVer) Compare(o SemVer) int {
	for _, d := range [][2]int{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case v.Pre == o.Pre:
		return 0
	case v.Pre == "":
		return 1
	case o.Pre == "":
		return -1
	case v.Pre < o.Pre:
		return -1
	}
	return 1
}

// BumpVersion propone la versione successiva: patch, minor o major.
func BumpVersion(cur, part string) string {
	v, err := ParseSemVer(cur)
	if err != nil {
		return "1.0.0"
	}
	v.Pre = ""
	switch part {
	case "major":
		v.Major, v.Minor, v.Patch = v.Major+1, 0, 0
	case "minor":
		v.Minor, v.Patch = v.Minor+1, 0
	default:
		v.Patch++
	}
	return v.String()
}

// Constraint è un vincolo di versione: termini separati da virgole o spazi,
// tutti da soddisfare. Termini: "1.2.3" o "=1.2" (prefisso: 1.2.x), "^1.2"
// (compatibile: stesso major, o stesso minor se major è 0), "~1.2" (stesso
// minor), ">=", ">", "<=", "<", "!=", "*" (qualunque).
type Constraint struct {
	text  string
	terms []func(SemVer) bool
}

func (c Constraint) String() string { return c.text }

// ParseConstraint interpreta un vincolo; "" vale "*".
func ParseConstraint(s string) (Constraint, error) {
	c := Constraint{text: strings.TrimSpace(s)}
	for _, t := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if t == "*" || t == "x" || t == "latest" {
			continue
		}
		op := ""
		for _, o := range []string{">=", "<=", "!=", ">", "<", "=", "^", "~"} {
			if strings.HasPrefix(t, o) {
				op, t = o, t[len(o):]
				break
			}
		}
		t = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(t, ".*"), ".x"), ".X")
		v, err := ParseSemVer(t)
		if err != nil {
			return c, fmt.Errorf(i18n.T("eng.module.bad_constraint"), s)
		}
		// limite superiore esclusivo per i vincoli di intervallo
		next := func(parts int) SemVer {
			switch parts {
			case 1:
				return SemVer{Major: v.Major + 1}
			case 2:
				return SemVer{Major: v.Major, Minor: v.Minor + 1}
			}
			return SemVer{Major: v.Major, Minor: v.Minor, Patch: v.Patch + 1}
		}
		lo := v
		var f func(SemVer) bool
		switch op {
		case "", "=":
			hi := next(v.parts)
			f = func(x SemVer) bool { return x.Compare(lo) >= 0 && x.Compare(hi) < 0 }
			if v.parts == 3 {
				f = func(x SemVer) bool { return x.Compare(lo) == 0 }
			}
		case "!=":
			f = func(x SemVer) bool { return x.Compare(lo) != 0 }
		case ">=":
			f = func(x SemVer) bool { return x.Compare(lo) >= 0 }
		case ">":
			hi := next(v.parts)
			f = func(x SemVer) bool { return x.Compare(hi) >= 0 }
			if v.parts == 3 {
				f = func(x SemVer) bool { return x.Compare(lo) > 0 }
			}
		case "<=":
			hi := next(v.parts)
			f = func(x SemVer) bool { return x.Compare(hi) < 0 }
			if v.parts == 3 {
				f = func(x SemVer) bool { return x.Compare(lo) <= 0 }
			}
		case "<":
			f = func(x SemVer) bool { return x.Compare(SemVer{Major: lo.Major, Minor: lo.Minor, Patch: lo.Patch}) < 0 }
		case "^":
			hi := SemVer{Major: v.Major + 1}
			if v.Major == 0 && v.parts >= 2 {
				hi = SemVer{Minor: v.Minor + 1}
				if v.Minor == 0 && v.parts == 3 {
					hi = SemVer{Patch: v.Patch + 1}
				}
			}
			f = func(x SemVer) bool { return x.Compare(lo) >= 0 && x.Compare(hi) < 0 }
		case "~":
			hi := SemVer{Major: v.Major, Minor: v.Minor + 1}
			if v.parts == 1 {
				hi = SemVer{Major: v.Major + 1}
			}
			f = func(x SemVer) bool { return x.Compare(lo) >= 0 && x.Compare(hi) < 0 }
		}
		c.terms = append(c.terms, f)
	}
	return c, nil
}

// Match indica se la versione soddisfa il vincolo.
func (c Constraint) Match(v SemVer) bool {
	for _, f := range c.terms {
		if !f(v) {
			return false
		}
	}
	return true
}

// SubRef è un riferimento a una sotto-pipeline scomposto.
type SubRef struct {
	Module     bool
	Target     string // nome del modulo o percorso del file
	Constraint string
}

// ParseSubRef scompone "module:nome@vincolo" o "file.pipe.yaml@vincolo".
func ParseSubRef(ref string) SubRef {
	ref = strings.TrimSpace(ref)
	r := SubRef{Target: ref}
	if strings.HasPrefix(ref, ModulePrefix) {
		r.Module = true
		r.Target = strings.TrimSpace(ref[len(ModulePrefix):])
		if i := strings.LastIndex(r.Target, "@"); i >= 0 {
			r.Target, r.Constraint = strings.TrimSpace(r.Target[:i]), strings.TrimSpace(r.Target[i+1:])
		}
		return r
	}
	// in un percorso "@" vale come vincolo solo dopo un file .yaml/.yml
	if i := strings.LastIndex(ref, "@"); i > 0 {
		base, c := ref[:i], strings.TrimSpace(ref[i+1:])
		lb := strings.ToLower(base)
		if (strings.HasSuffix(lb, ".yaml") || strings.HasSuffix(lb, ".yml")) && constraintRe.MatchString(c) {
			r.Target, r.Constraint = base, c
		}
	}
	return r
}

// IsModuleRef indica se il riferimento è a un modulo della libreria.
func IsModuleRef(ref string) bool { return strings.HasPrefix(strings.TrimSpace(ref), ModulePrefix) }

// ModuleDirs elenca le cartelle della libreria dei moduli, nell'ordine di
// precedenza: "modules" accanto alla pipeline, DATAPIPE_MODULES, la cartella
// dell'utente.
func ModuleDirs(pipelineDir string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" {
			return
		}
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	if pipelineDir != "" {
		add(filepath.Join(pipelineDir, "modules"))
	}
	for _, d := range filepath.SplitList(os.Getenv("DATAPIPE_MODULES")) {
		add(d)
	}
	add(UserModulesDir())
	return out
}

// UserModulesDir è la libreria personale (~/.config/datapipe/modules).
func UserModulesDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "datapipe", "modules")
}

// Module è una versione di un modulo della libreria.
type Module struct {
	Name        string
	Version     string
	Description string
	Title       string // campo name della pipeline
	Path        string // file della pipeline
	Lib         string // cartella della libreria
	Params      []Var
	sv          SemVer
}

// Ref è il riferimento da usare in un nodo per questa versione esatta.
func (m Module) Ref() string { return ModulePrefix + m.Name + "@" + m.Version }

func readModule(name, version, path, lib string) (Module, bool) {
	p, err := Load(path)
	if err != nil {
		return Module{}, false
	}
	if version == "" {
		version = p.ModVersion
	}
	if version == "" {
		version = "0.0.0"
	}
	sv, err := ParseSemVer(version)
	if err != nil {
		return Module{}, false
	}
	var params []Var
	for _, v := range p.Vars {
		if !v.Secret {
			params = append(params, v)
		}
	}
	return Module{Name: name, Version: sv.String(), Description: p.Description, Title: p.Name,
		Path: path, Lib: lib, Params: params, sv: sv}, true
}

// libModules legge le versioni di tutti i moduli di una cartella della libreria.
func libModules(lib string) []Module {
	var out []Module
	ents, err := os.ReadDir(lib)
	if err != nil {
		return nil
	}
	for _, e := range ents {
		name := e.Name()
		full := filepath.Join(lib, name)
		if !e.IsDir() {
			if base := strings.TrimSuffix(name, ".pipe.yaml"); base != name && validModule.MatchString(base) {
				if m, ok := readModule(base, "", full, lib); ok {
					out = append(out, m)
				}
			}
			continue
		}
		if !validModule.MatchString(name) {
			continue
		}
		vers, _ := os.ReadDir(full)
		for _, v := range vers {
			vn := v.Name()
			if v.IsDir() {
				if _, err := ParseSemVer(vn); err == nil {
					if m, ok := readModule(name, vn, filepath.Join(full, vn, ModuleFile), lib); ok {
						out = append(out, m)
					}
				}
			} else if ver := strings.TrimSuffix(vn, ".pipe.yaml"); ver != vn {
				if _, err := ParseSemVer(ver); err == nil {
					if m, ok := readModule(name, ver, filepath.Join(full, vn), lib); ok {
						out = append(out, m)
					}
				}
			}
		}
	}
	return out
}

// ListModules elenca i moduli visibili da una pipeline (nome, poi versione
// decrescente); a parità di nome e versione vale la cartella che viene prima.
func ListModules(pipelineDir string) []Module {
	var out []Module
	seen := map[string]bool{}
	for _, lib := range ModuleDirs(pipelineDir) {
		for _, m := range libModules(lib) {
			k := m.Name + "@" + m.Version
			if !seen[k] {
				seen[k] = true
				out = append(out, m)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].sv.Compare(out[j].sv) > 0
	})
	return out
}

// FindModule sceglie la versione più recente del modulo che soddisfa il
// vincolo (le pre-release solo se il vincolo le nomina).
func FindModule(pipelineDir, name, constraint string) (Module, error) {
	c, err := ParseConstraint(constraint)
	if err != nil {
		return Module{}, err
	}
	var versions []string
	for _, m := range ListModules(pipelineDir) {
		if m.Name != name {
			continue
		}
		versions = append(versions, m.Version)
		if m.sv.Pre != "" && !strings.Contains(constraint, "-") {
			continue
		}
		if c.Match(m.sv) {
			return m, nil
		}
	}
	if len(versions) == 0 {
		return Module{}, fmt.Errorf(i18n.T("eng.module.not_found"), name, strings.Join(ModuleDirs(pipelineDir), ", "))
	}
	return Module{}, fmt.Errorf(i18n.T("eng.module.no_match"), name, constraint, strings.Join(versions, ", "))
}

// ResolveSub restituisce il file della sotto-pipeline indicata da ref
// (già sostituito), controllando l'eventuale vincolo di versione.
func ResolveSub(ref, baseDir string) (string, error) {
	r := ParseSubRef(ref)
	if r.Target == "" {
		return "", errors.New(i18n.T("eng.err.no_pipeline"))
	}
	if r.Module {
		m, err := FindModule(baseDir, r.Target, r.Constraint)
		if err != nil {
			return "", err
		}
		return m.Path, nil
	}
	path := r.Target
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) && baseDir != "" {
		path = filepath.Join(baseDir, path)
	}
	if r.Constraint != "" {
		c, err := ParseConstraint(r.Constraint)
		if err != nil {
			return "", err
		}
		p, err := Load(path)
		if err != nil {
			return "", err
		}
		sv, err := ParseSemVer(p.ModVersion)
		if p.ModVersion == "" || err != nil || !c.Match(sv) {
			v := p.ModVersion
			if v == "" {
				v = "—"
			}
			return "", fmt.Errorf(i18n.T("eng.module.file_version"), r.Target, v, r.Constraint)
		}
	}
	return path, nil
}

// --- pubblicazione ---------------------------------------------------------

var dirRef = regexp.MustCompile(`\{dir\}/([^\s"'|;&<>(){}$` + "`" + `]+)`)

// bundler copia in una versione pubblicata la pipeline e i file locali che usa.
type bundler struct {
	srcRoot string            // cartella della pipeline pubblicata
	dest    string            // cartella della versione
	mapped  map[string]string // file sorgente assoluto -> percorso nel modulo
	copied  []string
}

// target assegna il percorso nel modulo di un file sorgente: lo stesso percorso
// relativo se sta sotto la cartella della pipeline, altrimenti _ext/.
func (b *bundler) target(abs string) string {
	if t, ok := b.mapped[abs]; ok {
		return t
	}
	rel, err := filepath.Rel(b.srcRoot, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		h := sha256.Sum256([]byte(abs))
		rel = filepath.Join("_ext", fmt.Sprintf("%x-%s", h[:4], filepath.Base(abs)))
	}
	rel = filepath.ToSlash(rel)
	b.mapped[abs] = rel
	return rel
}

func (b *bundler) copyFile(abs, rel string) error {
	dst := filepath.Join(b.dest, filepath.FromSlash(rel))
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	st, _ := os.Stat(abs)
	mode := os.FileMode(0o644)
	if st != nil && st.Mode()&0o111 != 0 {
		mode = 0o755
	}
	b.copied = append(b.copied, rel)
	return os.WriteFile(dst, data, mode)
}

// relPath trasforma il percorso di un file del modulo, visto dalla pipeline
// che sta in fromRel (cartella relativa nel modulo), in un percorso relativo.
func relFrom(fromRel, rel string) string {
	r, err := filepath.Rel(filepath.FromSlash(fromRel), filepath.FromSlash(rel))
	if err != nil {
		return rel
	}
	return filepath.ToSlash(r)
}

// file gestisce un riferimento a un file locale: se esiste lo copia e
// restituisce il nuovo percorso, relativo alla pipeline che sta in fromRel.
func (b *bundler) file(dir, fromRel, ref string) (string, bool) {
	if ref == "" || filepath.IsAbs(ref) || strings.HasPrefix(ref, "~") || strings.Contains(ref, "{") {
		return ref, false
	}
	abs := filepath.Join(dir, ref)
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		return ref, false
	}
	rel := b.target(abs)
	if err := b.copyFile(abs, rel); err != nil {
		return ref, false
	}
	return relFrom(fromRel, rel), true
}

// text riscrive i riferimenti {dir}/percorso a file esistenti.
func (b *bundler) text(dir, fromRel, s string) string {
	return dirRef.ReplaceAllStringFunc(s, func(m string) string {
		ref := dirRef.FindStringSubmatch(m)[1]
		if nr, ok := b.file(dir, fromRel, ref); ok {
			return "{dir}/" + nr
		}
		return m
	})
}

// pipeline copia i file usati da p (che sta in dir) e la scrive in rel.
func (b *bundler) pipeline(p *Pipeline, dir, rel string, depth int) error {
	if depth > maxDepth {
		return fmt.Errorf(i18n.T("eng.err.too_deep"), maxDepth)
	}
	fromRel := filepath.ToSlash(filepath.Dir(rel))
	for i := range p.Vars {
		v := &p.Vars[i]
		if v.Kind() == VarFile {
			v.Value, _ = b.file(dir, fromRel, v.Value)
		}
	}
	for _, n := range p.Nodes {
		if n.Type == TypeInput && (n.Source == "" || n.Source == SourceFile) {
			n.Path, _ = b.file(dir, fromRel, n.Path)
		}
		if n.Conda != "" {
			src := filepath.Join(dir, n.Conda)
			if nr, ok := b.file(dir, fromRel, n.Conda); ok {
				n.Conda = nr
				// lockfile di tutte le piattaforme accanto al file .yml
				locks, _ := filepath.Glob(strings.TrimSuffix(src, filepath.Ext(src)) + ".*.lock")
				for _, l := range locks {
					lt := strings.TrimSuffix(b.mapped[src], filepath.Ext(b.mapped[src])) + strings.TrimPrefix(l, strings.TrimSuffix(src, filepath.Ext(src)))
					b.mapped[l] = lt
					b.copyFile(l, lt)
				}
			}
		}
		n.Program = b.text(dir, fromRel, n.Program)
		n.Interpreter = b.text(dir, fromRel, n.Interpreter)
		n.Code = b.text(dir, fromRel, n.Code)
		for i := range n.Args {
			n.Args[i] = b.text(dir, fromRel, n.Args[i])
		}
		for k, v := range n.Env {
			n.Env[k] = b.text(dir, fromRel, v)
		}
		for k, v := range n.SetVars {
			n.SetVars[k] = b.text(dir, fromRel, v)
		}
		if (n.Type == TypeSub || (n.Type == TypeForEach && n.Body == "pipeline")) && n.Pipeline != "" && !IsModuleRef(n.Pipeline) {
			r := ParseSubRef(n.Pipeline)
			if strings.Contains(r.Target, "{") || filepath.IsAbs(r.Target) {
				continue
			}
			abs := filepath.Join(dir, r.Target)
			sub, err := Load(abs)
			if err != nil {
				return fmt.Errorf("%s: %w", n.Name(), err)
			}
			srel := b.target(abs)
			if _, done := b.mapped[abs+"#written"]; !done {
				b.mapped[abs+"#written"] = srel
				if err := b.pipeline(sub, filepath.Dir(abs), srel, depth+1); err != nil {
					return err
				}
			}
			n.Pipeline = relFrom(fromRel, srel)
			if r.Constraint != "" {
				n.Pipeline += "@" + r.Constraint
			}
		}
	}
	data, err := p.Marshal()
	if err != nil {
		return err
	}
	dst := filepath.Join(b.dest, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if rel != ModuleFile {
		b.copied = append(b.copied, rel)
	}
	return os.WriteFile(dst, data, 0o644)
}

// PublishModule pubblica la pipeline salvata in src nella libreria lib come
// versione version del modulo name: scrive lib/name/version/module.pipe.yaml
// e copia i file locali che usa (ambienti conda con i lockfile, file di input,
// script citati come {dir}/…, sotto-pipeline). Una versione pubblicata non si
// sovrascrive. Restituisce la cartella della versione e i file copiati.
func PublishModule(src, lib, name, version string) (string, []string, error) {
	if !validModule.MatchString(name) {
		return "", nil, fmt.Errorf(i18n.T("eng.module.bad_name"), name)
	}
	sv, err := ParseSemVer(version)
	if err != nil || sv.parts != 3 {
		return "", nil, fmt.Errorf(i18n.T("eng.module.bad_version"), version)
	}
	p, err := Load(src)
	if err != nil {
		return "", nil, err
	}
	if _, err := p.Validate(); err != nil {
		return "", nil, err
	}
	for _, m := range libModules(lib) {
		if m.Name == name && m.Version == sv.String() {
			return "", nil, fmt.Errorf(i18n.T("eng.module.exists"), name, sv.String(), m.Path)
		}
	}
	dest := filepath.Join(lib, name, sv.String())
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", nil, err
	}
	// scrittura in una cartella temporanea poi rinominata: niente versioni a metà
	tmp, err := os.MkdirTemp(filepath.Dir(dest), "."+sv.String()+"-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(tmp)
	p.ModVersion = sv.String()
	b := &bundler{srcRoot: p.Dir, dest: tmp, mapped: map[string]string{}}
	abs, _ := filepath.Abs(src)
	b.mapped[abs] = ModuleFile
	b.mapped[abs+"#written"] = ModuleFile
	if err := b.pipeline(p, p.Dir, ModuleFile, 0); err != nil {
		return "", nil, err
	}
	os.Chmod(tmp, 0o755)
	if err := os.Rename(tmp, dest); err != nil {
		return "", nil, err
	}
	sort.Strings(b.copied)
	return dest, b.copied, nil
}

// LatestModuleVersion è la versione più alta di un modulo in una libreria
// ("" se non c'è), per proporre la successiva.
func LatestModuleVersion(lib, name string) string {
	var best *Module
	for _, m := range libModules(lib) {
		m := m
		if m.Name == name && (best == nil || m.sv.Compare(best.sv) > 0) {
			best = &m
		}
	}
	if best == nil {
		return ""
	}
	return best.Version
}

// ModuleName propone il nome di modulo per una pipeline (dal file o dal nome).
func ModuleName(p *Pipeline, path string) string {
	base := strings.TrimSuffix(filepath.Base(path), ".pipe.yaml")
	if path == "" || base == "" {
		base = p.Name
	}
	s := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 32
		}
		return '-'
	}, base)
	s = strings.Trim(s, "-._")
	if s == "" {
		s = "module"
	}
	return s
}
