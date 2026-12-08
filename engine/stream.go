// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Modalità streaming: nel run completo una catena lineare di comandi locali
// gira come una pipe di sistema, senza conservare i dati intermedi.
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// streamable dice se un nodo può far parte di una catena in streaming.
func (r *Runner) streamable(n *Node) bool {
	if n.Type != TypeCommand && n.Type != TypeScript {
		return false
	}
	if n.Host != "" || n.Container != "" || n.Frozen || n.CRLFToLF || n.NumInputs() != 1 {
		return false
	}
	// un nodo con tentativi si riesegue da solo: non può stare in una pipe
	if n.Retries > 0 {
		return false
	}
	if n.Input == "file" || n.Input == "none" || n.Output == "file" {
		return false
	}
	if n.HasEffects() && !r.opt.RunEffects {
		return false
	}
	if r.runAs(n) != nil {
		return false // cambio di utente: il nodo gira da solo
	}
	for _, a := range n.Args {
		for _, ph := range filePlaceholder {
			if strings.Contains(a, ph) {
				return false
			}
		}
	}
	return true
}

// findChains individua le catene massimali di almeno due nodi.
func (r *Runner) findChains(order []*Node) {
	consumers := map[string][]string{} // nodo.porta -> nodi destinatari
	inbound := map[string]string{}     // nodo -> nodo a monte sulla porta in
	for _, e := range r.p.Edges {
		tn, tp := splitRef(e.To)
		consumers[e.From] = append(consumers[e.From], tn)
		if tp == "in" {
			fn, fp := splitRef(e.From)
			if fp == "out" {
				inbound[tn] = fn
			}
		}
	}
	next := func(n *Node) *Node {
		if !r.streamable(n) || len(consumers[n.ID+".err"]) > 0 || len(consumers[n.ID+".out"]) != 1 {
			return nil
		}
		m := r.p.NodeByID(consumers[n.ID+".out"][0])
		if m == nil || !r.streamable(m) || inbound[m.ID] != n.ID {
			return nil
		}
		return m
	}
	r.chains = map[string][]*Node{}
	r.memberOf = map[string]string{}
	r.chainOuts = map[string]*Outcome{}
	taken := map[string]bool{}
	for _, n := range order {
		if taken[n.ID] || !r.streamable(n) {
			continue
		}
		// n è testa se il suo predecessore non lo porterebbe già in una catena.
		if up := inbound[n.ID]; up != "" {
			if un := r.p.NodeByID(up); un != nil && next(un) == n {
				continue
			}
		}
		chain := []*Node{n}
		for m := next(n); m != nil; m = next(m) {
			chain = append(chain, m)
		}
		if len(chain) < 2 {
			continue
		}
		r.chains[n.ID] = chain
		for _, m := range chain {
			taken[m.ID] = true
		}
		for _, m := range chain[1:] {
			r.memberOf[m.ID] = n.ID
		}
	}
}

// chainOutcome restituisce il risultato di un membro della catena.
func (r *Runner) chainOutcome(n *Node, head string) *Outcome {
	r.mu.Lock()
	oc := r.chainOuts[n.ID]
	hoc := r.outcomes[head]
	r.mu.Unlock()
	if oc != nil {
		return oc
	}
	base := Result{Node: n.ID, Mode: r.opt.Mode}
	if hoc == nil {
		base.Status = StCancelled
		return &Outcome{Result: base}
	}
	switch hoc.Result.Status {
	case StError, StBlocked, StCancelled:
		at := hoc.FailedAt
		if at == "" {
			at = r.p.NodeByID(head).Name()
		}
		base.Status, base.Message = StBlocked, i18n.T("eng.msg.blocked")+at
		return &Outcome{Result: base, FailedAt: at}
	}
	base.Status, base.Message = StSkipped, i18n.T("eng.msg.chain_skipped")+r.p.NodeByID(head).Name()
	return &Outcome{Result: base}
}

// headWriter conserva i primi byte e conta byte e righe di ciò che passa.
type headWriter struct {
	mu    sync.Mutex
	head  []byte
	size  int64
	lines int
	last  byte
}

