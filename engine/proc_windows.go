//go:build windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Su Windows ogni processo finisce in un job object: chiudendo il job
// (annullamento, timeout o fine del nodo) terminano anche i processi figli.
package engine

import (
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	jobsMu sync.Mutex
	jobs   = map[*exec.Cmd]windows.Handle{}
)

func setProcGroup(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		jobsMu.Lock()
		job, ok := jobs[cmd]
		jobsMu.Unlock()
		if ok {
			windows.TerminateJobObject(job, 1)
		}
		if cmd.Process != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

// afterStart assegna il processo appena avviato a un job object nuovo.
// I figli creati prima dell'assegnazione (pochi millisecondi) restano fuori.
func afterStart(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		windows.CloseHandle(job)
		return
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		windows.CloseHandle(job)
		return
	}
	jobsMu.Lock()
	jobs[cmd] = job
	jobsMu.Unlock()
}

// afterWait chiude il job: con KILL_ON_JOB_CLOSE termina i figli rimasti.
func afterWait(cmd *exec.Cmd) {
	jobsMu.Lock()
	job, ok := jobs[cmd]
	delete(jobs, cmd)
	jobsMu.Unlock()
	if ok {
		windows.CloseHandle(job)
	}
}

func signaledPipe(ps *os.ProcessState) bool { return false }

// Su Windows il limite di memoria è quello del job object del processo.
const memPollInterval = time.Second

const memSampling = false

func groupRSS(pid int) int64 { return 0 }
func selfRSS() int64         { return 0 }
func procHWM(pid int) int64  { return 0 }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		cmd.Process.Kill()
	}
}

func setJobMemory(cmd *exec.Cmd, limit int64) {
	jobsMu.Lock()
	job, ok := jobs[cmd]
	jobsMu.Unlock()
	if !ok {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	info.JobMemoryLimit = uintptr(limit)
	windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
}

// jobPeakMemory è il picco di memoria del job (da chiamare prima di afterWait).
func jobPeakMemory(cmd *exec.Cmd) int64 {
	jobsMu.Lock()
	job, ok := jobs[cmd]
	jobsMu.Unlock()
	if !ok {
		return 0
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	var ret uint32
	if err := windows.QueryInformationJobObject(job, int32(windows.JobObjectExtendedLimitInformation),
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &ret); err != nil {
		return 0
	}
	return int64(info.PeakJobMemoryUsed)
}

func maxRSS(ps *os.ProcessState) int64 { return 0 }
