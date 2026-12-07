//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package main

import "github.com/guidocauli/pipenode-studio/gui"

const hasGUI = true

func runGUI(initial string) error { return gui.Run(version, initial) }