func (h *headWriter) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room := previewBytes + 1 - len(h.head); room > 0 {
		k := len(p)
		if k > room {
			k = room
		}
		h.head = append(h.head, p[:k]...)
	}
	h.size += int64(len(p))
	for _, c := range p {
		if c == '\n' {
			h.lines++
		}
	}
	if len(p) > 0 {
		h.last = p[len(p)-1]
	}
	return len(p), nil
}

func (h *headWriter) preview() *Preview {
	h.mu.Lock()
	defer h.mu.Unlock()
	pv := makePreview(h.head)
	pv.Size = int(h.size)
	pv.Truncated = h.size > previewBytes
	pv.Lines = h.lines
	if h.size > 0 && h.last != '\n' {
		pv.Lines++
	}
	return pv
}

type chainProc struct {
	n      *Node
	cmd    *exec.Cmd
	tmp    string
	stderr *spoolWriter
	cap    *headWriter
	inR    *io.PipeReader // stdin collegato al processo precedente
	inR2   *io.PipeWriter // stdout collegato al processo successivo
	err    error
	t0     time.Time
	dur    time.Duration
	w      *procWatch
}

// execChain esegue la catena e restituisce il risultato della testa; quelli degli
// altri membri finiscono in r.chainOuts.
func (r *Runner) execChain(ctx context.Context, chain []*Node, in *Packet, sample bool, send func(Result)) *Outcome {
	var timeout time.Duration
	for _, n := range chain {
		if d := r.timeout(n); d > timeout {
			timeout = d
		}
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	procs := make([]*chainProc, len(chain))
	var startErr error
	for i, n := range chain {
		cp := &chainProc{n: n, stderr: &spoolWriter{max: 4 << 20}, cap: &headWriter{}}
		procs[i] = cp
		tmp, err := os.MkdirTemp("", "pipenode-"+n.ID+"-")
		if err != nil {
			startErr = err
			break
		}
		cp.tmp = tmp
		argv, err := r.buildArgv(n, n.Type == TypeScript, tmp, map[string]string{"tmp": tmp})
		if err == nil && r.sandboxed(n) {
			argv, err = sandboxArgv(argv, r.p.Dir)
		}
		if err != nil {
			cp.err = err
			startErr = fmt.Errorf("%s: %v", n.Name(), err)
			break
		}
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = r.p.Dir
		cmd.Env = os.Environ()
		for k, v := range n.Env {
			cmd.Env = append(cmd.Env, k+"="+r.subst(v, nil))
		}
		cmd.Stderr = cp.stderr
		setProcGroup(cmd)
		cmd.WaitDelay = 2 * time.Second
		cp.cmd = cmd
	}
	defer func() {
		for _, cp := range procs {
			if cp != nil && cp.tmp != "" {
				os.RemoveAll(cp.tmp)
			}
		}
	}()
	if startErr != nil {
		oc := fail(startErr.Error())
		return oc
	}
	// Collegamenti: input → p0 → p1 → … → spool finale.
	src, err := in.Open()
	if err != nil {
		return fail(err.Error())
	}
	defer src.Close()
	procs[0].cmd.Stdin = src
	final := &spoolWriter{}
	for i, cp := range procs {
		if i < len(procs)-1 {
			pr, pw := io.Pipe()
			cp.cmd.Stdout = io.MultiWriter(pw, cp.cap)
			procs[i+1].cmd.Stdin = pr
			procs[i+1].inR = pr
			cp.inR2 = pw
		} else {
			cp.cmd.Stdout = io.MultiWriter(final, cp.cap)
		}
	}
	for _, cp := range procs {
		send(Result{Node: cp.n.ID, Mode: r.opt.Mode, Status: StRunning})
	}
	for i, cp := range procs {
		cp.t0 = time.Now()
		w, err := r.startProc(cp.n, cp.cmd)
		if err != nil {
			cp.err = err
			// I processi già avviati vanno fermati.
			for _, prev := range procs[:i] {
				if prev.cmd.Process != nil {
					prev.cmd.Process.Kill()
				}
			}
			for _, prev := range procs[:i] {
				prev.w.wait()
			}
			return fail(fmt.Sprintf("%s: %v", cp.n.Name(), err))
		}
		cp.w = w
	}
	var wg sync.WaitGroup
	exited := make([]bool, len(procs))
	var exMu sync.Mutex
	for i, cp := range procs {
		wg.Add(1)
		go func(i int, cp *chainProc) {
			defer wg.Done()
			cp.err = cp.w.wait()
			cp.dur = time.Since(cp.t0)
			// Chi scriveva verso questo processo deve accorgersi che ha finito.
			if cp.inR != nil {
				cp.inR.CloseWithError(io.ErrClosedPipe)
			}
			// E chi legge da questo processo deve vedere la fine dei dati.
			if cp.inR2 != nil {
				cp.inR2.Close()
			}
			exMu.Lock()
			exited[i] = true
			exMu.Unlock()
		}(i, cp)
	}
	wg.Wait()
	outPk, perr := final.packet(0, sample)

	// Esiti: un processo fermato perché il successivo ha smesso di leggere è riuscito.
	failedAt := ""
	var head *Outcome
	for i, cp := range procs {
		res := Result{Node: cp.n.ID, Mode: r.opt.Mode, Duration: float64(cp.dur.Microseconds()) / 1000, Sample: sample}
		code := -1
		if cp.cmd.ProcessState != nil {
			code = cp.cmd.ProcessState.ExitCode()
		}
		res.ExitCode = code
		var ee *exec.ExitError
		pipeClosed := i < len(procs)-1 && (isBrokenPipe(cp.err) || code == 141 || (cp.cmd.ProcessState != nil && signaledPipe(cp.cmd.ProcessState)))
		switch {
		case failedAt != "":
			res.Status, res.Message = StBlocked, i18n.T("eng.msg.blocked")+failedAt
		case ctx.Err() == context.DeadlineExceeded:
			res.Status, res.Message = StError, fmt.Sprintf(i18n.T("eng.msg.chain_timeout"), timeout)
		case ctx.Err() != nil:
			res.Status = StCancelled
		case cp.err != nil && !errors.As(cp.err, &ee) && !pipeClosed:
			res.Status, res.Message = StError, cp.err.Error()
		case !cp.n.okCode(code) && !pipeClosed:
			res.Status, res.Message = StError, fmt.Sprintf(i18n.T("eng.msg.exit_code"), code)
		default:
			res.Status = StOK
			res.Message = i18n.T("eng.msg.streaming")
			if pipeClosed && !cp.n.okCode(code) {
				res.Message = i18n.T("eng.msg.stream_stopped")
			}
		}
		res.Out = cp.cap.preview()
		res.Err = makePreview(cp.stderr.buf.Bytes())
		oc := &Outcome{Result: res, Outputs: map[string]*Packet{}}
		if res.Status == StError {
			failedAt = cp.n.Name()
			oc.FailedAt = failedAt
		}
		if res.Status == StOK {
			res.Active = map[string]bool{"out": true}
			oc.Result.Active = res.Active
			errPk := &Packet{Data: cp.stderr.buf.Bytes(), Code: code, Sample: sample}
			oc.Outputs["err"] = errPk
			if i == len(procs)-1 {
				if perr != nil {
					oc = fail(perr.Error())
				} else {
					outPk.Code = code
					oc.Outputs["out"] = outPk
					oc.Result.Out = previewPacket(outPk)
				}
			}
		}
		if res.Status == StBlocked {
			oc.FailedAt = failedAt
		}
		r.mask(oc)
		if i == 0 {
			head = oc
			continue
		}
		r.profile(cp.n, &oc.Result, cp.t0)
		r.mu.Lock()
		r.chainOuts[cp.n.ID] = oc
		r.mu.Unlock()
	}
	return head
}

func isBrokenPipe(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "broken pipe") || strings.Contains(s, "closed pipe") || errors.Is(err, io.ErrClosedPipe)
}
