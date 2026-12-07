// PipeNode Studio — Guido Cauli
//
// Editor web: export verso Galaxy (anteprima, archivio zip, invio al server).
package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

type galaxyReq struct {
	Pipeline *engine.Pipeline `json:"pipeline"`
	URL      string           `json:"url"`
	Wrappers bool             `json:"wrappers"`
	Key      string           `json:"key"`      // solo per l'invio
	SaveKey  bool             `json:"save_key"` // salva la chiave nel portachiavi
}

// Tool dei server già letti (la cache su disco evita richieste ripetute).
var gxTools struct {
	sync.Mutex
	m map[string]*engine.GalaxyToolIndex
}

func galaxyIndexFor(u string) (*engine.GalaxyToolIndex, string, error) {
	u, err := engine.NormalizeGalaxyURL(u)
	if err != nil {
		return nil, "", err
	}
	gxTools.Lock()
	idx := gxTools.m[u]
	gxTools.Unlock()
	if idx != nil {
		return idx, "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	idx, err = engine.FetchGalaxyTools(ctx, u, false)
	if err != nil {
		if u == engine.DefaultGalaxyURL {
			return engine.DefaultGalaxyTools(), i18n.T("gui.galaxy.default_list", err), nil
		}
		return nil, "", err
	}
	gxTools.Lock()
	if gxTools.m == nil {
		gxTools.m = map[string]*engine.GalaxyToolIndex{}
	}
	gxTools.m[u] = idx
	gxTools.Unlock()
	return idx, "", nil
}

func (s *server) galaxyExport(w http.ResponseWriter, r *http.Request) (*galaxyReq, *engine.GalaxyExport, *engine.GalaxyToolIndex, string, bool) {
	var req galaxyReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil || req.Pipeline == nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return nil, nil, nil, "", false
	}
	s.fixDir(req.Pipeline)
	idx, note, err := galaxyIndexFor(req.URL)
	if err != nil {
		jsonErr(w, http.StatusBadGateway, err.Error())
		return nil, nil, nil, "", false
	}
	ex, err := engine.ExportGalaxy(req.Pipeline, engine.GalaxyOptions{Tools: idx, Wrappers: req.Wrappers})
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return nil, nil, nil, "", false
	}
	return &req, ex, idx, note, true
}

// handleGalaxyExport: anteprima (rapporto e workflow) e archivio zip.
func (s *server) handleGalaxyExport(w http.ResponseWriter, r *http.Request) {
	req, ex, idx, note, ok := s.galaxyExport(w, r)
	if !ok {
		return
	}
	name := "pipeline"
	if req.Pipeline.Name != "" {
		name = strings.Trim(strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
				return c
			}
			return '-'
		}, req.Pipeline.Name), "-")
	}
	zip, err := engine.ZipGalaxy(ex, name+"-galaxy")
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{
		"workflow": string(ex.Workflow), "report": ex.Report(), "ok": ex.OK, "note": note,
		"wrappers": len(ex.Wrappers), "zip": zip, "zip_name": name + "-galaxy.zip",
		"server": idx.URL, "has_key": engine.GalaxyKey(idx.URL) != "",
	})
}

// handleGalaxyPush importa il workflow nel server.
func (s *server) handleGalaxyPush(w http.ResponseWriter, r *http.Request) {
	req, ex, idx, _, ok := s.galaxyExport(w, r)
	if !ok {
		return
	}
	if !ex.OK {
		jsonErr(w, http.StatusBadRequest, i18n.T("cli.galaxy.no_push_incomplete"))
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" {
		key = engine.GalaxyKey(idx.URL)
	} else if req.SaveKey {
		if err := engine.SetGalaxyKey(idx.URL, key); err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	res, err := engine.PushGalaxy(ctx, idx.URL, key, ex.Workflow)
	if err != nil {
		jsonErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, map[string]any{"url": res.URL, "id": res.ID, "wrappers": len(ex.Wrappers)})
}

func (s *server) handleGalaxyServers(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var list []engine.GalaxyServer
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&list); err != nil {
			jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
			return
		}
		if err := engine.SaveGalaxyServers(list); err != nil {
			jsonErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	type srv struct {
		engine.GalaxyServer
		HasKey bool `json:"has_key"`
	}
	var out []srv
	for _, g := range engine.GalaxyServers() {
		out = append(out, srv{g, engine.GalaxyKey(g.URL) != ""})
	}
	writeJSON(w, out)
}
