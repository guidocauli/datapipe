// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// "pipenode lock": fissa le versioni dell'ambiente di ogni nodo. Per gli
// ambienti conda rigenera il lockfile della piattaforma; per i container
// sostituisce il tag dell'immagine con il suo digest (immagine:tag@sha256:…),
// così il run usa sempre la stessa immagine anche se il tag viene spostato.
package engine

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// LockResult descrive cosa ha fissato LockPipeline.
type LockResult struct {
	Lockfiles []string          // lockfile conda scritti
	Pinned    map[string]string // nodo -> immagine con digest
	Errors    []string
}

// LockPipeline fissa ambienti conda e immagini dei container della pipeline.
// Le immagini fissate si scrivono nei nodi: la pipeline va poi salvata.
func LockPipeline(ctx context.Context, p *Pipeline, progress func(string)) LockResult {
	res := LockResult{Pinned: map[string]string{}}
	r := &Runner{p: p, vars: map[string]string{}}
	for _, v := range p.Vars {
		r.vars[v.Name] = v.Value
	}
	done := map[string]bool{}
	for _, n := range p.Nodes {
		if ctx.Err() != nil {
			break
		}
		switch {
		case n.Conda != "":
			env := r.resolvePath(r.subst(n.Conda, nil))
			if done[env] {
				continue
			}
			done[env] = true
			if progress != nil {
				progress(fmt.Sprintf(i18n.T("eng.lock.conda"), n.Conda))
			}
			lock, err := LockCondaEnv(ctx, env)
			if err != nil {
				res.Errors = append(res.Errors, n.Name()+": "+err.Error())
				continue
			}
			res.Lockfiles = append(res.Lockfiles, lock)
		case n.Container != "" && !strings.Contains(n.Container, "@sha256:"):
			if progress != nil {
				progress(fmt.Sprintf(i18n.T("eng.lock.image"), n.Container))
			}
			ref, err := PinImage(ctx, n)
			if err != nil {
				res.Errors = append(res.Errors, n.Name()+": "+err.Error())
				continue
			}
			n.Container = ref
			res.Pinned[n.ID] = ref
		}
	}
	return res
}

// PinImage scarica l'immagine del nodo e restituisce il riferimento con digest.
func PinImage(ctx context.Context, n *Node) (string, error) {
	rt, err := ContainerRuntime(n)
	if err != nil {
		return "", err
	}
	img := n.Container
	if out, err := exec.CommandContext(ctx, rt, "pull", img).CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s pull: %s", rt, lastLines(string(out), 3))
	}
	out, err := exec.CommandContext(ctx, rt, "image", "inspect", "--format", "{{index .RepoDigests 0}}", img).Output()
	if err != nil {
		return "", fmt.Errorf("%s image inspect: %v", rt, err)
	}
	d := strings.TrimSpace(string(out))
	i := strings.Index(d, "@sha256:")
	if i < 0 {
		return "", fmt.Errorf(i18n.T("eng.lock.no_digest"), img)
	}
	return img + d[i:], nil
}
