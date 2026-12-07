// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Pool di CPU: ogni nodo prenota i core che usa; quando i core liberi non
// bastano per tutti, passa prima chi sta sul percorso critico.
package engine

import (
	"context"
	"runtime"
	"sort"
	"sync"
)

type CPUPool struct {
	mu      sync.Mutex
	total   int
	free    int
	waiters []*cpuWaiter
	seq     int
}

type cpuWaiter struct {
	need, prio, seq int
	ch              chan struct{}
}

// NewCPUPool crea un pool con n core (0 = tutti quelli della macchina).
func NewCPUPool(n int) *CPUPool {
	if n <= 0 {
		n = runtime.NumCPU()
	}
	return &CPUPool{total: n, free: n}
}

func (p *CPUPool) Total() int { return p.total }

// InUse restituisce i core prenotati in questo momento.
func (p *CPUPool) InUse() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.total - p.free
}

// clamp limita una richiesta alle dimensioni del pool.
func (p *CPUPool) clamp(need int) int {
	if need < 1 {
		need = 1
	}
	if need > p.total {
		need = p.total
	}
	return need
}

// Acquire prenota need core; restituisce i core effettivamente prenotati
// (da passare a Release) o un errore se ctx viene annullato.
func (p *CPUPool) Acquire(ctx context.Context, need, prio int) (int, error) {
	need = p.clamp(need)
	p.mu.Lock()
	p.seq++
	w := &cpuWaiter{need: need, prio: prio, seq: p.seq, ch: make(chan struct{})}
	p.waiters = append(p.waiters, w)
	sort.SliceStable(p.waiters, func(i, j int) bool {
		a, b := p.waiters[i], p.waiters[j]
		if a.prio != b.prio {
			return a.prio > b.prio
		}
		return a.seq < b.seq
	})
	p.dispatch()
	p.mu.Unlock()
	select {
	case <-w.ch:
		return need, nil
	case <-ctx.Done():
		p.mu.Lock()
		for i, x := range p.waiters {
			if x == w {
				p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
				p.mu.Unlock()
				return 0, ctx.Err()
			}
		}
		p.mu.Unlock()
		// Già concessi nel frattempo: si restituiscono.
		p.Release(need)
		return 0, ctx.Err()
	}
}

// dispatch concede i core in ordine di priorità; chi non entra lascia passare
// le richieste più piccole che stanno nei core liberi.
func (p *CPUPool) dispatch() {
	for i := 0; i < len(p.waiters); {
		w := p.waiters[i]
		if w.need <= p.free {
			p.free -= w.need
			close(w.ch)
			p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
			continue
		}
		i++
	}
}

func (p *CPUPool) Release(n int) {
	if n <= 0 {
		return
	}
	p.mu.Lock()
	p.free += n
	if p.free > p.total {
		p.free = p.total
	}
	p.dispatch()
	p.mu.Unlock()
}

// criticalPath calcola per ogni nodo la lunghezza (in core per nodo) del
// percorso più lungo verso un nodo finale: chi ha più lavoro a valle parte prima.
func criticalPath(p *Pipeline, order []*Node) map[string]int {
	succ := map[string][]string{}
	for _, e := range p.Edges {
		fn, _ := splitRef(e.From)
		tn, _ := splitRef(e.To)
		succ[fn] = append(succ[fn], tn)
	}
	prio := map[string]int{}
	for i := len(order) - 1; i >= 0; i-- {
		n := order[i]
		best := 0
		for _, s := range succ[n.ID] {
			if prio[s] > best {
				best = prio[s]
			}
		}
		prio[n.ID] = best + 1
	}
	return prio
}

// cpuNeed restituisce i core che un nodo prenota.
func (r *Runner) cpuNeed(n *Node, in *Packet) int {
	need := n.CPUs
	if need < 1 {
		need = 1
	}
	if r.onCluster(n) {
		return 0 // i core sono quelli del nodo di calcolo, non di questa macchina
	}
	switch n.Type {
	case TypeSub:
		// I nodi della sotto-pipeline prenotano i core da sé: niente prenotazione
		// qui, altrimenti con pochi core il padre bloccherebbe i figli.
		return 0
	case TypeRepeat:
		if n.Body == "pipeline" {
			return 0
		}
	case TypeForEach:
		if n.Body == "pipeline" {
			return 0
		}
		w := n.Workers
		if w < 1 {
			w = 1
		}
		need *= w
	case TypeCommand, TypeScript:
		if k := r.chunksFor(n, in); k > 1 {
			need *= k
		}
	case TypeInput, TypeCondition, TypeMerge, TypeOutput, TypeLogic:
		need = 1
	}
	if chain := r.chains[n.ID]; chain != nil {
		need = 0
		for _, m := range chain {
			c := m.CPUs
			if c < 1 {
				c = 1
			}
			need += c
		}
	}
	return need
}
