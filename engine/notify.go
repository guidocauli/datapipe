// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Notifiche email a fine esecuzione (SMTP o sendmail locale).
package engine

import (
	"github.com/guidocauli/pipenode-studio/i18n"

	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type MailConfig struct {
	To       []string
	From     string
	SMTP     string // host:porta; vuoto = sendmail locale
	User     string
	Password string // se vuoto: variabile PNS_SMTP_PASSWORD
	OnlyErr  bool
	Version  string
}

// RunSummary riassume un'esecuzione per log e notifiche.
type RunSummary struct {
	Pipeline string
	Path     string
	Mode     string
	Start    time.Time
	Duration time.Duration
	Lines    []string
	Failed   int
	Err      error
}

// StatusText restituisce il nome di uno stato nella lingua attiva.
func StatusText(st string) string {
	switch st {
	case StOK, StError, StSkipped, StBlocked, StWaiting, StRunning, StCancelled:
		return i18n.T("status." + st)
	}
	return st
}

// StatusWord è come StatusText, con gli errori in maiuscolo (riepiloghi testuali).
func StatusWord(st string) string {
	if st == StError {
		return i18n.T("status.error_upper")
	}
	return StatusText(st)
}

// Summarize costruisce il riassunto di un'esecuzione.
func Summarize(p *Pipeline, path, mode string, start time.Time, outs map[string]*Outcome, runErr error) RunSummary {
	s := RunSummary{Pipeline: p.Name, Path: path, Mode: mode, Start: start, Duration: time.Since(start), Err: runErr}
	if s.Pipeline == "" {
		s.Pipeline = path
	}
	order, _ := p.Validate()
	for _, n := range order {
		oc := outs[n.ID]
		if oc == nil {
			continue
		}
		r := oc.Result
		line := fmt.Sprintf("%-10s %-28s %8.1f ms", StatusWord(r.Status), n.Name(), r.Duration)
		if r.Message != "" {
			line += "  " + r.Message
		}
		s.Lines = append(s.Lines, line)
		if r.Status == StError || r.Status == StBlocked {
			s.Failed++
		}
	}
	return s
}

func (s RunSummary) OK() bool { return s.Failed == 0 && s.Err == nil }

func (s RunSummary) Subject() string {
	st := i18n.T("eng.notify.completed")
	if !s.OK() {
		st = fmt.Sprintf(i18n.T("eng.notify.errors"), s.Failed)
		if s.Failed == 1 {
			st = i18n.T("eng.notify.one_error")
		}
		if s.Err != nil {
			st = i18n.T("status.error")
		}
	}
	return fmt.Sprintf("PipeNode Studio: %s — %s", s.Pipeline, st)
}

func (s RunSummary) Body(version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pipeline: %s\n", s.Pipeline)
	if s.Path != "" {
		fmt.Fprintf(&b, "File: %s\n", s.Path)
	}
	host, _ := os.Hostname()
	fmt.Fprintf(&b, i18n.T("eng.notify.host"), host, s.Start.Format("2006-01-02 15:04:05"), s.Duration.Round(time.Millisecond))
	if s.Err != nil {
		fmt.Fprintf(&b, i18n.T("eng.notify.error"), s.Err)
	}
	for _, l := range s.Lines {
		b.WriteString(l + "\n")
	}
	fmt.Fprintf(&b, "\n-- \nPipeNode Studio %s — Guido Cauli <guido.cauli@gmail.com>\n", version)
	return b.String()
}

// SendMail invia il riassunto secondo la configurazione.
func SendMail(cfg MailConfig, s RunSummary) error {
	if len(cfg.To) == 0 {
		return nil
	}
	if cfg.OnlyErr && s.OK() {
		return nil
	}
	from := cfg.From
	if from == "" {
		u := os.Getenv("USER")
		if u == "" {
			u = "pipenode"
		}
		h, _ := os.Hostname()
		from = u + "@" + h
	}
	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\nX-Mailer: PipeNode Studio %s\r\n\r\n",
		from, strings.Join(cfg.To, ", "), mimeWord(s.Subject()), time.Now().Format(time.RFC1123Z), cfg.Version)
	msg.WriteString(strings.ReplaceAll(s.Body(cfg.Version), "\n", "\r\n"))

	if cfg.SMTP == "" {
		sm, err := exec.LookPath("sendmail")
		if err != nil {
			for _, c := range []string{"/usr/sbin/sendmail", "/usr/lib/sendmail"} {
				if _, e := os.Stat(c); e == nil {
					sm, err = c, nil
				}
			}
		}
		if err != nil {
			return errors.New(i18n.T("eng.notify.no_smtp"))
		}
		cmd := exec.Command(sm, append([]string{"-i", "-f", from}, cfg.To...)...)
		cmd.Stdin = &msg
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("sendmail: %v %s", err, out)
		}
		return nil
	}
	host, _, err := net.SplitHostPort(cfg.SMTP)
	if err != nil {
		return fmt.Errorf(i18n.T("eng.notify.bad_smtp"), err)
	}
	var auth smtp.Auth
	if cfg.User != "" {
		pw := cfg.Password
		if pw == "" {
			pw = os.Getenv("PNS_SMTP_PASSWORD")
		}
		if pw == "" {
			pw, _ = LookupSecret("smtp")
		}
		auth = smtp.PlainAuth("", cfg.User, pw, host)
	}
	return smtp.SendMail(cfg.SMTP, auth, from, cfg.To, msg.Bytes())
}

