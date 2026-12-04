// DataPipe — Guido Cauli <guido.cauli@gmail.com>
//
// Parallelismo sui dati: l'input di un filtro riga per riga viene diviso in parti
// (ai confini di riga), le parti girano su core diversi e i risultati vengono
// ricomposti in ordine, oppure passati a un comando di riduzione (es. sort -m).
package engine

import (
	"errors"
	"github.com/guidocauli/datapipe/i18n"

	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// MinParallelBytes: sotto questa dimensione dividere l'input non conviene.
var MinParallelBytes int64 = 256 << 10

// parallelizable dice se un nodo può dividere il proprio input.
func parallelizable(n *Node) bool {
	if n.Parallel == 0 || n.Parallel == 1 {
		return false
	}
	if n.Type != TypeCommand && n.Type != TypeScript {
		return false
	}
	if n.Host != "" || n.Container != "" || n.NumInputs() != 1 || n.Frozen {
		return false
	}
	if n.Input == "file" || n.Input == "none" || n.Output == "file" {
		return false
	}
	// Un comando che ha bisogno dell'input intero dà risultati diversi sulle
	// parti, a meno che un comando di riduzione non le ricomponga.
	if n.HasFlag(FlagFullInput) && strings.TrimSpace(n.Reduce) == "" {
		return false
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

// chunks restituisce in quante parti dividere l'input del nodo (1 = nessuna).
func (r *Runner) chunks(n *Node) int {
	if !parallelizable(n) {
		return 1
	}
	k := n.Parallel
	total := runtime.NumCPU()
	if r.opt.Pool != nil {
		total = r.opt.Pool.Total()
	}
	per := n.CPUs
	if per < 1 {
		per = 1
	}
	if k < 0 || k*per > total {
		k = total / per
	}
	if k < 1 {
		k = 1
	}
	return k
}

// chunksFor tiene conto anche della dimensione dell'input.
func (r *Runner) chunksFor(n *Node, in *Packet) int {
	k := r.chunks(n)
	if k <= 1 || in.Len() < MinParallelBytes {
		return 1
	}
	if max := int(in.Len() / (64 << 10)); k > max {
		k = max
	}
	if k < 1 {
		k = 1
	}
	return k
}

// splitPoints divide il pacchetto in k intervalli che terminano a fine riga.
func splitPoints(p *Packet, k int) ([][2]int64, error) {
	size := p.Len()
	var f *os.File
	if p.File != "" {
		var err error
		if f, err = os.Open(p.File); err != nil {
			return nil, err
		}
		defer f.Close()
	}
	next := func(off int64) int64 {
		// Primo byte dopo il primo '\n' a partire da off.
		buf := make([]byte, 64<<10)
		for off < size {
			var chunk []byte
			if f != nil {
				n, _ := f.ReadAt(buf, p.Off+off)
				if n == 0 {
					return size
				}
				chunk = buf[:n]
			} else {
				end := off + int64(len(buf))
				if end > size {
					end = size
				}
				chunk = p.Data[off:end]
			}
			if i := bytes.IndexByte(chunk, '\n'); i >= 0 {
				return off + int64(i) + 1
			}
			off += int64(len(chunk))
		}
		return size
	}
	var parts [][2]int64
	start := int64(0)
	for i := 1; i <= k && start < size; i++ {
		end := size
		if i < k {
			end = next(size * int64(i) / int64(k))
			if end <= start {
				continue
			}
		}
		parts = append(parts, [2]int64{start, end})
		start = end
	}
	return parts, nil
}

// slice restituisce il pacchetto ridotto all'intervallo [a, b).
func (p *Packet) slice(a, b int64) *Packet {
	if p.File != "" {
		return &Packet{File: p.File, Off: p.Off + a, Size: b - a, Code: p.Code, Sample: p.Sample}
	}
	return &Packet{Data: p.Data[a:b], Code: p.Code, Sample: p.Sample}
}

type partResult struct {
	out  *Packet
	err  []byte
	code int
	fail string
}

// execParallel esegue il nodo su k parti dell'input in parallelo.
func (r *Runner) execParallel(ctx context.Context, n *Node, in *Packet, k int, sample bool) *Outcome {
	parts, err := splitPoints(in, k)
	if err != nil {
		return fail(err.Error())
	}
	results := make([]partResult, len(parts))
	var wg sync.WaitGroup
	for i, pt := range parts {
		wg.Add(1)
		go func(i int, pt [2]int64) {
			defer wg.Done()
			tmp, err := os.MkdirTemp("", "datapipe-"+n.ID+"-")
			if err != nil {
				results[i].fail = err.Error()
				return
			}
			defer os.RemoveAll(tmp)
			extra := map[string]string{"tmp": tmp, "cpus": strconv.Itoa(maxInt(n.CPUs, 1)), "part": strconv.Itoa(i + 1)}
			argv, err := r.buildArgv(n, n.Type == TypeScript, tmp, extra)
			if err != nil {
				results[i].fail = err.Error()
				return
			}
			pr := r.runProc(ctx, n, argv, in.slice(pt[0], pt[1]), true)
			res := partResult{out: pr.out, err: pr.stderr, code: pr.code}
			switch {
			case pr.err != nil:
				res.fail = pr.err.Error()
			case pr.timedOut:
				res.fail = "timeout"
			case !n.okCode(pr.code):
				res.fail = fmt.Sprintf(i18n.T("eng.msg.exit_code"), pr.code)
			case pr.outTrunc:
				res.fail = i18n.T("eng.msg.too_big_preview")
			}
			results[i] = res
		}(i, pt)
	}
	wg.Wait()

	var errb bytes.Buffer
	code := 0
	for i, pr := range results {
		errb.Write(pr.err)
		if pr.fail != "" {
			o := fail(fmt.Sprintf(i18n.T("eng.parallel.part"), i+1, len(parts), pr.fail))
			o.Result.Err = makePreview(errb.Bytes())
			return o
		}
	}
	// Exit code complessivo: 0 se almeno una parte è uscita con 0 (come grep che
	// trova qualcosa in una sola parte), altrimenti quello della prima parte.
	if len(results) > 0 {
		code = results[0].code
		for _, pr := range results {
			if pr.code == 0 {
				code = 0
			}
		}
	}
	var out *Packet
	msg := fmt.Sprintf(i18n.T("eng.parallel.summary"), len(parts))
	if red := strings.TrimSpace(n.Reduce); red != "" {
		out, err = r.reduce(ctx, n, red, results)
		if err != nil {
			o := fail(i18n.T("eng.parallel.reduce") + err.Error())
			o.Result.Err = makePreview(errb.Bytes())
			return o
		}
		msg += i18n.T("eng.parallel.recombined") + strings.Fields(red)[0]
	} else {
		sw := &spoolWriter{}
		if r.opt.Mode == ModeSample {
			sw.max = 16 << 20
		}
		for _, pr := range results {
			if rc, err := pr.out.Open(); err == nil {
				io.Copy(sw, rc)
				rc.Close()
			}
		}
		if out, err = sw.packet(code, sample); err != nil {
			return fail(err.Error())
		}
	}
	out.Code, out.Sample = code, sample
	res := Result{Status: StOK, ExitCode: code, Message: msg}
	res.Out = previewPacket(out)
	res.Err = makePreview(errb.Bytes())
	return &Outcome{Result: res, Outputs: map[string]*Packet{
		"out": out,
		"err": {Data: errb.Bytes(), Code: code, Sample: sample},
	}}
}

// reduce esegue il comando di riduzione: {parts} diventa l'elenco dei file
// delle parti; senza {parts} le parti arrivano concatenate su stdin.
func (r *Runner) reduce(ctx context.Context, n *Node, line string, parts []partResult) (*Packet, error) {
	tmp, err := os.MkdirTemp("", "datapipe-"+n.ID+"-reduce-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	words := SplitArgs(r.subst(line, map[string]string{"cpus": strconv.Itoa(maxInt(n.CPUs, 1))}))
	if len(words) == 0 {
		return nil, errors.New(i18n.T("eng.err.empty_cmd"))
	}
	var files []string
	for i, p := range parts {
		f := filepath.Join(tmp, fmt.Sprintf("part.%03d", i+1))
		if err := p.out.WriteFile(f); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	usesParts := false
	var argv []string
	for _, w := range words {
		if w == "{parts}" {
			argv = append(argv, files...)
			usesParts = true
			continue
		}
		argv = append(argv, w)
	}
	prog, err := r.lookProgram(argv[0])
	if err != nil {
		return nil, err
	}
	argv[0] = prog
	stdin := &Packet{}
	if !usesParts {
		sw := &spoolWriter{}
		for _, p := range parts {
			if rc, err := p.out.Open(); err == nil {
				io.Copy(sw, rc)
				rc.Close()
			}
		}
		if stdin, err = sw.packet(0, false); err != nil {
			return nil, err
		}
	}
	rn := *n
	rn.Timeout = n.Timeout
	pr := r.runProc(ctx, &rn, argv, stdin, true)
	switch {
	case pr.err != nil:
		return nil, pr.err
	case pr.timedOut:
		return nil, fmt.Errorf("timeout")
	case pr.code != 0:
		return nil, fmt.Errorf(i18n.T("eng.err.exit_code_msg"), pr.code, strings.TrimSpace(string(pr.stderr)))
	}
	return pr.out, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
