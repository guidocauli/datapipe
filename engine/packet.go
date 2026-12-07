// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Pacchetti di dati tra i nodi: in memoria se piccoli, su disco se grandi.
package engine

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// SpoolThreshold è la dimensione oltre la quale un output va su disco.
var SpoolThreshold = 32 << 20

var (
	spoolMu  sync.Mutex
	spoolDir string
)

// SpoolDir restituisce (creandola) la cartella dei dati su disco del processo.
func SpoolDir() (string, error) {
	spoolMu.Lock()
	defer spoolMu.Unlock()
	if spoolDir != "" {
		return spoolDir, nil
	}
	d, err := os.MkdirTemp("", "pipenode-spool-")
	if err != nil {
		return "", err
	}
	spoolDir = d
	return d, nil
}

// CleanupSpool cancella i dati su disco; da chiamare all'uscita del programma.
func CleanupSpool() {
	spoolMu.Lock()
	defer spoolMu.Unlock()
	if spoolDir != "" {
		os.RemoveAll(spoolDir)
		spoolDir = ""
	}
}

// Len è la dimensione dei dati.
func (p *Packet) Len() int64 {
	if p == nil {
		return 0
	}
	if p.File != "" {
		return p.Size
	}
	return int64(len(p.Data))
}

// Open restituisce un lettore dei dati.
func (p *Packet) Open() (io.ReadCloser, error) {
	if p == nil {
		return io.NopCloser(bytes.NewReader(nil)), nil
	}
	if p.File != "" {
		f, err := os.Open(p.File)
		if err != nil {
			return nil, err
		}
		if p.whole(f) {
			return f, nil
		}
		return struct {
			io.Reader
			io.Closer
		}{io.NewSectionReader(f, p.Off, p.Size), f}, nil
	}
	return io.NopCloser(bytes.NewReader(p.Data)), nil
}

// Bytes carica i dati in memoria (per i consumatori che ne hanno bisogno).
func (p *Packet) Bytes() ([]byte, error) {
	if p == nil {
		return nil, nil
	}
	if p.File != "" {
		if !p.wholeFile() {
			rc, err := p.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
		return os.ReadFile(p.File)
	}
	return p.Data, nil
}

// Head restituisce al massimo n byte iniziali.
func (p *Packet) Head(n int) []byte {
	if p == nil {
		return nil
	}
	if p.File == "" {
		if len(p.Data) > n {
			return p.Data[:n]
		}
		return p.Data
	}
	f, err := p.Open()
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, int64(n)))
	return b
}

// WriteFile scrive i dati in path (con un hard link se possibile).
func (p *Packet) WriteFile(path string) error {
	if p != nil && p.File != "" {
		os.Remove(path)
		if p.wholeFile() && os.Link(p.File, path) == nil {
			return nil
		}
		src, err := p.Open()
		if err != nil {
			return err
		}
		defer src.Close()
		dst, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(dst, src); err != nil {
			dst.Close()
			return err
		}
		return dst.Close()
	}
	var data []byte
	if p != nil {
		data = p.Data
	}
	return os.WriteFile(path, data, 0o644)
}

// Hash è lo SHA-256 dei dati (in esadecimale).
func (p *Packet) Hash() string {
	if p != nil && p.File != "" {
		// I file su disco si leggono una volta sola: l'hash resta in memoria
		// finché file, intervallo, dimensione e data non cambiano.
		if st, err := os.Stat(p.File); err == nil {
			key := fmt.Sprintf("%s|%d|%d|%d|%d", p.File, p.Off, p.Size, st.Size(), st.ModTime().UnixNano())
			if v, ok := hashMemo.Load(key); ok {
				return v.(string)
			}
			h := p.hashNow()
			hashMemo.Store(key, h)
			return h
		}
	}
	return p.hashNow()
}

var hashMemo sync.Map

func (p *Packet) hashNow() string {
	h := sha256.New()
	if rc, err := p.Open(); err == nil {
		io.Copy(h, rc)
		rc.Close()
	}
	return hex.EncodeToString(h.Sum(nil))
}

// memSize è l'occupazione in memoria (per il tetto della cache).
func (p *Packet) memSize() int {
	if p == nil {
		return 0
	}
	return len(p.Data)
}

// spoolWriter tiene i dati in memoria fino a SpoolThreshold, poi passa a un file.
// Con max > 0 conserva al massimo max byte (anteprima) e segnala il troncamento.
type spoolWriter struct {
	buf   bytes.Buffer
	f     *os.File
	w     *bufio.Writer
	size  int64
	max   int64
	trunc bool
	err   error
}

