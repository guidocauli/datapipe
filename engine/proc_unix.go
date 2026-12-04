//go:build !windows

// DataPipe — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcGroup avvia il processo in un gruppo proprio, così l'annullamento
// termina anche i processi figli.
func setProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

func afterStart(cmd *exec.Cmd) {}
func afterWait(cmd *exec.Cmd)  {}

// signaledPipe dice se il processo è stato terminato da SIGPIPE.
func signaledPipe(ps *os.ProcessState) bool {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok {
		return ws.Signaled() && ws.Signal() == syscall.SIGPIPE
	}
	return false
}
