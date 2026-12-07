//go:build !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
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

// Su Unix il limite di memoria si controlla con groupRSS (procWatch).
func setJobMemory(cmd *exec.Cmd, limit int64) {}
func jobPeakMemory(cmd *exec.Cmd) int64       { return 0 }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// maxRSS è il picco di memoria residente del processo (e dei figli attesi).
func maxRSS(ps *os.ProcessState) int64 {
	ru, ok := ps.SysUsage().(*syscall.Rusage)
	if !ok {
		return 0
	}
	return int64(ru.Maxrss) * maxrssUnit
}

// signaledPipe dice se il processo è stato terminato da SIGPIPE.
func signaledPipe(ps *os.ProcessState) bool {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok {
		return ws.Signaled() && ws.Signal() == syscall.SIGPIPE
	}
	return false
}
