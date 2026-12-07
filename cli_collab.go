// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Comandi per riuso e collaborazione: diff, module, git.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

// cmdDiff confronta due pipeline: due file, oppure un file con una sua
// revisione git (default HEAD). Usabile anche come driver di diff di git
// (sette argomenti: percorso, vecchio file, hash, modo, nuovo file, hash, modo).
// Esce con 0 se sono uguali, 1 se differiscono.
func cmdDiff(args []string) (int, error) {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	fs.Usage = usage
	rev := fs.String("rev", "", i18n.T("cli.flag.diff_rev"))
	moved := fs.Bool("moved", false, i18n.T("cli.flag.diff_moved"))
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	var a, b *engine.Pipeline
	var la, lb string
	load := func(path string) (*engine.Pipeline, error) {
		if path == "/dev/null" || path == "nul" {
			return &engine.Pipeline{}, nil
		}
		return engine.Load(path)
	}
	switch len(pos) {
	case 7: // driver esterno di git: path old-file old-hex old-mode new-file new-hex new-mode
		if a, err = load(pos[1]); err != nil {
			return 2, err
		}
		if b, err = load(pos[4]); err != nil {
			return 2, err
		}
		la, lb = "a/"+pos[0], "b/"+pos[0]
	case 2:
		if a, err = load(pos[0]); err != nil {
			return 2, err
		}
		if b, err = load(pos[1]); err != nil {
			return 2, err
		}
		la, lb = pos[0], pos[1]
	case 1:
		r := *rev
		if r == "" {
			r = "HEAD"
		}
		if a, err = engine.GitLoad(pos[0], r); err != nil {
			return 2, err
		}
		if b, err = engine.Load(pos[0]); err != nil {
			return 2, err
		}
		la, lb = pos[0]+"@"+r, pos[0]
	default:
		return 2, errors.New(i18n.T("cli.err.diff_args"))
	}
	d := engine.DiffPipelines(a, b)
	fmt.Print(engine.FormatPipelineDiff(d, la, lb, *moved))
	if len(pos) == 7 {
		return 0, nil // git considera un errore un codice diverso da zero
	}
	if d.Count() > 0 || (*moved && !d.Empty()) {
		return 1, nil
	}
	return 0, nil
}

// cmdModule gestisce la libreria dei moduli.
func cmdModule(args []string) (int, error) {
	if len(args) == 0 {
		args = []string{"list"}
	}
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("module "+sub, flag.ExitOnError)
	fs.Usage = usage
	lib := fs.String("lib", "", i18n.T("cli.flag.module_lib"))
	name := fs.String("name", "", i18n.T("cli.flag.module_name"))
	ver := fs.String("version", "", i18n.T("cli.flag.module_version"))
	bump := fs.String("bump", "patch", i18n.T("cli.flag.module_bump"))
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	cwd, _ := os.Getwd()
	switch sub {
	case "list":
		dir := cwd
		if len(pos) > 0 {
			if abs, err := filepath.Abs(pos[0]); err == nil {
				dir = abs
				if strings.HasSuffix(dir, ".yaml") || strings.HasSuffix(dir, ".yml") {
					dir = filepath.Dir(dir)
				}
			}
		}
		mods := engine.ListModules(dir)
		if len(mods) == 0 {
			fmt.Println(i18n.T("cli.module.none"))
			for _, d := range engine.ModuleDirs(dir) {
				fmt.Println("  " + d)
			}
			return 0, nil
		}
		last := ""
		for _, m := range mods {
			if m.Name != last {
				fmt.Printf("%s  %s\n", m.Name, m.Description)
				last = m.Name
			}
			fmt.Printf("    %-10s %s\n", m.Version, m.Path)
		}
		return 0, nil
	case "show":
		if len(pos) != 1 {
			return 2, errors.New(i18n.T("cli.err.module_show"))
		}
		ref := pos[0]
		if !engine.IsModuleRef(ref) {
			ref = engine.ModulePrefix + ref
		}
		r := engine.ParseSubRef(ref)
		m, err := engine.FindModule(cwd, r.Target, r.Constraint)
		if err != nil {
			return 1, err
		}
		fmt.Printf("%s %s — %s\n%s\n", m.Name, m.Version, m.Title, m.Path)
		if m.Description != "" {
			fmt.Println(m.Description)
		}
		if len(m.Params) > 0 {
			fmt.Println(i18n.T("cli.module.params"))
			for _, v := range m.Params {
				fmt.Println("  " + formatParam(v))
			}
		}
		fmt.Printf(i18n.T("cli.module.use")+"\n", m.Ref(), engine.ModulePrefix+m.Name+"@^"+m.Version)
		return 0, nil
	case "publish":
		if len(pos) != 1 {
			return 2, errors.New(i18n.T("cli.err.need_file"))
		}
		p, err := engine.Load(pos[0])
		if err != nil {
			return 2, err
		}
		l := *lib
		if l == "" {
			l = engine.UserModulesDir()
		}
		n := *name
		if n == "" {
			n = engine.ModuleName(p, pos[0])
		}
		v := *ver
		if v == "" {
			if last := engine.LatestModuleVersion(l, n); last != "" {
				v = engine.BumpVersion(last, *bump)
			} else if p.ModVersion != "" {
				v = p.ModVersion
			} else {
				v = "1.0.0"
			}
		}
		dest, copied, err := engine.PublishModule(pos[0], l, n, v)
		if err != nil {
			return 1, err
		}
		fmt.Printf(i18n.T("cli.module.published")+"\n", n, v, dest)
		for _, c := range copied {
			fmt.Println("  + " + c)
		}
		fmt.Printf(i18n.T("cli.module.use")+"\n", engine.ModulePrefix+n+"@"+v, engine.ModulePrefix+n+"@^"+v)
		return 0, nil
	}
	usage()
	return 2, nil
}

