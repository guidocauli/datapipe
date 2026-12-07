// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Git: storia di un file di pipeline, una sua versione passata, stato e commit.
// Usa il comando git di sistema.
package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// GitCommit è un commit che ha toccato il file.
type GitCommit struct {
	Hash    string
	Short   string
	Author  string
	Date    time.Time
	Subject string
}

func git(dir string, args ...string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New(i18n.T("eng.git.missing"))
	}
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", args[0], msg)
	}
	return out.String(), nil
}

// gitFile restituisce la radice del repository e il percorso del file
// relativo a essa (con le barre), o un errore se il file non è in un repository.
func gitFile(path string) (root, rel string, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	abs, _ = filepath.EvalSymlinks(abs)
	out, err := git(filepath.Dir(abs), "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", errors.New(i18n.T("eng.git.no_repo"))
	}
	root = strings.TrimSpace(out)
	if r, e := filepath.EvalSymlinks(root); e == nil {
		root = r
	}
	rel, err = filepath.Rel(root, abs)
	if err != nil {
		return "", "", err
	}
	return root, filepath.ToSlash(rel), nil
}

// GitInRepo indica se il file sta in un repository git.
func GitInRepo(path string) bool {
	_, _, err := gitFile(path)
	return err == nil
}

// GitLog elenca gli ultimi commit (max) che hanno toccato il file.
func GitLog(path string, max int) ([]GitCommit, error) {
	root, rel, err := gitFile(path)
	if err != nil {
		return nil, err
	}
	out, err := git(root, "log", "--follow", fmt.Sprintf("-n%d", max), "--format=%H%x1f%h%x1f%an%x1f%aI%x1f%s", "--", rel)
	if err != nil {
		return nil, err
	}
	var cs []GitCommit
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(l, "\x1f")
		if len(f) != 5 {
			continue
		}
		t, _ := time.Parse(time.RFC3339, f[3])
		cs = append(cs, GitCommit{Hash: f[0], Short: f[1], Author: f[2], Date: t, Subject: f[4]})
	}
	return cs, nil
}

// GitShow restituisce il contenuto del file a una revisione (HEAD, un hash…).
// Con --follow il file può avere avuto un altro nome: si cerca il percorso
// che aveva in quel commit.
func GitShow(path, rev string) ([]byte, error) {
	root, rel, err := gitFile(path)
	if err != nil {
		return nil, err
	}
	out, err := git(root, "show", rev+":"+rel)
	if err == nil {
		return []byte(out), nil
	}
	// nome precedente: il percorso del file in quel commit secondo --follow
	names, e := git(root, "log", "--follow", "--name-only", "--format=%H", "--", rel)
	if e == nil {
		full, _ := git(root, "rev-parse", rev)
		full = strings.TrimSpace(full)
		lines := strings.Split(names, "\n")
		for i, l := range lines {
			if strings.TrimSpace(l) == full {
				for _, n := range lines[i+1:] {
					if n = strings.TrimSpace(n); n != "" {
						if o, e := git(root, "show", rev+":"+n); e == nil {
							return []byte(o), nil
						}
						break
					}
				}
			}
		}
	}
	return nil, err
}

// GitLoad carica la pipeline del file a una revisione; la cartella resta
// quella attuale del file (per i percorsi relativi).
func GitLoad(path, rev string) (*Pipeline, error) {
	b, err := GitShow(path, rev)
	if err != nil {
		return nil, err
	}
	p, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s@%s: %w", filepath.Base(path), rev, err)
	}
	if abs, e := filepath.Abs(path); e == nil {
		p.Dir = filepath.Dir(abs)
	}
	return p, nil
}

// GitStatus descrive lo stato del file: "" (pulito), "modified", "untracked",
// "added", "deleted", ecc.; branch è il ramo attuale.
func GitStatus(path string) (status, branch string, err error) {
	root, rel, err := gitFile(path)
	if err != nil {
		return "", "", err
	}
	out, err := git(root, "status", "--porcelain=v1", "--branch", "--", rel)
	if err != nil {
		return "", "", err
	}
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "## "):
			branch = strings.TrimPrefix(l, "## ")
			if i := strings.Index(branch, "..."); i >= 0 {
				branch = branch[:i]
			}
			branch = strings.TrimPrefix(branch, "No commits yet on ")
		case strings.HasPrefix(l, "??"):
			status = "untracked"
		case len(l) >= 2:
			x, y := l[0], l[1]
			switch {
			case x == 'A':
				status = "added"
			case x == 'D' || y == 'D':
				status = "deleted"
			case x != ' ' || y != ' ':
				status = "modified"
			}
		}
	}
	return status, branch, nil
}

// GitCommitFile registra il file (e gli altri indicati, per esempio i
// lockfile) in un commit con il messaggio dato; restituisce l'hash breve.
func GitCommitFile(path, msg string, extra ...string) (string, error) {
	if strings.TrimSpace(msg) == "" {
		return "", errors.New(i18n.T("eng.git.no_message"))
	}
	root, rel, err := gitFile(path)
	if err != nil {
		return "", err
	}
	files := []string{rel}
	for _, e := range extra {
		if _, r, err := gitFile(e); err == nil {
			files = append(files, r)
		}
	}
	if _, err := git(root, append([]string{"add", "--"}, files...)...); err != nil {
		return "", err
	}
	if _, err := git(root, append([]string{"commit", "-q", "-m", msg, "--"}, files...)...); err != nil {
		return "", err
	}
	out, err := git(root, "rev-parse", "--short", "HEAD")
	return strings.TrimSpace(out), err
}

// GitCompanions: i file che vanno nel commit insieme alla pipeline (ambienti
// conda dei nodi e i loro lockfile, se esistono).
func GitCompanions(path string) []string {
	p, err := Load(path)
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, n := range p.Nodes {
		if n.Conda == "" || strings.Contains(n.Conda, "{") {
			continue
		}
		yml := n.Conda
		if !filepath.IsAbs(yml) {
			yml = filepath.Join(p.Dir, yml)
		}
		cands, _ := filepath.Glob(strings.TrimSuffix(yml, filepath.Ext(yml)) + ".*.lock")
		for _, f := range append([]string{yml}, cands...) {
			if !seen[f] {
				if _, err := os.Stat(f); err == nil {
					seen[f] = true
					out = append(out, f)
				}
			}
		}
	}
	return out
}
