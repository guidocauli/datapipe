//go:build !linux && !windows

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package engine

import (
	"bufio"
	"bytes"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const memPollInterval = 500 * time.Millisecond

// groupRSS somma la memoria residente dei processi del gruppo pgid (ps).
func groupRSS(pgid int) int64 {
	out, err := exec.Command("ps", "-A", "-o", "pgid=,rss=").Output()
	if err != nil {
		return 0
	}
	var total int64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		if g, _ := strconv.Atoi(f[0]); g == pgid {
			kb, _ := strconv.ParseInt(f[1], 10, 64)
			total += kb << 10
		}
	}
	return total
}

// selfRSS: il picco di PipeNode Studio (approssima la memoria ereditata dal figlio).
func selfRSS() int64 {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0
	}
	return int64(ru.Maxrss) * maxrssUnit
}

func procHWM(pid int) int64 { return 0 }

const memSampling = false
