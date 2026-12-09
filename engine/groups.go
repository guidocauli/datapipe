// PipeNode Studio — Guido Cauli
//
// Gruppi di nodi: raggruppamenti solo grafici. Un gruppo ha un nome, una
// descrizione facoltativa, un colore e può essere compresso in un unico
// riquadro. L'esecuzione, la cache e le esportazioni li ignorano.

package engine

import (
	"fmt"
	"strings"
)

// Group è un gruppo di nodi.
type Group struct {
	ID        string   `yaml:"id" json:"id"`
	Name      string   `yaml:"name" json:"name"`
	Desc      string   `yaml:"desc,omitempty" json:"desc,omitempty"`
	Color     string   `yaml:"color,omitempty" json:"color,omitempty"` // #rrggbb
	Nodes     []string `yaml:"nodes,flow" json:"nodes"`
	Collapsed bool     `yaml:"collapsed,omitempty" json:"collapsed,omitempty"`
}

// GroupColors sono i colori proposti per i gruppi.
var GroupColors = []string{"#4fd1c5", "#7fb2ff", "#b794f4", "#f6ad55", "#f687b3", "#68d391", "#fc8181", "#a0aec0"}

// CleanGroups rende coerenti i gruppi: toglie i nodi inesistenti o già in
// un altro gruppo (un nodo appartiene a un solo gruppo), i gruppi vuoti e
// gli identificativi doppi.
func (p *Pipeline) CleanGroups() {
	if len(p.Groups) == 0 {
		p.Groups = nil
		return
	}
	exists := map[string]bool{}
	for _, n := range p.Nodes {
		exists[n.ID] = true
	}
	taken := map[string]bool{}
	ids := map[string]bool{}
	var out []*Group
	for _, g := range p.Groups {
		if g == nil {
			continue
		}
		var keep []string
		for _, id := range g.Nodes {
			if exists[id] && !taken[id] {
				taken[id] = true
				keep = append(keep, id)
			}
		}
		if len(keep) == 0 {
			continue
		}
		g.Nodes = keep
		if g.ID == "" || ids[g.ID] {
			g.ID = p.newGroupID(ids)
		}
		ids[g.ID] = true
		if strings.TrimSpace(g.Name) == "" {
			g.Name = g.ID
		}
		out = append(out, g)
	}
	p.Groups = out
}

func (p *Pipeline) newGroupID(used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("group%d", i)
		if used[id] {
			continue
		}
		free := true
		for _, g := range p.Groups {
			if g != nil && g.ID == id {
				free = false
			}
		}
		if free {
			return id
		}
	}
}

// GroupOf restituisce il gruppo del nodo (nil se non è in un gruppo).
func (p *Pipeline) GroupOf(id string) *Group {
	for _, g := range p.Groups {
		for _, n := range g.Nodes {
			if n == id {
				return g
			}
		}
	}
	return nil
}

// GroupByID restituisce il gruppo con l'identificativo indicato.
func (p *Pipeline) GroupByID(id string) *Group {
	for _, g := range p.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// AddGroup crea un gruppo con i nodi indicati, togliendoli dai gruppi in cui
// si trovano.
func (p *Pipeline) AddGroup(name string, nodes []string) *Group {
	in := map[string]bool{}
	for _, id := range nodes {
		in[id] = true
	}
	for _, g := range p.Groups {
		var keep []string
		for _, id := range g.Nodes {
			if !in[id] {
				keep = append(keep, id)
			}
		}
		g.Nodes = keep
	}
	used := map[string]bool{}
	for _, g := range p.Groups {
		used[g.ID] = true
	}
	g := &Group{ID: p.newGroupID(used), Name: name, Nodes: append([]string(nil), nodes...)}
	g.Color = GroupColors[len(p.Groups)%len(GroupColors)]
	p.Groups = append(p.Groups, g)
	p.CleanGroups()
	return g
}

// RemoveGroup separa il gruppo: i nodi restano, il gruppo sparisce.
func (p *Pipeline) RemoveGroup(id string) {
	var out []*Group
	for _, g := range p.Groups {
		if g.ID != id {
			out = append(out, g)
		}
	}
	p.Groups = out
	if len(p.Groups) == 0 {
		p.Groups = nil
	}
}

// GroupPort è una porta di confine di un gruppo compresso: una porta di un
// nodo interno collegata a un nodo esterno.
type GroupPort struct {
	Node string
	Port string
}

// Ref è il riferimento "nodo.porta".
func (gp GroupPort) Ref() string { return gp.Node + "." + gp.Port }

// GroupPorts calcola le porte di confine del gruppo dagli archi: gli
// ingressi interni raggiunti da nodi esterni e le uscite interne dirette a
// nodi esterni, nell'ordine degli archi e senza ripetizioni.
func (p *Pipeline) GroupPorts(g *Group) (ins, outs []GroupPort) {
	in := map[string]bool{}
	for _, id := range g.Nodes {
		in[id] = true
	}
	seen := map[string]bool{}
	for _, e := range p.Edges {
		fn, fp := splitEdgeRef(e.From)
		tn, tp := splitEdgeRef(e.To)
		switch {
		case in[tn] && !in[fn]:
			if k := "i" + e.To; !seen[k] {
				seen[k] = true
				ins = append(ins, GroupPort{tn, tp})
			}
		case in[fn] && !in[tn]:
			if k := "o" + e.From; !seen[k] {
				seen[k] = true
				outs = append(outs, GroupPort{fn, fp})
			}
		}
	}
	return ins, outs
}

func splitEdgeRef(r string) (string, string) {
	i := strings.LastIndex(r, ".")
	if i < 0 {
		return r, ""
	}
	return r[:i], r[i+1:]
}
