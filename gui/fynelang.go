//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Testi interni di Fyne (Sì/No dei dialoghi di conferma, Apri/Salva/Annulla
// delle finestre dei file, menu del tasto destro…) nella lingua scelta per
// PipeNode Studio. Fyne li sceglie dalla lingua del sistema e non ha l'italiano:
// le traduzioni della lingua dell'interfaccia si registrano anche sotto la
// lingua del sistema, così valgono qualunque sia il sistema.
package gui

import (
	"encoding/json"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"

	"github.com/guidocauli/pipenode-studio/i18n"
)

var fyneStrings = map[string]map[string]any{
	i18n.Italian: {
		"Advanced": "Avanzate", "Cancel": "Annulla", "Confirm": "Conferma", "Copy": "Copia",
		"Create Folder": "Crea cartella", "Cut": "Taglia", "Enter filename": "Nome del file",
		"Error": "Errore", "Favourites": "Preferiti", "File": "File", "Folder": "Cartella",
		"New Folder": "Nuova cartella", "No": "No", "OK": "OK", "Open": "Apri", "Paste": "Incolla",
		"Quit": "Esci", "Redo": "Ripeti", "Save": "Salva", "Select all": "Seleziona tutto",
		"Show Hidden Files": "Mostra i file nascosti", "Undo": "Annulla", "Yes": "Sì",
		"(Parent)": "(Cartella superiore)", "(Select one)": "(Scegli)",
		"file.name": map[string]string{"other": "Nome"}, "file.parent": map[string]string{"other": "Cartella superiore"},
		"monday": "lunedì", "tuesday": "martedì", "wednesday": "mercoledì", "thursday": "giovedì",
		"friday": "venerdì", "saturday": "sabato", "sunday": "domenica",
		"monday.short": "lun", "tuesday.short": "mar", "wednesday.short": "mer", "thursday.short": "gio",
		"friday.short": "ven", "saturday.short": "sab", "sunday.short": "dom",
	},
	i18n.English: {
		"Advanced": "Advanced", "Cancel": "Cancel", "Confirm": "Confirm", "Copy": "Copy",
		"Create Folder": "Create Folder", "Cut": "Cut", "Enter filename": "Enter filename",
		"Error": "Error", "Favourites": "Favourites", "File": "File", "Folder": "Folder",
		"New Folder": "New Folder", "No": "No", "OK": "OK", "Open": "Open", "Paste": "Paste",
		"Quit": "Quit", "Redo": "Redo", "Save": "Save", "Select all": "Select all",
		"Show Hidden Files": "Show Hidden Files", "Undo": "Undo", "Yes": "Yes",
		"(Parent)": "(Parent)", "(Select one)": "(Select one)",
		"file.name": map[string]string{"other": "Name"}, "file.parent": map[string]string{"other": "Parent"},
		"monday": "Monday", "tuesday": "Tuesday", "wednesday": "Wednesday", "thursday": "Thursday",
		"friday": "Friday", "saturday": "Saturday", "sunday": "Sunday",
		"monday.short": "Mon", "tuesday.short": "Tue", "wednesday.short": "Wed", "thursday.short": "Thu",
		"friday.short": "Fri", "saturday.short": "Sat", "sunday.short": "Sun",
	},
}

// syncFyneLang porta i testi di Fyne nella lingua dell'interfaccia.
func syncFyneLang() {
	m, ok := fyneStrings[i18n.Lang()]
	if !ok {
		m = fyneStrings[i18n.English]
	}
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	for _, l := range []fyne.Locale{lang.SystemLocale(), fyne.Locale(i18n.Lang())} {
		if err := lang.AddTranslationsForLocale(data, l); err != nil {
			fyne.LogError("translations for "+l.String(), err)
		}
	}
}
