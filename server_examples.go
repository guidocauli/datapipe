// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Editor web: "Apri esempio…". GET /api/examples elenca gli esempi
// incorporati nella lingua dell'interfaccia; POST /api/examples/open li copia
// nella cartella dell'utente (~/PipeNodeStudio/examples, i file già presenti
// restano salvo restore) e restituisce la pipeline copiata.

package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/examples"
	"github.com/guidocauli/pipenode-studio/i18n"
)

func (s *server) handleExamples(w http.ResponseWriter, r *http.Request) {
	dir, err := examples.UserDir()
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = i18n.Lang()
	}
	groups := map[string]string{}
	for g, k := range exampleGroupKeys {
		groups[g] = i18n.In(lang, k)
	}
	writeJSON(w, map[string]any{"dir": dir, "examples": examples.List(lang), "groups": groups})
}

func (s *server) handleExampleOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, http.StatusMethodNotAllowed, i18n.T("srv.err.request"))
		return
	}
	var req struct {
		Path    string `json:"path"`
		Restore bool   `json:"restore"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return
	}
	ex, ok := examples.Find(req.Path)
	if !ok || ex.Path != req.Path {
		jsonErr(w, http.StatusNotFound, i18n.T("cli.examples.unknown", req.Path))
		return
	}
	path, err := examples.Open(ex, req.Restore)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p, err := engine.Load(path)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"pipeline": p, "path": path, "programs": p.Programs()})
}