// formatParam descrive un parametro: nome, tipo, default, obbligatorio, descrizione.
func formatParam(v engine.Var) string {
	s := v.Name + " (" + v.Kind()
	if v.Kind() == engine.VarChoice {
		s += ": " + strings.Join(v.Choices, "|")
	}
	if v.Min != nil || v.Max != nil {
		lo, hi := "", ""
		if v.Min != nil {
			lo = fmt.Sprint(*v.Min)
		}
		if v.Max != nil {
			hi = fmt.Sprint(*v.Max)
		}
		s += ", " + lo + "…" + hi
	}
	s += ")"
	if v.Required {
		s += " " + i18n.T("cli.module.required")
	}
	if v.Value != "" {
		s += " = " + v.Value
	}
	if v.Desc != "" {
		s += " — " + v.Desc
	}
	return s
}

// cmdGit: storia git di un file di pipeline e commit.
//
//	pipenode git log file.pipe.yaml [-n 20]
//	pipenode git commit file.pipe.yaml -m "messaggio"
func cmdGit(args []string) (int, error) {
	if len(args) == 0 {
		usage()
		return 2, nil
	}
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("git "+sub, flag.ExitOnError)
	fs.Usage = usage
	n := fs.Int("n", 20, i18n.T("cli.flag.git_n"))
	msg := fs.String("m", "", i18n.T("cli.flag.git_m"))
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	if len(pos) != 1 {
		return 2, errors.New(i18n.T("cli.err.need_file"))
	}
	switch sub {
	case "log":
		cs, err := engine.GitLog(pos[0], *n)
		if err != nil {
			return 1, err
		}
		st, branch, _ := engine.GitStatus(pos[0])
		if branch != "" {
			fmt.Printf("%s %s", i18n.T("cli.git.branch"), branch)
			if st != "" {
				fmt.Printf(" · %s", i18n.T("eng.git.status."+st))
			}
			fmt.Println()
		}
		for _, c := range cs {
			fmt.Printf("%s  %s  %-16s %s\n", c.Short, c.Date.Local().Format("2006-01-02 15:04"), c.Author, c.Subject)
		}
		return 0, nil
	case "commit":
		h, err := engine.GitCommitFile(pos[0], *msg, engine.GitCompanions(pos[0])...)
		if err != nil {
			return 1, err
		}
		fmt.Println(i18n.T("cli.git.committed"), h)
		return 0, nil
	}
	usage()
	return 2, nil
}
