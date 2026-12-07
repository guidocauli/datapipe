// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Nodo "Ripeti" e tentativi ripetuti dei nodi.
//
// Un nodo Ripeti esegue il suo corpo (comando, script o sotto-pipeline) più
// volte: l'output di un giro è l'input del giro successivo. La condizione si
// verifica dopo ogni giro (ripeti fino a quando la condizione è vera) oppure prima
// (ripeti mentre la condizione è vera); "converged" è vera quando l'ultimo giro ha
// lasciato i dati invariati. Il numero di giri ha sempre un limite.
//
// I tentativi (retries) rieseguono un nodo non riuscito nel run completo,
// eventualmente con limite di memoria e timeout moltiplicati a ogni tentativo.
package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// MaxRetries è il numero massimo di tentativi aggiuntivi di un nodo.
const MaxRetries = 20

// MaxIterLimit è il limite superiore di max_iter.
const MaxIterLimit = 10000

// PreviewIters è il numero massimo di giri di un nodo Ripeti nell'anteprima.
const PreviewIters = 5

// repeatTests sono le condizioni ammesse da un nodo Ripeti.
var repeatTests = map[string]bool{"": true, "regex": true, "lines": true, "empty": true, "exitcode": true,
	"command": true, TestConverged: true}

// checkRepeat controlla la configurazione di un nodo Ripeti.
func (n *Node) checkRepeat() error {
	switch n.Check {
	case "", CheckAfter, CheckBefore:
	default:
		return fmt.Errorf(i18n.T("eng.repeat.bad_check"), n.Check)
	}
	if !repeatTests[n.Test] {
		return fmt.Errorf(i18n.T("eng.repeat.bad_test"), n.Test)
	}
	if n.MaxIter < 0 || n.MaxIter > MaxIterLimit {
		return fmt.Errorf(i18n.T("eng.repeat.bad_max"), MaxIterLimit)
	}
	switch n.Body {
	case "", "command", "script", "pipeline":
	default:
		return fmt.Errorf(i18n.T("eng.repeat.bad_body"), n.Body)
	}
	if n.Test == "command" && strings.TrimSpace(n.TestProgram) == "" {
		return errors.New(i18n.T("eng.repeat.no_test_program"))
	}
	return nil
}

// RepeatSummary descrive la condizione di un nodo Ripeti in una riga.
func RepeatSummary(n *Node) string {
	cond := ""
	switch n.Test {
	case TestConverged:
		cond = i18n.T("eng.repeat.cond.converged")
	case "regex", "":
		cond = i18n.T("eng.repeat.cond.regex", n.Pattern)
	case "lines":
		cond = i18n.T("eng.repeat.cond.lines", opOrEq(n.Op), n.Value)
	case "empty":
		cond = i18n.T("eng.repeat.cond.empty")
	case "exitcode":
		cond = i18n.T("eng.repeat.cond.exitcode", opOrEq(n.Op), n.Value)
	case "command":
		cond = i18n.T("eng.repeat.cond.command", strings.TrimSpace(n.TestProgram+" "+JoinArgs(n.TestArgs)))
	}
	if n.Negate {
		cond = i18n.T("eng.repeat.cond.not", cond)
	}
	if n.Check == CheckBefore {
		return i18n.T("eng.repeat.summary.before", cond, n.MaxIterations())
	}
	return i18n.T("eng.repeat.summary.after", cond, n.MaxIterations())
}

