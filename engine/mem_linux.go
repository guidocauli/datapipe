// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const memPollInterval = 200 * time.Millisecond

var pageSize = int64(os.Getpagesize())

// groupRSS somma la memoria residente dei processi del gruppo pgid (/proc).
func groupRSS(pgid int) int64 {
	var total int64
	dirs, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, f := range dirs {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		// dopo il nome del comando, tra parentesi, i campi sono separati da spazi
		i := bytes.LastIndexByte(b, ')')
		if i < 0 {
			continue
		}
		fields := bytes.Fields(b[i+1:])
		// campi dal 3 (stato): pgrp è il 5, rss il 24
		if len(fields) < 22 {
			continue
		}
		if g, _ := strconv.Atoi(string(fields[2])); g != pgid {
			continue
		}
		rss, _ := strconv.ParseInt(string(fields[21]), 10, 64)
		total += rss * pageSize
	}
	return total
}

// selfRSS è la memoria residente attuale di PipeNode Studio: dopo vfork il figlio la
// eredita nel suo ru_maxrss, che sotto questa soglia non dice niente.
func selfRSS() int64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	f := bytes.Fields(b)
	if len(f) < 2 {
		return 0
	}
	n, _ := strconv.ParseInt(string(f[1]), 10, 64)
	return n * pageSize
}

// procHWM è il picco di memoria residente di un processo vivo (VmHWM).
func procHWM(pid int) int64 {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	i := bytes.Index(b, []byte("VmHWM:"))
	if i < 0 {
		return 0
	}
	f := bytes.Fields(b[i+6:])
	if len(f) == 0 {
		return 0
	}
	kb, _ := strconv.ParseInt(string(f[0]), 10, 64)
	return kb << 10
}

// memSampling: il picco di memoria del profilo si legge da /proc anche senza limite.
const memSampling = true
