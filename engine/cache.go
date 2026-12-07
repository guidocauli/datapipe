// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Cache dei risultati per nodo, con tetto in byte (si svuotano i meno recenti).
package engine

import (
	"container/list"
	"sync"
)

type Cache struct {
	mu    sync.Mutex
	max   int
	size  int
	items map[string]*list.Element
	lru   *list.List
	hits  int
	// calcoli in corso: chi chiede la stessa chiave aspetta il primo invece di
	// rifare lo stesso lavoro (sweep paralleli, anteprime sovrapposte).
	inflight map[string]chan struct{}

	disk     *DiskCache // cache persistente (facoltativa)
	diskHits int
}

type cacheItem struct {
	key  string
	oc   *Outcome
	size int
}

func NewCache(maxBytes int) *Cache {
	if maxBytes <= 0 {
		maxBytes = 256 << 20
	}
	return &Cache{max: maxBytes, items: map[string]*list.Element{}, lru: list.New()}
}

func outcomeSize(oc *Outcome) int {
	s := 1024
	for _, p := range oc.Outputs {
		s += p.memSize()
	}
	if oc.Result.Out != nil {
		s += len(oc.Result.Out.Text)
	}
	if oc.Result.Err != nil {
		s += len(oc.Result.Err.Text)
	}
	return s
}

// Get restituisce una copia del risultato, o nil.
func (c *Cache) Get(key string) *Outcome {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil
	}
	c.lru.MoveToFront(el)
	c.hits++
	src := el.Value.(*cacheItem).oc
	cp := &Outcome{Result: src.Result, Outputs: map[string]*Packet{}}
	for k, v := range src.Outputs {
		cp.Outputs[k] = v
	}
	if src.Result.Active != nil {
		cp.Result.Active = map[string]bool{}
		for k, v := range src.Result.Active {
			cp.Result.Active[k] = v
		}
	}
	return cp
}

func (c *Cache) Put(key string, oc *Outcome) {
	sz := outcomeSize(oc)
	c.mu.Lock()
	defer c.mu.Unlock()
	if sz > c.max {
		return
	}
	if el, ok := c.items[key]; ok {
		c.size -= el.Value.(*cacheItem).size
		c.lru.Remove(el)
		delete(c.items, key)
	}
	c.items[key] = c.lru.PushFront(&cacheItem{key: key, oc: oc, size: sz})
	c.size += sz
	for c.size > c.max {
		el := c.lru.Back()
		it := el.Value.(*cacheItem)
		c.lru.Remove(el)
		delete(c.items, it.key)
		c.size -= it.size
	}
}

func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

// Hits restituisce il numero di risultati serviti dalla cache.
func (c *Cache) Hits() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits
}

// Begin registra l'inizio del calcolo di key. Se un altro lo sta già calcolando
// restituisce un canale da attendere (poi si riprova Get); altrimenti nil, e il
// chiamante deve chiamare End(key) alla fine.
func (c *Cache) Begin(key string) <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inflight == nil {
		c.inflight = map[string]chan struct{}{}
	}
	if ch, ok := c.inflight[key]; ok {
		return ch
	}
	c.inflight[key] = make(chan struct{})
	return nil
}

func (c *Cache) End(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch, ok := c.inflight[key]; ok {
		close(ch)
		delete(c.inflight, key)
	}
}
