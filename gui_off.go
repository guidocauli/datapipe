//go:build nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package main

import "errors"

const hasGUI = false

func runGUI(initial string) error {
	return errors.New("questa build non include l'interfaccia nativa: usa \"datapipe serve\" per l'editor nel browser")
}