// loopTest verifica la condizione di un nodo Ripeti sui dati attuali (cur),
// con quelli del giro precedente (prev, nil prima del primo giro).
func (r *Runner) loopTest(ctx context.Context, n *Node, cur, prev *Packet, iter int, sample bool) (bool, error) {
	var v bool
	if n.Test == TestConverged {
		if prev != nil {
			eq, err := packetsEqual(cur, prev)
			if err != nil {
				return false, err
			}
			v = eq
		}
	} else {
		args := make([]string, len(n.TestArgs))
		for i, a := range n.TestArgs {
			args[i] = strings.ReplaceAll(a, "{iter}", strconv.Itoa(iter))
		}
		tn := &Node{ID: n.ID, Type: TypeCondition, Test: n.Test, Pattern: n.Pattern, Op: n.Op, Value: n.Value,
			Program: n.TestProgram, Args: args, Timeout: n.Timeout, Env: n.Env}
		oc := r.execCondition(ctx, tn, inPkt{port: "in", pkt: cur}, sample)
		if oc.Result.Status != StOK {
			return false, errors.New(oc.Result.Message)
		}
		v = oc.Result.Branch == "true"
	}
	if n.Negate {
		v = !v
	}
	return v, nil
}

// packetsEqual confronta il contenuto di due pacchetti.
func packetsEqual(a, b *Packet) (bool, error) {
	if a.Len() != b.Len() {
		return false, nil
	}
	ra, err := a.Open()
	if err != nil {
		return false, err
	}
	defer ra.Close()
	rb, err := b.Open()
	if err != nil {
		return false, err
	}
	defer rb.Close()
	ba, bb := make([]byte, 256<<10), make([]byte, 256<<10)
	for {
		na, ea := io.ReadFull(ra, ba)
		nb, eb := io.ReadFull(rb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		if ea != nil || eb != nil {
			return (ea == io.EOF || ea == io.ErrUnexpectedEOF) && (eb == io.EOF || eb == io.ErrUnexpectedEOF), nil
		}
	}
}

// iterResult è l'esito di un giro del corpo.
type iterResult struct {
	out      *Packet
	err      []byte
	code     int
	fail     string
	timedOut bool
	memLimit bool
}

func (r *Runner) execRepeat(ctx context.Context, n *Node, ins []inPkt, sample bool) *Outcome {
	tmp, err := r.nodeTemp(n, "")
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(tmp)
	// Ingressi costanti: si scrivono una volta sola.
	consts := map[string]string{}
	var cur *Packet
	for _, ip := range ins {
		if ip.port == "in" {
			cur = ip.pkt
			continue
		}
		f := filepath.Join(tmp, ip.port)
		if err := ip.pkt.WriteFile(f); err != nil {
			return fail(err.Error())
		}
		consts[ip.port] = f
	}
	if cur == nil {
		cur = &Packet{}
	}
	start := *cur
	cur = &start
	var prev *Packet
	var errb bytes.Buffer
	maxIter := n.MaxIterations()
	limit := maxIter
	if r.opt.Mode == ModeSample && limit > PreviewIters {
		limit = PreviewIters
	}
	iters, reached := 0, false
	for {
		if ctx.Err() != nil {
			return fail(ctx.Err().Error())
		}
		if n.Check == CheckBefore {
			ok, err := r.loopTest(ctx, n, cur, prev, iters+1, sample)
			if err != nil {
				return fail(i18n.T("eng.repeat.test_failed", iters+1, err.Error()))
			}
			if !ok {
				break
			}
			if iters >= limit {
				reached = true
				break
			}
		}
		iters++
		ir := r.runIteration(ctx, n, cur, consts, iters, tmp, sample)
		errb.Write(ir.err)
		if ir.fail != "" {
			res := Result{Status: StError, ExitCode: ir.code, TimedOut: ir.timedOut, MemLimit: ir.memLimit,
				Message: i18n.T("eng.repeat.iter_failed", iters, ir.fail), Iterations: iters}
			res.Err = makePreview(errb.Bytes())
			return &Outcome{Result: res, Outputs: map[string]*Packet{}}
		}
		ir.out.Code = ir.code
		prev, cur = cur, ir.out
		if n.Check != CheckBefore {
			ok, err := r.loopTest(ctx, n, cur, prev, iters, sample)
			if err != nil {
				return fail(i18n.T("eng.repeat.test_failed", iters, err.Error()))
			}
			if ok {
				break
			}
			if iters >= limit {
				reached = true
				break
			}
		}
	}
	res := Result{Status: StOK, ExitCode: cur.Code, Iterations: iters}
	cut := reached && limit < maxIter
	switch {
	case cut:
		res.Partial = true
		res.Message = i18n.T("eng.repeat.preview_cut", iters, maxIter)
	case reached && n.MaxFail:
		res.Status = StError
		res.Message = i18n.T("eng.repeat.limit_error", maxIter)
		res.Err = makePreview(errb.Bytes())
		return &Outcome{Result: res, Outputs: map[string]*Packet{}}
	case reached:
		res.Message = i18n.T("eng.repeat.limit", maxIter)
	case iters == 0:
		res.Message = i18n.T("eng.repeat.none")
	case n.Test == TestConverged && !n.Negate:
		res.Message = i18n.T("eng.repeat.converged", iters)
	default:
		res.Message = i18n.T("eng.repeat.done", iters)
	}
	out := *cur
	out.Sample = sample || cut
	res.Out = previewPacket(&out)
	res.Err = makePreview(errb.Bytes())
	return &Outcome{Result: res, Outputs: map[string]*Packet{
		"out": &out,
		"err": {Data: errb.Bytes(), Sample: sample},
	}}
}

// runIteration esegue un giro del corpo sui dati cur.
func (r *Runner) runIteration(ctx context.Context, n *Node, cur *Packet, consts map[string]string, iter int, base string, sample bool) iterResult {
	if n.Body == "pipeline" {
		extra := map[string]string{"iter": strconv.Itoa(iter)}
		oc := r.execSub(ctx, n, cur, extra, sample)
		ir := iterResult{code: oc.Result.ExitCode, out: oc.Outputs["out"]}
		if p := oc.Outputs["err"]; p != nil {
			ir.err, _ = p.Bytes()
		} else if oc.Result.Err != nil {
			ir.err = []byte(oc.Result.Err.Text)
		}
		if oc.Result.Status != StOK {
			ir.fail = oc.Result.Message
		}
		if ir.out == nil {
			ir.out = &Packet{}
		}
		return ir
	}
	tmp := filepath.Join(base, "iter"+strconv.Itoa(iter))
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return iterResult{fail: err.Error(), out: &Packet{}}
	}
	defer os.RemoveAll(tmp)
	extra := map[string]string{"tmp": tmp, "iter": strconv.Itoa(iter), "cpus": strconv.Itoa(maxInt(n.CPUs, 1))}
	for port, f := range consts {
		extra[port] = f
	}
	inF := filepath.Join(tmp, "in")
	if r.usesPlaceholder(n, "in") || n.Input == "file" || n.Host != "" || n.Container != "" {
		if err := cur.WriteFile(inF); err != nil {
			return iterResult{fail: err.Error(), out: &Packet{}}
		}
	}
	extra["in"] = inF
	outF := filepath.Join(tmp, "out")
	if n.Output == "file" {
		extra["out"] = outF
	}
	argv, err := r.buildArgv(n, n.Body == "script", tmp, extra)
	if err != nil {
		return iterResult{fail: err.Error(), out: &Packet{}}
	}
	pr := r.runProc(ctx, n, argv, cur, n.Input != "none" && n.Input != "file")
	ir := iterResult{out: pr.out, err: pr.stderr, code: pr.code, timedOut: pr.timedOut}
	switch {
	case pr.err != nil:
		ir.fail = pr.err.Error()
		ir.memLimit = errors.Is(pr.err, ErrMemLimit)
		ir.code = -1
	case pr.timedOut:
		ir.fail = fmt.Sprintf(i18n.T("eng.msg.timeout"), r.timeout(n))
	case !n.okCode(pr.code):
		ir.fail = fmt.Sprintf(i18n.T("eng.msg.exit_code"), pr.code)
	}
	if ir.fail != "" {
		return ir
	}
	if n.Output == "file" {
		st, err := os.Stat(outF)
		if err != nil {
			ir.fail = i18n.T("eng.msg.no_out_err") + err.Error()
			return ir
		}
		if st.Size() > int64(SpoolThreshold) {
			if dir, err := SpoolDir(); err == nil {
				dst := filepath.Join(dir, filepath.Base(base)+"-it"+strconv.Itoa(iter))
				if os.Rename(outF, dst) == nil {
					ir.out = &Packet{File: dst, Size: st.Size()}
					return ir
				}
			}
		}
		b, err := os.ReadFile(outF)
		if err != nil {
			ir.fail = err.Error()
			return ir
		}
		ir.out = &Packet{Data: b}
	}
	if n.CRLFToLF && ir.out.File == "" {
		ir.out = &Packet{Data: bytes.ReplaceAll(ir.out.Data, []byte("\r\n"), []byte("\n"))}
	}
	if ir.out == nil {
		ir.out = &Packet{}
	}
	return ir
}

