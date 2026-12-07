// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Profilo dei nodi (inizio, durata, tempo di CPU, picco di memoria, core) e
// limite di memoria per nodo. Il tempo di CPU e il picco di memoria vengono
// dai processi avviati dal nodo (somma dei tempi, massimo dei picchi); per i
// nodi remoti o in container si riferiscono al client locale (ssh, podman…).
package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guidocauli/pipenode-studio/i18n"
)

type nodeStats struct {
	mu   sync.Mutex
	cpu  time.Duration
	rss  int64
	jobs []string // job del cluster del nodo
}

func (r *Runner) statsFor(id string) *nodeStats {
	v, _ := r.stats.LoadOrStore(id, &nodeStats{})
	return v.(*nodeStats)
}

// account registra tempo di CPU e picco di memoria di un processo terminato.
// base è la memoria di PipeNode Studio all'avvio del processo: un ru_maxrss che non la
// supera è quella ereditata dal fork, non del programma, e non si usa.
func (r *Runner) account(id string, ps *os.ProcessState, peak, base int64) {
	if ps == nil && peak == 0 {
		return
	}
	st := r.statsFor(id)
	st.mu.Lock()
	defer st.mu.Unlock()
	if ps != nil {
		st.cpu += ps.UserTime() + ps.SystemTime()
		if m := maxRSS(ps); m > peak && m > base+base/10 {
			peak = m
		}
	}
	if peak > st.rss {
		st.rss = peak
	}
}

// addSubStats somma al nodo il profilo dei nodi di una sotto-pipeline.
func (r *Runner) addSubStats(id string, outs map[string]*Outcome) {
	st := r.statsFor(id)
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, oc := range outs {
		if oc == nil {
			continue
		}
		st.cpu += time.Duration(oc.Result.CPU * float64(time.Millisecond))
		if oc.Result.MaxRSS > st.rss {
			st.rss = oc.Result.MaxRSS
		}
	}
}

// profile completa il risultato con i dati del profilo.
func (r *Runner) profile(n *Node, res *Result, t0 time.Time) {
	res.Start = float64(t0.Sub(r.t0).Microseconds()) / 1000
	if v, ok := r.stats.Load(n.ID); ok {
		st := v.(*nodeStats)
		st.mu.Lock()
		res.CPU = float64(st.cpu.Microseconds()) / 1000
		res.MaxRSS = st.rss
		switch len(st.jobs) {
		case 0:
		case 1:
			res.Job = st.jobs[0]
		default:
			res.Job = fmt.Sprintf(i18n.T("eng.cluster.jobs"), st.jobs[0], len(st.jobs)-1)
		}
		st.mu.Unlock()
	}
	if g, ok := r.granted.Load(n.ID); ok {
		res.Cores = g.(int)
	} else if r.onCluster(n) {
		res.Cores = maxInt(n.CPUs, 1) // core richiesti al gestore di code
	}
}

// baseRSS: memoria di PipeNode Studio, letta al più ogni secondo.
func (r *Runner) baseRSS() int64 {
	r.rssMu.Lock()
	defer r.rssMu.Unlock()
	if time.Since(r.rssAt) > time.Second {
		r.rss, r.rssAt = selfRSS(), time.Now()
	}
	return r.rss
}

// ErrMemLimit segnala un nodo fermato per il limite di memoria.
var ErrMemLimit = errors.New("memory limit")

// procWatch segue un processo avviato: gruppo di processi (o job object),
// limite di memoria del nodo e profilo.
type procWatch struct {
	r     *Runner
	id    string
	cmd   *exec.Cmd
	limit int64
	base  int64
	stop  chan struct{}
	done  chan struct{}

	mu       sync.Mutex
	peak     int64
	exceeded bool
}

// startProc avvia cmd (già configurato con setProcGroup) e, se il nodo ha un
// limite di memoria, ne controlla l'uso.
func (r *Runner) startProc(n *Node, cmd *exec.Cmd) (*procWatch, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	afterStart(cmd)
	w := &procWatch{r: r, id: n.ID, cmd: cmd, limit: int64(n.MemLimit) << 20, base: r.baseRSS()}
	if w.limit > 0 {
		setJobMemory(cmd, w.limit)
	}
	// il controllo periodico serve al limite di memoria e, nel run completo, al profilo
	if w.limit > 0 || (r.opt.Mode == ModeFull && memSampling) {
		w.stop, w.done = make(chan struct{}), make(chan struct{})
		go w.watch()
	}
	return w, nil
}

func (w *procWatch) watch() {
	defer close(w.done)
	t := time.NewTicker(memPollInterval)
	defer t.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-t.C:
		}
		pid := w.cmd.Process.Pid
		used := procHWM(pid)
		if w.limit > 0 {
			if g := groupRSS(pid); g > used {
				used = g
			}
		}
		w.mu.Lock()
		if used > w.peak {
			w.peak = used
		}
		over := w.limit > 0 && used > w.limit
		if over {
			w.exceeded = true
		}
		w.mu.Unlock()
		if over {
			killGroup(w.cmd)
			return
		}
	}
}

