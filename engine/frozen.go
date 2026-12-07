// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Output congelati: un nodo congelato restituisce i dati salvati senza rieseguire.
package engine

import (
	"errors"
	"github.com/guidocauli/pipenode-studio/i18n"

	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type FrozenMeta struct {
	Node   string    `json:"node"`
	Mode   string    `json:"mode"`
	Sample bool      `json:"sample"`
	Code   int       `json:"exit_code"`
	At     time.Time `json:"at"`
	Ports  []string  `json:"ports"`
}

// FrozenPath è il file predefinito per i dati congelati di un nodo.
func FrozenPath(nodeID string) string {
	return filepath.Join(".pipenode", "frozen", nodeID+".out")
}

// Freeze salva le uscite di oc per il nodo n nella cartella della pipeline e lo
// marca come congelato.
func (p *Pipeline) Freeze(n *Node, oc *Outcome) error {
	if oc == nil || oc.Result.Status != StOK {
		return errors.New(i18n.T("eng.frozen.only_ok"))
	}
	if oc.Outputs["out"] == nil && oc.Outputs["true"] == nil && oc.Outputs["false"] == nil {
		return errors.New(i18n.T("eng.frozen.streamed"))
	}
	rel := FrozenPath(n.ID)
	base := filepath.Join(p.Dir, rel)
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		return err
	}
	meta := FrozenMeta{Node: n.ID, Mode: oc.Result.Mode, Code: oc.Result.ExitCode, At: time.Now()}
	for port, pk := range oc.Outputs {
		if pk == nil {
			continue
		}
		meta.Sample = meta.Sample || pk.Sample
		meta.Ports = append(meta.Ports, port)
		f := base
		if port != "out" {
			f = base[:len(base)-len(".out")] + "." + port
		}
		if err := pk.WriteFile(f); err != nil {
			return err
		}
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(base[:len(base)-len(".out")]+".json", b, 0o644); err != nil {
		return err
	}
	n.Frozen = true
	n.FrozenFile = filepath.ToSlash(rel)
	return nil
}

// Unfreeze toglie il congelamento e cancella i dati salvati.
func (p *Pipeline) Unfreeze(n *Node) {
	if n.FrozenFile != "" {
		base := filepath.Join(p.Dir, filepath.FromSlash(n.FrozenFile))
		stem := base[:len(base)-len(filepath.Ext(base))]
		for _, f := range []string{base, stem + ".json", stem + ".err", stem + ".true", stem + ".false"} {
			os.Remove(f)
		}
	}
	n.Frozen = false
	n.FrozenFile = ""
}

func (r *Runner) frozenOutcome(n *Node) *Outcome {
	rel := n.FrozenFile
	if rel == "" {
		rel = FrozenPath(n.ID)
	}
	base := r.resolvePath(filepath.FromSlash(rel))
	stem := base[:len(base)-len(filepath.Ext(base))]
	var meta FrozenMeta
	if b, err := os.ReadFile(stem + ".json"); err == nil {
		json.Unmarshal(b, &meta)
	}
	if len(meta.Ports) == 0 {
		meta.Ports = []string{"out"}
	}
	outs := map[string]*Packet{}
	res := Result{Status: StOK, ExitCode: meta.Code, Sample: meta.Sample}
	for _, port := range meta.Ports {
		f := base
		if port != "out" {
			f = stem + "." + port
		}
		st, err := os.Stat(f)
		if err != nil {
			return fail(i18n.T("eng.frozen.missing") + err.Error())
		}
		var pk *Packet
		if st.Size() > int64(SpoolThreshold) {
			pk = &Packet{File: f, Size: st.Size()}
		} else {
			b, err := os.ReadFile(f)
			if err != nil {
				return fail(err.Error())
			}
			pk = &Packet{Data: b}
		}
		pk.Code, pk.Sample = meta.Code, meta.Sample
		outs[port] = pk
		switch port {
		case "out", "true", "false":
			res.Out = previewPacket(pk)
		case "err":
			res.Err = previewPacket(pk)
		}
		if port == "true" || port == "false" {
			res.Branch = port
		}
	}
	res.Message = i18n.T("eng.msg.frozen")
	if !meta.At.IsZero() {
		res.Message += i18n.T("eng.frozen.on") + meta.At.Format("02/01 15:04")
	}
	if meta.Sample && r.opt.Mode == ModeFull {
		res.Message += i18n.T("eng.frozen.sample_warn")
	}
	res.Active = map[string]bool{}
	for k := range outs {
		res.Active[k] = true
	}
	return &Outcome{Result: res, Outputs: outs}
}
