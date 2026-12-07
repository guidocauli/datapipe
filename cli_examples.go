// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// pipenode examples: elenco degli esempi incorporati, copia nella cartella
// dell'utente (~/PipeNodeStudio/examples) e percorso locale di un esempio.

package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	"github.com/guidocauli/pipenode-studio/examples"
	"github.com/guidocauli/pipenode-studio/i18n"
)

var exampleGroupKeys = map[string]string{
	examples.GroupBasic:    "gui.examples.group_basic",
	examples.GroupAdvanced: "gui.examples.group_advanced",
	examples.GroupBio:      "gui.examples.group_bio",
}

func cmdExamples(args []string) (int, error) {
	sub := "list"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		sub, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("examples "+sub, flag.ExitOnError)
	fs.Usage = usage
	force := fs.Bool("force", false, i18n.T("cli.flag.examples_force"))
	dirFlag := fs.String("d", "", i18n.T("cli.flag.examples_dir"))
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	dir := *dirFlag
	if dir == "" {
		if dir, err = examples.UserDir(); err != nil {
			return 1, err
		}
	}
	switch sub {
	case "list":
		last := ""
		for _, ex := range examples.List(i18n.Lang()) {
			if ex.Group != last {
				if last != "" {
					fmt.Println()
				}
				last = ex.Group
				fmt.Println(i18n.T(exampleGroupKeys[ex.Group]))
			}
			fmt.Printf("  %-34s %s\n", ex.Path, ex.Title)
		}
		fmt.Printf("\n"+i18n.T("cli.examples.hint")+"\n", dir)
	case "install":
		n, err := examples.Install(dir, *force)
		if err != nil {
			return 1, err
		}
		fmt.Printf(i18n.T("cli.examples.installed")+"\n", n, dir)
	case "path":
		if len(pos) != 1 {
			return 2, errors.New(i18n.T("cli.examples.need_name"))
		}
		ex, ok := examples.Find(pos[0])
		if !ok {
			return 1, fmt.Errorf(i18n.T("cli.examples.unknown"), pos[0])
		}
		if _, err := examples.Install(dir, *force); err != nil {
			return 1, err
		}
		fmt.Println(filepath.Join(dir, filepath.FromSlash(ex.Path)))
	default:
		usage()
		return 2, nil
	}
	return 0, nil
}