// wait aspetta la fine del processo; restituisce ErrMemLimit (avvolto) se il
// processo è stato fermato per il limite di memoria.
func (w *procWatch) wait() error {
	err := w.cmd.Wait()
	if w.stop != nil {
		close(w.stop)
		<-w.done
	}
	jobPeak := jobPeakMemory(w.cmd)
	afterWait(w.cmd)
	w.mu.Lock()
	peak, exceeded := w.peak, w.exceeded
	w.mu.Unlock()
	if jobPeak > peak {
		peak = jobPeak
	}
	if w.limit > 0 && jobPeak >= w.limit*98/100 {
		exceeded = true // Windows: il job rifiuta le allocazioni oltre il limite
	}
	w.r.account(w.id, w.cmd.ProcessState, peak, w.base)
	if exceeded {
		return fmt.Errorf("%w: "+i18n.T("eng.err.mem_limit"), ErrMemLimit, w.limit>>20)
	}
	return err
}

// ProfileRow è una riga del profilo di un run, per la CLI e lo storico.
type ProfileRow struct {
	Node   string  `json:"node"`
	Label  string  `json:"label,omitempty"`
	Status string  `json:"status"`
	Start  float64 `json:"start_ms"`
	Dur    float64 `json:"ms"`
	CPU    float64 `json:"cpu_ms,omitempty"`
	MaxRSS int64   `json:"max_rss,omitempty"`
	Cores  int     `json:"cores,omitempty"`
	Cached bool    `json:"cached,omitempty"`
	Resumd bool    `json:"resumed,omitempty"`
}

// Profile ordina i risultati di un run per inizio.
func Profile(p *Pipeline, outs map[string]*Outcome) []ProfileRow {
	var rows []ProfileRow
	for _, n := range p.Nodes {
		oc := outs[n.ID]
		if oc == nil {
			continue
		}
		res := oc.Result
		if !profiled(res.Status) {
			continue
		}
		rows = append(rows, ProfileRow{Node: n.ID, Label: n.Name(), Status: res.Status, Start: res.Start, Dur: res.Duration,
			CPU: res.CPU, MaxRSS: res.MaxRSS, Cores: res.Cores, Cached: res.Cached, Resumd: res.Resumed})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Start < rows[j].Start })
	return rows
}

// FormatProfile scrive il profilo come tabella di testo, con una barra
// temporale (diagramma di Gantt) di width caratteri.
func FormatProfile(rows []ProfileRow, width int) string {
	var end float64
	for _, r := range rows {
		if e := r.Start + r.Dur; e > end {
			end = e
		}
	}
	if end <= 0 {
		end = 1
	}
	nameW := 4
	for _, r := range rows {
		if l := len([]rune(r.Label)); l > nameW {
			nameW = l
		}
	}
	if nameW > 28 {
		nameW = 28
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-*s %9s %9s %9s %5s  %s\n", nameW, i18n.T("eng.prof.node"), i18n.T("eng.prof.time"), "CPU", "RSS", i18n.T("eng.prof.cores"), i18n.T("eng.prof.timeline"))
	for _, r := range rows {
		name := []rune(r.Label)
		if len(name) > nameW {
			name = append(name[:nameW-1], '…')
		}
		bar := []rune(strings.Repeat(" ", width))
		a := int(r.Start / end * float64(width))
		z := int((r.Start + r.Dur) / end * float64(width))
		if z <= a {
			z = a + 1
		}
		for i := a; i < z && i < width; i++ {
			bar[i] = '█'
		}
		if r.Cached || r.Resumd {
			for i := a; i < z && i < width; i++ {
				bar[i] = '░'
			}
		}
		cores := ""
		if r.Cores > 0 {
			cores = fmt.Sprint(r.Cores)
		}
		rss := ""
		if r.MaxRSS > 0 {
			rss = fmtBytes(r.MaxRSS)
		}
		cpu := ""
		if r.CPU > 0 {
			cpu = FmtMillis(r.CPU)
		}
		fmt.Fprintf(&b, "%-*s %9s %9s %9s %5s  |%s|\n", nameW, string(name), FmtMillis(r.Dur), cpu, rss, cores, string(bar))
	}
	fmt.Fprintf(&b, "%-*s %9s\n", nameW, i18n.T("eng.prof.total"), FmtMillis(end))
	return b.String()
}

// FmtMillis scrive una durata in ms in forma breve (850ms, 2.4s, 3m12s).
func FmtMillis(ms float64) string {
	switch {
	case ms < 1000:
		return fmt.Sprintf("%.0fms", ms)
	case ms < 60000:
		return fmt.Sprintf("%.1fs", ms/1000)
	default:
		s := int(ms / 1000)
		if s < 3600 {
			return fmt.Sprintf("%dm%02ds", s/60, s%60)
		}
		return fmt.Sprintf("%dh%02dm", s/3600, s/60%60)
	}
}

// Profile ricava il profilo di un run registrato nello storico.
func (rec *RunRecord) Profile() []ProfileRow {
	var rows []ProfileRow
	for _, n := range rec.Nodes {
		if !profiled(n.Status) {
			continue
		}
		rows = append(rows, ProfileRow{Node: n.ID, Label: n.Name, Status: n.Status, Start: n.StartMs, Dur: n.Ms,
			CPU: n.CPUMs, MaxRSS: n.MaxRSS, Cores: n.Cores, Cached: n.Cached, Resumd: n.Resumed})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Start < rows[j].Start })
	return rows
}

// profiled: i nodi saltati, bloccati o in attesa non hanno girato.
func profiled(st string) bool {
	switch st {
	case StOK, StError, StCancelled:
		return true
	}
	return false
}
