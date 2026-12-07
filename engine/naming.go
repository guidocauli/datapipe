// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Nomi del programma e compatibilità con DataPipe, il nome precedente: le
// cartelle, le variabili d'ambiente e i file scritti dalle versioni fino
// alla 2026.12.5 continuano a funzionare senza doverli spostare.
package engine

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// AppName è il nome del programma nei testi e nei metadati.
	AppName = "PipeNode Studio"
	// CommandName è il nome dell'eseguibile, delle cartelle e dei pacchetti.
	CommandName = "pipenode"
	// StateDirName è la cartella di stato accanto alla pipeline (storico, cluster, congelati).
	StateDirName = ".pipenode"

	legacyName     = "datapipe"
	legacyStateDir = ".datapipe"
	envPrefix      = "PNS_"
	legacyEnv      = "DATAPIPE_"
)

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// AppDir è la cartella del programma dentro base (configurazione, cache):
// base/pipenode, oppure base/datapipe se c'è solo quella di DataPipe.
func AppDir(base string) string {
	dir := filepath.Join(base, CommandName)
	if old := filepath.Join(base, legacyName); !dirExists(dir) && dirExists(old) {
		return old
	}
	return dir
}

// StateDir è la cartella di stato di una pipeline: dir/.pipenode, oppure
// dir/.datapipe se c'è solo quella di DataPipe.
func StateDir(dir string) string {
	d := filepath.Join(dir, StateDirName)
	if old := filepath.Join(dir, legacyStateDir); !dirExists(d) && dirExists(old) {
		return old
	}
	return d
}

// stateDirs sono tutte le cartelle di stato presenti, la nuova per prima.
func stateDirs(dir string) []string {
	var out []string
	for _, n := range []string{StateDirName, legacyStateDir} {
		if p := filepath.Join(dir, n); dirExists(p) {
			out = append(out, p)
		}
	}
	return out
}

// LegacyEnv copia le variabili DATAPIPE_* nelle PNS_* che mancano: gli script
// e le configurazioni scritti per DataPipe valgono ancora.
func LegacyEnv() {
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(k, legacyEnv) {
			continue
		}
		nk := envPrefix + strings.TrimPrefix(k, legacyEnv)
		if _, set := os.LookupEnv(nk); !set {
			os.Setenv(nk, v)
		}
	}
}

// cpusEnv sono le variabili con i core concessi a un nodo: PNS_CPUS e, per
// gli script scritti per DataPipe, DATAPIPE_CPUS.
func cpusEnv(n int) []string {
	s := strconv.Itoa(n)
	return []string{envPrefix + "CPUS=" + s, legacyEnv + "CPUS=" + s}
}
