package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// stream runs c, sending its output line by line as events named event.
func (a *App) stream(c *exec.Cmd, event string) error {
	w := &lineWriter{emit: func(line string) { emitEvent(a.ctx, event, line) },
		step: func(s ui.StepEvent) { emitEvent(a.ctx, "cli:step", s) }}
	a.trackApps(w)
	// Steps of a longer job come as JSON lines, for the progress bar.
	c.Env = append(os.Environ(), "HOMELAB_PROGRESS=json")
	c.Stdout, c.Stderr = w, w
	err := c.Run()
	w.Flush()
	// A command that failed says why on the page in its own words, not
	// "exit status 1"; the whole log is in the sheet.
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if why := w.Why(); why != "" {
			return errors.New(why)
		}
	}
	return err
}

// trackApps has w read Compose's lines into a row per app, sent as
// "job:app" events (progress.Update) for the window that shows the job.
func (a *App) trackApps(w *lineWriter) {
	c, err := core.Catalog(a.root)
	if err != nil {
		return
	}
	w.apps = progress.New(c, core.Env(a.root))
	w.appRow = func(u progress.Update) { emitEvent(a.ctx, "job:app", u) }
}

// lineWriter sends each line written to it to emit, and keeps the last few
// so an error can say what went wrong.
type lineWriter struct {
	emit func(string)
	step func(ui.StepEvent) // a progress step; nil leaves them out
	// apps reads Compose's lines into a row per app (job:app events), and
	// gives the log their plain text; nil passes the lines on as they are.
	apps   *progress.Tracker
	appRow func(progress.Update)
	mu     sync.Mutex
	buf    []byte
	tail   []string
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexAny(w.buf, "\r\n")
		if i < 0 {
			break
		}
		w.line(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// Flush sends a last line that had no newline.
func (w *lineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.line(string(w.buf))
	w.buf = nil
}

func (w *lineWriter) line(s string) {
	if s = strings.TrimRight(s, " \t"); strings.TrimSpace(s) == "" {
		return
	}
	if strings.HasPrefix(s, stepPrefix) {
		var ev struct{ Data ui.StepEvent }
		if json.Unmarshal([]byte(s), &ev) == nil && w.step != nil {
			w.step(ev.Data)
		}
		return
	}
	if w.apps != nil {
		ups, text := w.apps.Line(s)
		for _, u := range ups {
			w.appRow(u)
		}
		if s = text; s == "" {
			return
		}
	}
	w.emit(s)
	if w.tail = append(w.tail, strings.TrimSpace(s)); len(w.tail) > 6 {
		w.tail = w.tail[1:]
	}
}

// stepPrefix starts the CLI's progress lines (ui.Step).
const stepPrefix = `{"schema":1,"type":"step"`

// Why is what a command that failed said last about it: the CLI's "✗"
// line (ui.Fail) when there is one, else its last line.
func (w *lineWriter) Why() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := len(w.tail) - 1; i >= 0; i-- {
		if why, ok := strings.CutPrefix(w.tail[i], "✗ "); ok {
			return strings.TrimSpace(why)
		}
	}
	if len(w.tail) > 0 {
		return w.tail[len(w.tail)-1]
	}
	return ""
}

// Tail is the last lines written.
func (w *lineWriter) Tail() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.tail, "\n")
}
