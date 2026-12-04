//go:build windows

package i18n

import "golang.org/x/sys/windows"

func systemLocales() []string {
	l, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return l
}
