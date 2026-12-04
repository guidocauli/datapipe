//go:build darwin

package i18n

import (
	"os/exec"
	"strings"
)

// Le app avviate dal Finder non hanno LANG: si chiede la lingua al sistema.
func systemLocales() []string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return nil
	}
	return []string{strings.TrimSpace(string(out))}
}
