//go:build !nogui && !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package gui

import "syscall"

func processAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }
