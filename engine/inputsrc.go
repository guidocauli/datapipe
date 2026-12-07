// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Sorgenti di un nodo Input generate al momento: l'output di un comando con
// le sue opzioni, oppure uno stream (device a caratteri come una porta seriale
// o /dev/urandom, una FIFO). La lettura si ferma alla fine dei dati o al primo
// limite raggiunto: righe, byte, secondi. Nell'anteprima valgono anche i
// limiti del campione e il timeout dell'anteprima, e il risultato è segnato
// come campione.
package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/guidocauli/datapipe/i18n"
)

// Motivi di fine lettura.
const (
	stopEOF   = "eof"
	stopLines = "lines"
	stopBytes = "bytes"
	stopTime  = "time"
)

type srcLimits struct {
	lines   int
	bytes   int64
	seconds float64
	// i limiti che vengono dal campione dell'anteprima (non dal nodo)
	sampleLines, sampleBytes, sampleTime bool
}

func (r *Runner) srcLimits(n *Node) srcLimits {
	l := srcLimits{lines: n.LimitLines, bytes: n.LimitBytes, seconds: n.LimitSeconds}
	if r.opt.Mode == ModeSample {
		if sl := r.p.sampleLines(); l.lines == 0 || l.lines > sl {
			l.lines, l.sampleLines = sl, true
		}
		if sb := int64(r.p.sampleBytes()); l.bytes == 0 || l.bytes > sb {
			l.bytes, l.sampleBytes = sb, true
		}
		if pt := r.p.previewTimeout(); l.seconds == 0 || l.seconds > pt {
			l.seconds, l.sampleTime = pt, true
		}
	}
	return l
}

// limitWriter copia fino al primo limite (righe o byte), poi chiama stop.
type limitWriter struct {
	mu     sync.Mutex
	dst    *spoolWriter
	lim    srcLimits
	lines  int
	bytes  int64
	reason string
	closed bool
	stop   func()
}

func (w *limitWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	if w.reason != "" || w.closed {
		return n, nil
	}
	cut, why := len(p), ""
	if w.lim.bytes > 0 && w.bytes+int64(len(p)) >= w.lim.bytes {
		cut, why = int(w.lim.bytes-w.bytes), stopBytes
	}
	if w.lim.lines > 0 {
		need := w.lim.lines - w.lines
		for i, c := range p[:cut] {
			if c == '\n' {
				need--
				if need == 0 {
					cut, why = i+1, stopLines
					break
				}
			}
		}
	}
	part := p[:cut]
	w.lines += bytes.Count(part, []byte{'\n'})
	w.bytes += int64(len(part))
	w.dst.Write(part)
	if why != "" {
		w.reason = why
		if w.stop != nil {
			go w.stop()
		}
	}
	return n, nil
}

func (w *limitWriter) finish(reason string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.reason == "" {
		w.reason = reason
	}
	return w.reason
}

// sourceOutcome costruisce il risultato di una sorgente letta fino a un limite.
func (r *Runner) sourceOutcome(sw *spoolWriter, lw *limitWriter, reason, from string) *Outcome {
	sample := r.opt.Mode == ModeSample && ((reason == stopLines && lw.lim.sampleLines) ||
		(reason == stopBytes && lw.lim.sampleBytes) || (reason == stopTime && lw.lim.sampleTime))
	pk, err := sw.packet(0, sample)
	if err != nil {
		return fail(err.Error())
	}
	res := Result{Sample: sample, Message: i18n.T("eng.input.read", lw.lines, fmtBytes(lw.bytes), from, i18n.T("eng.input.stop."+reason))}
	return ok(pk, res)
}

// execInputCommand esegue il comando del nodo Input e ne legge l'output.
func (r *Runner) execInputCommand(ctx context.Context, n *Node) *Outcome {
	if n.Program == "" {
		return fail(i18n.T("eng.input.no_program"))
	}
	tmp, err := os.MkdirTemp("", "datapipe-"+n.ID+"-")
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(tmp)
	argv, err := r.buildArgv(n, false, tmp, map[string]string{"tmp": tmp, "cpus": strconv.Itoa(maxInt(n.CPUs, 1))})
	if err != nil {
		return fail(err.Error())
	}
	if r.sandboxed(n) {
		if argv, err = sandboxArgv(argv, r.p.Dir); err != nil {
			return fail(err.Error())
		}
	}
	lim := r.srcLimits(n)
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sw := &spoolWriter{}
	lw := &limitWriter{dst: sw, lim: lim, stop: cancel}
	var timer *time.Timer
	timedOut := false
	var tmu sync.Mutex
	if lim.seconds > 0 {
		timer = time.AfterFunc(time.Duration(lim.seconds*float64(time.Second)), func() {
			tmu.Lock()
			timedOut = true
			tmu.Unlock()
			cancel()
		})
		defer timer.Stop()
	}
	// timeout del nodo (errore), distinto dal limite di tempo (fine normale)
	if n.Timeout > 0 {
		var c2 context.CancelFunc
		cctx, c2 = context.WithTimeout(cctx, time.Duration(n.Timeout*float64(time.Second)))
		defer c2()
	}
	cmd := exec.CommandContext(cctx, argv[0], argv[1:]...)
	cmd.Dir = r.p.Dir
	cmd.Env = append(os.Environ(), "DATAPIPE_CPUS="+strconv.Itoa(maxInt(n.CPUs, 1)))
	for k, v := range n.Env {
		cmd.Env = append(cmd.Env, k+"="+r.subst(v, nil))
	}
	se := &spoolWriter{max: 4 << 20}
	cmd.Stdout, cmd.Stderr = lw, se
	setProcGroup(cmd)
	cmd.WaitDelay = 2 * time.Second
	var w *procWatch
	if w, err = r.startProc(n, cmd); err == nil {
		err = w.wait()
	}
	tmu.Lock()
	tOut := timedOut
	tmu.Unlock()
	reason := stopEOF
	if tOut {
		reason = stopTime
	}
	reason = lw.finish(reason)
	var oc *Outcome
	switch {
	case ctx.Err() != nil:
		return &Outcome{Result: Result{Status: StCancelled}}
	case reason != stopEOF:
		// fermato da un limite: l'uscita del comando non conta
		oc = r.sourceOutcome(sw, lw, reason, n.Program)
	case err != nil && cctx.Err() == context.DeadlineExceeded:
		oc = fail(fmt.Sprintf(i18n.T("eng.msg.timeout"), n.Timeout))
	default:
		code := 0
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		var ee *exec.ExitError
		if err != nil && (!errors.As(err, &ee) || errors.Is(err, ErrMemLimit)) {
			oc = fail(err.Error())
		} else if !n.okCode(code) {
			oc = fail(fmt.Sprintf(i18n.T("eng.msg.exit_code"), code))
			oc.Result.ExitCode = code
		} else {
			oc = r.sourceOutcome(sw, lw, stopEOF, n.Program)
			oc.Result.ExitCode = code
		}
	}
	oc.Result.Err = makePreview(se.buf.Bytes())
	return oc
}

// execInputStream legge da un device a caratteri, una FIFO o un file.
func (r *Runner) execInputStream(ctx context.Context, n *Node) *Outcome {
	path := r.resolvePath(r.subst(n.Path, nil))
	if path == "" {
		return fail(i18n.T("eng.err.no_file"))
	}
	st, err := os.Stat(path)
	if err != nil {
		return fail(err.Error())
	}
	lim := r.srcLimits(n)
	endless := st.Mode()&os.ModeCharDevice != 0
	if endless && lim.lines == 0 && lim.bytes == 0 && lim.seconds == 0 {
		return fail(i18n.T("eng.input.stream_no_limit"))
	}
	sw := &spoolWriter{}
	lw := &limitWriter{dst: sw, lim: lim}
	stopc := make(chan string, 2)
	lw.stop = func() { stopc <- "limit" }

	// L'apertura di una FIFO aspetta chi scrive: si fa a parte.
	type opened struct {
		f   *os.File
		err error
	}
	oc := make(chan opened, 1)
	go func() {
		f, err := os.Open(path)
		oc <- opened{f, err}
	}()
	var deadline <-chan time.Time
	if lim.seconds > 0 {
		t := time.NewTimer(time.Duration(lim.seconds * float64(time.Second)))
		defer t.Stop()
		deadline = t.C
	}
	var f *os.File
	select {
	case o := <-oc:
		if o.err != nil {
			return fail(o.err.Error())
		}
		f = o.f
	case <-deadline:
		unblockOpen(path)
		if o := <-oc; o.f != nil {
			o.f.Close()
		}
		return r.sourceOutcome(sw, lw, lw.finish(stopTime), path)
	case <-ctx.Done():
		unblockOpen(path)
		if o := <-oc; o.f != nil {
			o.f.Close()
		}
		return &Outcome{Result: Result{Status: StCancelled}}
	}
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(lw, f)
		done <- err
	}()
	reason := stopEOF
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, os.ErrClosed) {
			f.Close()
			return fail(err.Error())
		}
	case <-stopc:
	case <-deadline:
		reason = stopTime
	case <-ctx.Done():
		f.Close()
		lw.finish(stopEOF)
		return &Outcome{Result: Result{Status: StCancelled}}
	}
	reason = lw.finish(reason)
	f.Close() // sblocca la lettura dei device che lo permettono
	return r.sourceOutcome(sw, lw, reason, path)
}
