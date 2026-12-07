// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Programmi disponibili nel PATH, per l'autocompletamento.
package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

var (
	pathOnce  sync.Once
	pathProgs []string
	verMu     sync.Mutex
	verCache  = map[string]string{}
)

// PathPrograms elenca, una volta per processo, gli eseguibili trovati nel PATH.
func PathPrograms() []string {
	pathOnce.Do(func() {
		seen := map[string]bool{}
		exts := []string{""}
		if runtime.GOOS == "windows" {
			exts = []string{".exe", ".bat", ".cmd", ".com"}
		}
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				if runtime.GOOS == "windows" {
					ext := strings.ToLower(filepath.Ext(name))
					ok := false
					for _, x := range exts {
						if ext == x {
							ok = true
						}
					}
					if !ok {
						continue
					}
					name = strings.TrimSuffix(name, filepath.Ext(name))
				} else {
					info, err := e.Info()
					if err != nil || info.Mode()&0o111 == 0 {
						continue
					}
				}
				if !seen[name] {
					seen[name] = true
					pathProgs = append(pathProgs, name)
				}
			}
		}
		sort.Strings(pathProgs)
	})
	return pathProgs
}

// MatchPrograms restituisce fino a max programmi che iniziano con prefix
// (poi quelli che lo contengono).
func MatchPrograms(prefix string, max int) []string {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	var starts, contains []string
	for _, p := range PathPrograms() {
		lp := strings.ToLower(p)
		switch {
		case strings.HasPrefix(lp, prefix):
			starts = append(starts, p)
		case prefix != "" && strings.Contains(lp, prefix):
			contains = append(contains, p)
		}
	}
	// I nomi più corti prima: "grep" prima di "gregorio".
	byLen := func(l []string) {
		sort.SliceStable(l, func(i, j int) bool {
			if len(l[i]) != len(l[j]) {
				return len(l[i]) < len(l[j])
			}
			return l[i] < l[j]
		})
	}
	byLen(starts)
	byLen(contains)
	out := append(starts, contains...)
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// ProgramInfo restituisce percorso e versione di un programma (versione in cache).
func ProgramInfo(name string) (path, version string, ok bool) {
	p, err := exec.LookPath(strings.TrimSpace(name))
	if err != nil {
		return "", "", false
	}
	verMu.Lock()
	v, cached := verCache[p]
	verMu.Unlock()
	if !cached {
		v = toolVersion(p)
		verMu.Lock()
		verCache[p] = v
		verMu.Unlock()
	}
	return p, v, true
}
