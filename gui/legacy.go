//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Impostazioni dell'interfaccia di DataPipe, il nome precedente: al primo
// avvio di PipeNode Studio le preferenze (lingua, dimensione, contrasto,
// tutorial già proposto…) si copiano dall'identificativo vecchio.
package gui

import (
	"os"
	"path/filepath"
	"runtime"
)

const (
	appID       = "it.guidocauli.pns"
	legacyAppID = "it.guidocauli.datapipe"
)

// fyneConfigRoot è la cartella in cui Fyne tiene le preferenze delle app.
func fyneConfigRoot() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Preferences", "fyne")
	case "windows":
		return filepath.Join(home, "AppData", "Roaming", "fyne")
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "fyne")
}

// migrateLegacyPrefs copia le preferenze di DataPipe se PipeNode Studio non ne ha.
func migrateLegacyPrefs(root string) bool {
	if root == "" {
		return false
	}
	dst := filepath.Join(root, appID, "preferences.json")
	if _, err := os.Stat(dst); err == nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(root, legacyAppID, "preferences.json"))
	if err != nil {
		return false
	}
	if os.MkdirAll(filepath.Dir(dst), 0o700) != nil {
		return false
	}
	return os.WriteFile(dst, b, 0o600) == nil
}
