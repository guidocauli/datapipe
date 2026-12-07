// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Editor nel browser: moduli, parametri delle sotto-pipeline, confronto tra
// versioni e git.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/guidocauli/pipenode-studio/engine"
	"github.com/guidocauli/pipenode-studio/i18n"
)

type collabReq struct {
	Pipeline *engine.Pipeline `json:"pipeline"`
	Path     string           `json:"path"`    // file della pipeline aperta
	Ref      string           `json:"ref"`     // riferimento della sotto-pipeline
	Against  string           `json:"against"` // confronto: "saved", una revisione git o un file
	Message  string           `json:"message"`
	Dir      string           `json:"dir"`
	// pubblicazione di un modulo
	Dry     bool   `json:"dry"`
	Lib     string `json:"lib"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (s *server) collabRequest(w http.ResponseWriter, r *http.Request) (*collabReq, bool) {
	var req collabReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil {
		jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		return nil, false
	}
	if req.Path != "" {
		req.Path = expandHome(req.Path)
		if !filepath.IsAbs(req.Path) {
			req.Path = filepath.Join(s.cwd, req.Path)
		}
	}
	if req.Dir == "" {
		req.Dir = s.cwd
		if req.Pipeline != nil && req.Pipeline.Dir != "" {
			req.Dir = req.Pipeline.Dir
		}
	}
	return &req, true
}

type moduleJSON struct {
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Path        string       `json:"path"`
	Params      []engine.Var `json:"params"`
}

// handleModules elenca i moduli visibili dalla cartella della pipeline.
func (s *server) handleModules(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok {
		return
	}
	out := []moduleJSON{}
	for _, m := range engine.ListModules(req.Dir) {
		out = append(out, moduleJSON{Name: m.Name, Version: m.Version, Title: m.Title, Description: m.Description, Path: m.Path, Params: m.Params})
	}
	writeJSON(w, map[string]interface{}{"modules": out, "dirs": engine.ModuleDirs(req.Dir)})
}

// handleSubInfo risolve il riferimento di una sotto-pipeline: file, versione,
// descrizione e parametri (o l'errore).
func (s *server) handleSubInfo(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok {
		return
	}
	path, err := engine.ResolveSub(req.Ref, req.Dir)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	sub, err := engine.Load(path)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	params := []engine.Var{}
	for _, v := range sub.Vars {
		if !v.Secret {
			params = append(params, v)
		}
	}
	writeJSON(w, map[string]interface{}{"path": path, "version": sub.ModVersion, "name": sub.Name,
		"description": sub.Description, "module": engine.IsModuleRef(req.Ref), "typed": sub.Typed(), "params": params})
}

// handleDiff confronta la pipeline dell'editor con il file salvato, una
// revisione git del file o un altro file.
func (s *server) handleDiff(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok || req.Pipeline == nil {
		if ok {
			jsonErr(w, http.StatusBadRequest, i18n.T("srv.err.request"))
		}
		return
	}
	var old *engine.Pipeline
	var err error
	label := req.Against
	switch {
	case req.Against == "saved":
		old, err = engine.Load(req.Path)
		label = filepath.Base(req.Path)
	case strings.HasSuffix(req.Against, ".yaml") || strings.HasSuffix(req.Against, ".yml"):
		f := expandHome(req.Against)
		if !filepath.IsAbs(f) {
			f = filepath.Join(s.cwd, f)
		}
		old, err = engine.Load(f)
	default:
		old, err = engine.GitLoad(req.Path, req.Against)
		label = filepath.Base(req.Path) + "@" + req.Against
	}
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	d := engine.DiffPipelines(old, req.Pipeline)
	writeJSON(w, map[string]interface{}{"text": engine.FormatPipelineDiff(d, label, i18n.T("gui.diff.current"), true),
		"nodes": d.NodeKinds(), "count": d.Count(), "removed": removedNodes(d)})
}

func removedNodes(d *engine.PipelineDiff) []string {
	out := []string{}
	for _, c := range d.Nodes {
		if c.Kind == engine.DiffRemoved {
			out = append(out, c.ID)
		}
	}
	return out
}

type commitJSON struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

// handleGitLog: stato git e commit del file della pipeline.
func (s *server) handleGitLog(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok {
		return
	}
	st, branch, err := engine.GitStatus(req.Path)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	cs, err := engine.GitLog(req.Path, 200)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	out := []commitJSON{}
	for _, c := range cs {
		out = append(out, commitJSON{c.Hash, c.Short, c.Author, c.Date.Local().Format("2006-01-02 15:04"), c.Subject})
	}
	status := ""
	if st != "" {
		status = i18n.T("eng.git.status." + st)
	}
	writeJSON(w, map[string]interface{}{"branch": branch, "status": status, "commits": out})
}

// handleGitCommit registra il file salvato (con gli ambienti conda dei nodi).
func (s *server) handleGitCommit(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok {
		return
	}
	h, err := engine.GitCommitFile(req.Path, req.Message, engine.GitCompanions(req.Path)...)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]string{"hash": h})
}

// handleGitShow restituisce la pipeline di una revisione (per ripristinarla).
func (s *server) handleGitShow(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok {
		return
	}
	p, err := engine.GitLoad(req.Path, req.Against)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"pipeline": p, "programs": p.Programs()})
}

// handleModulePublish pubblica il file salvato come versione di un modulo;
// con dry restituisce solo le librerie e il nome e la versione proposti.
func (s *server) handleModulePublish(w http.ResponseWriter, r *http.Request) {
	req, ok := s.collabRequest(w, r)
	if !ok {
		return
	}
	p, err := engine.Load(req.Path)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Dry {
		user := engine.UserModulesDir()
		libs := []string{user}
		for _, l := range engine.ModuleDirs(p.Dir) {
			if l != user {
				if st, err := os.Stat(l); err == nil && st.IsDir() {
					libs = append(libs, l)
				}
			}
		}
		name := engine.ModuleName(p, req.Path)
		ver := p.ModVersion
		if last := engine.LatestModuleVersion(user, name); last != "" {
			ver = engine.BumpVersion(last, "patch")
		} else if ver == "" {
			ver = "1.0.0"
		}
		writeJSON(w, map[string]interface{}{"libs": libs, "name": name, "version": ver})
		return
	}
	dest, copied, err := engine.PublishModule(req.Path, req.Lib, req.Name, req.Version)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	msg := fmt.Sprintf(i18n.T("cli.module.published"), req.Name, req.Version, dest)
	if len(copied) > 0 {
		msg += "\n\n" + i18n.T("gui.module.copied") + "\n  " + strings.Join(copied, "\n  ")
	}
	msg += "\n\n" + fmt.Sprintf(i18n.T("cli.module.use"), engine.ModulePrefix+req.Name+"@"+req.Version, engine.ModulePrefix+req.Name+"@^"+req.Version)
	writeJSON(w, map[string]string{"message": msg, "dest": dest})
}
