// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Sweep di parametri: la pipeline gira con più valori di una variabile.
package engine

import (
	"errors"
	"github.com/guidocauli/pipenode-studio/i18n"

	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

type SweepRun struct {
	Value   string
	Results map[string]Result
	Err     error
}

// ParseValues accetta "5,10,20" oppure "min:max:passo".
func ParseValues(spec string) ([]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New(i18n.T("eng.sweep.no_values"))
	}
	if strings.Count(spec, ":") == 2 && !strings.Contains(spec, ",") {
		parts := strings.Split(spec, ":")
		var f [3]float64
		for i, p := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil {
				return nil, fmt.Errorf(i18n.T("eng.sweep.bad_range"), spec)
			}
			f[i] = v
		}
		if f[2] <= 0 || f[1] < f[0] {
			return nil, errors.New(i18n.T("eng.sweep.bad_range2"))
		}
		var out []string
		for v := f[0]; v <= f[1]+1e-9; v += f[2] {
			out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
			if len(out) > 200 {
				return nil, errors.New(i18n.T("eng.sweep.too_many"))
			}
		}
		return out, nil
	}
	var out []string
	for _, v := range strings.Split(spec, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	if len(out) > 200 {
		return nil, errors.New(i18n.T("eng.sweep.too_many"))
	}
	return out, nil
}

// Sweep esegue la pipeline una volta per valore della variabile, più valori
// insieme se ci sono core liberi. Tutte le esecuzioni condividono pool di CPU e
// cache: i nodi che non dipendono dalla variabile si calcolano una volta sola.
// progress riceve l'indice del valore (i risultati possono arrivare in disordine).
func Sweep(ctx context.Context, p *Pipeline, varName string, values []string, opt Options, progress func(i int, run SweepRun)) []SweepRun {
	if opt.Cache == nil {
		opt.Cache = NewCache(0)
	}
	if opt.Pool == nil {
		n := opt.Parallel
		if n <= 0 && p.Settings != nil {
			n = p.Settings.MaxCPUs
		}
		opt.Pool = NewCPUPool(n)
	}
	jobs := opt.Pool.Total() / 2
	if jobs < 1 {
		jobs = 1
	}
	if jobs > len(values) {
		jobs = len(values)
	}
	runs := make([]SweepRun, len(values))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, jobs)
	for i, v := range values {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(i int, v string) {
			defer wg.Done()
			defer func() { <-sem }()
			cp := *p
			cp.Vars = append([]Var(nil), p.Vars...)
			found := false
			for k := range cp.Vars {
				if cp.Vars[k].Name == varName {
					cp.Vars[k].Value, found = v, true
				}
			}
			if !found {
				cp.Vars = append(cp.Vars, Var{Name: varName, Value: v})
			}
			outs, err := Run(ctx, &cp, opt, nil)
			run := SweepRun{Value: v, Results: map[string]Result{}, Err: err}
			for id, oc := range outs {
				run.Results[id] = oc.Result
			}
			runs[i] = run
			if progress != nil {
				mu.Lock()
				progress(i, run)
				mu.Unlock()
			}
		}(i, v)
	}
	wg.Wait()
	return runs
}