// ------------------------------------------------------------- tentativi

// retryScale è il moltiplicatore delle risorse al tentativo attempt (da 1).
func retryScale(n *Node, attempt int) float64 {
	f := n.RetryFactor
	if f <= 0 || attempt <= 1 {
		return 1
	}
	return math.Pow(f, float64(attempt-1))
}

// ScaledMem è il limite di memoria (MB) di un nodo al tentativo attempt.
func ScaledMem(n *Node, attempt int) int {
	if n.MemLimit <= 0 {
		return 0
	}
	return int(math.Round(float64(n.MemLimit) * retryScale(n, attempt)))
}

// ScaledTimeout è il timeout (secondi) di un nodo al tentativo attempt.
func ScaledTimeout(n *Node, attempt int) float64 {
	if n.Timeout <= 0 {
		return 0
	}
	return n.Timeout * retryScale(n, attempt)
}

// retriable dice se un errore del nodo giustifica un nuovo tentativo.
func retriable(n *Node, res Result) bool {
	if res.Status != StError {
		return false
	}
	if len(n.RetryCodes) == 0 || res.MemLimit || res.TimedOut {
		return true
	}
	for _, c := range n.RetryCodes {
		if c == res.ExitCode {
			return true
		}
	}
	return false
}

// execAttempts esegue il nodo con gli eventuali tentativi ripetuti (solo nel
// run completo: nell'anteprima un errore si mostra subito).
func (r *Runner) execAttempts(ctx context.Context, n *Node, ins []inPkt, active []inPkt, sample bool, send func(Result)) *Outcome {
	attempts := 1
	if r.opt.Mode == ModeFull && n.CanRetry() && n.Retries > 0 {
		attempts += n.Retries
	}
	var oc *Outcome
	for a := 1; ; a++ {
		nn := n
		if a > 1 {
			cp := *n
			cp.MemLimit = ScaledMem(n, a)
			cp.Timeout = ScaledTimeout(n, a)
			nn = &cp
		}
		oc = r.exec(ctx, nn, ins, active, sample)
		if a > 1 {
			oc.Result.Attempt = a
		}
		if a >= attempts || ctx.Err() != nil || !retriable(n, oc.Result) {
			if a > 1 {
				if oc.Result.Status == StOK {
					oc.Result.Message = joinMsg(i18n.T("eng.retry.ok", a, attempts), oc.Result.Message)
				} else {
					oc.Result.Message = joinMsg(i18n.T("eng.retry.failed", a, attempts), oc.Result.Message)
				}
			}
			return oc
		}
		send(Result{Node: n.ID, Mode: r.opt.Mode, Status: StRunning, Attempt: a + 1,
			Message: i18n.T("eng.retry.again", a, oc.Result.Message, a+1, attempts)})
	}
}

func joinMsg(a, b string) string {
	if b == "" {
		return a
	}
	return a + " — " + b
}
