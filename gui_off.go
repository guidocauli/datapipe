//go:build nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package main

import "errors"

const hasGUI = false

func runGUI(initial string) error {
	return errors.New("questa build non include l'interfaccia nativa: usa \"pipenode serve\" per l'editor nel browser")
}