func (s *spoolWriter) Write(p []byte) (int, error) {
	n := len(p)
	if s.max > 0 {
		room := s.max - s.size
		if room <= 0 {
			s.trunc = true
			return n, nil
		}
		if int64(len(p)) > room {
			p = p[:room]
			s.trunc = true
		}
	}
	s.size += int64(len(p))
	if s.f == nil && s.buf.Len()+len(p) > SpoolThreshold && s.err == nil {
		dir, err := SpoolDir()
		if err == nil {
			s.f, err = os.CreateTemp(dir, "out-")
		}
		if err != nil {
			s.err = err
		} else {
			s.w = bufio.NewWriterSize(s.f, 1<<20)
			s.w.Write(s.buf.Bytes())
			s.buf = bytes.Buffer{}
		}
	}
	if s.f != nil {
		if _, err := s.w.Write(p); err != nil && s.err == nil {
			s.err = err
		}
		return n, nil
	}
	s.buf.Write(p)
	return n, nil
}

// packet chiude lo scrittore e restituisce il pacchetto con i dati raccolti.
func (s *spoolWriter) packet(code int, sample bool) (*Packet, error) {
	if s.f != nil {
		if err := s.w.Flush(); err != nil && s.err == nil {
			s.err = err
		}
		name := s.f.Name()
		s.f.Close()
		s.f = nil
		if s.err != nil {
			return nil, s.err
		}
		return &Packet{File: name, Size: s.size, Code: code, Sample: sample}, nil
	}
	return &Packet{Data: s.buf.Bytes(), Code: code, Sample: sample}, s.err
}

func (s *spoolWriter) bytesHead(n int) []byte {
	if s.f == nil {
		b := s.buf.Bytes()
		if len(b) > n {
			return b[:n]
		}
		return b
	}
	return nil
}

// fileFromPath crea un pacchetto che punta a un file esistente (senza copiarlo).
func fileFromPath(path string, size int64) *Packet {
	abs, _ := filepath.Abs(path)
	return &Packet{File: abs, Size: size}
}

// countLinesReader conta le righe leggendo a blocchi.
func countLinesReader(r io.Reader) int {
	buf := make([]byte, 256<<10)
	n, last := 0, byte('\n')
	any := false
	for {
		k, err := r.Read(buf)
		if k > 0 {
			any = true
			n += bytes.Count(buf[:k], []byte{'\n'})
			last = buf[k-1]
		}
		if err != nil {
			break
		}
	}
	if any && last != '\n' {
		n++
	}
	return n
}

// previewPacket costruisce l'anteprima di un pacchetto senza caricarlo tutto.
func previewPacket(p *Packet) *Preview {
	if p == nil || p.File == "" {
		var d []byte
		if p != nil {
			d = p.Data
		}
		return makePreview(d)
	}
	pv := makePreview(p.Head(previewBytes + 1))
	pv.Size = int(p.Size)
	if p.Size > previewBytes {
		pv.Truncated = true
	}
	pv.Lines = countLinesFile(p)
	return pv
}

// countLinesFile conta le righe di un pacchetto su disco leggendo più parti
// del file in parallelo (i file grandi stanno spesso su storage veloce).
func countLinesFile(p *Packet) int {
	const part = 64 << 20
	if p.Size <= part {
		if rc, err := p.Open(); err == nil {
			defer rc.Close()
			return countLinesReader(rc)
		}
		return 0
	}
	f, err := os.Open(p.File)
	if err != nil {
		return 0
	}
	defer f.Close()
	k := int((p.Size + part - 1) / part)
	counts := make([]int, k)
	workers := runtime.NumCPU()
	if workers > k {
		workers = k
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 1<<20)
			for i := range jobs {
				off, end := int64(i)*part, int64(i+1)*part
				if end > p.Size {
					end = p.Size
				}
				for off < end {
					want := int64(len(buf))
					if end-off < want {
						want = end - off
					}
					n, err := f.ReadAt(buf[:want], p.Off+off)
					counts[i] += bytes.Count(buf[:n], []byte{'\n'})
					off += int64(n)
					if err != nil || n == 0 {
						break
					}
				}
			}
		}()
	}
	for i := 0; i < k; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	total := 0
	for _, c := range counts {
		total += c
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, p.Off+p.Size-1); err == nil && last[0] != '\n' {
		total++
	}
	return total
}

// whole dice se il pacchetto copre l'intero file aperto in f.
func (p *Packet) whole(f *os.File) bool {
	if p.Off != 0 {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Size() == p.Size
}

func (p *Packet) wholeFile() bool {
	if p.Off != 0 {
		return false
	}
	st, err := os.Stat(p.File)
	return err == nil && st.Size() == p.Size
}