func mimeWord(s string) string {
	for _, r := range s {
		if r > 127 {
			return "=?UTF-8?B?" + b64(s) + "?="
		}
	}
	return s
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func filepathGlob(dir, pat string) ([]string, error) { return filepath.Glob(filepath.Join(dir, pat)) }

// ------------------------------------------------------------------ pianificazione

// ScheduleUnits genera unità systemd (service + timer) e la riga crontab equivalente.
func ScheduleUnits(exe, pipelinePath, name, every string, extraArgs []string) (service, timer, cron string, err error) {
	onCal, cronExpr := "", ""
	switch every {
	case "hourly", "ogni-ora":
		onCal, cronExpr = "hourly", "0 * * * *"
	case "daily", "ogni-giorno":
		onCal, cronExpr = "*-*-* 02:00:00", "0 2 * * *"
	case "weekly", "ogni-settimana":
		onCal, cronExpr = "Mon *-*-* 03:00:00", "0 3 * * 1"
	default:
		if strings.TrimSpace(every) == "" {
			return "", "", "", errors.New(i18n.T("eng.schedule.freq"))
		}
		onCal = every
		cronExpr = i18n.T("eng.schedule.adapt") + every + ")"
	}
	args := append([]string{"run", pipelinePath, "-q"}, extraArgs...)
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = systemdQuote(a)
	}
	service = fmt.Sprintf(`# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
[Unit]
Description=PipeNode Studio: %s

[Service]
Type=oneshot
ExecStart=%s %s
`, name, systemdQuote(exe), strings.Join(quoted, " "))
	timer = fmt.Sprintf(i18n.T("eng.schedule.timer"), name, onCal)
	shArgs := make([]string, len(args))
	for i, a := range args {
		shArgs[i] = shq(a)
	}
	cron = fmt.Sprintf("%s %s %s", cronExpr, shq(exe), strings.Join(shArgs, " "))
	return service, timer, cron, nil
}

func systemdQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"'\\$%;") {
		return s
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", "$$", "%", "%%")
	return `"` + r.Replace(s) + `"`
}

// ------------------------------------------------------------------ osservazione di una cartella

type fileState struct {
	size int64
	mod  time.Time
}

// Watcher rileva i file nuovi o modificati in una cartella (per polling,
// così funziona ovunque); un file è pronto quando non cambia per un giro.
type Watcher struct {
	Dir     string
	Pattern string
	seen    map[string]fileState
	pending map[string]fileState
}

func NewWatcher(dir, pattern string) *Watcher {
	w := &Watcher{Dir: dir, Pattern: pattern, seen: map[string]fileState{}, pending: map[string]fileState{}}
	for f, st := range w.scan() {
		w.seen[f] = st
	}
	return w
}

func (w *Watcher) scan() map[string]fileState {
	pat := w.Pattern
	if pat == "" {
		pat = "*"
	}
	files, _ := filepathGlob(w.Dir, pat)
	out := map[string]fileState{}
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			out[f] = fileState{st.Size(), st.ModTime()}
		}
	}
	return out
}

// Poll restituisce i file nuovi o cambiati e ormai stabili.
func (w *Watcher) Poll() []string {
	var ready []string
	for f, st := range w.scan() {
		if old, ok := w.seen[f]; ok && old == st {
			continue
		}
		if p, ok := w.pending[f]; ok && p == st {
			ready = append(ready, f)
			w.seen[f] = st
			delete(w.pending, f)
			continue
		}
		w.pending[f] = st
	}
	sort.Strings(ready)
	return ready
}
