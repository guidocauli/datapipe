//go:build darwin

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// fixPath: un'app avviata dal Finder riceve un PATH minimo
// (/usr/bin:/bin:/usr/sbin:/sbin) e non troverebbe i programmi di Homebrew o
// di MacPorts. Si legge il PATH della shell di login dell'utente; se non
// riesce, si aggiungono le cartelle più comuni.
func fixPath() {
	if os.Getenv("TERM") != "" {
		return // avviato da terminale: il PATH è già quello dell'utente
	}
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sh, "-l", "-c", `printf %s "$PATH"`).Output()
	if p := strings.TrimSpace(string(out)); err == nil && strings.Contains(p, "/") {
		os.Setenv("PATH", p)
		return
	}
	path := os.Getenv("PATH")
	for _, d := range []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin", "/opt/local/bin"} {
		if !strings.Contains(":"+path+":", ":"+d+":") {
			path += ":" + d
		}
	}
	os.Setenv("PATH", path)
}
