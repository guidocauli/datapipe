//go:build !nogui

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package main

import "github.com/guidocauli/datapipe/gui"

const hasGUI = true

func runGUI(initial string) error { return gui.Run(version, initial) }
