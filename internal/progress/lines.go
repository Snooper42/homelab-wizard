package progress

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"

	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Lines sends each line written to it to Emit, and keeps the last few
// so an error can say what went wrong.
type Lines struct {
	Emit func(string)
	Step func(ui.StepEvent) // a progress step; nil leaves them out
	// Apps reads Compose's lines into a row per app (job:app events), and
	// gives the log their plain text; nil passes the lines on as they are.
	Apps   *Tracker
	AppRow func(Update)
	mu     sync.Mutex
	buf    []byte
	tail   []string
}

func (w *Lines) Write(p []byte) (int, error) {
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
func (w *Lines) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.line(string(w.buf))
	w.buf = nil
}

func (w *Lines) line(s string) {
	if s = strings.TrimRight(s, " \t"); strings.TrimSpace(s) == "" {
		return
	}
	if strings.HasPrefix(s, stepPrefix) {
		var ev struct{ Data ui.StepEvent }
		if json.Unmarshal([]byte(s), &ev) == nil && w.Step != nil {
			w.Step(ev.Data)
		}
		return
	}
	if w.Apps != nil {
		ups, text := w.Apps.Line(s)
		for _, u := range ups {
			w.AppRow(u)
		}
		if s = text; s == "" {
			return
		}
	}
	w.Emit(s)
	if w.tail = append(w.tail, strings.TrimSpace(s)); len(w.tail) > 6 {
		w.tail = w.tail[1:]
	}
}

// stepPrefix starts the CLI's progress lines (ui.Step).
const stepPrefix = `{"schema":1,"type":"step"`

// Why is what a command that failed said last about it: the CLI's "✗"
// line (ui.Fail) when there is one, else its last line.
func (w *Lines) Why() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if why := Why(w.tail); why != "" {
		return why
	}
	if len(w.tail) > 0 {
		return w.tail[len(w.tail)-1]
	}
	return ""
}

// Tail is the last lines written.
func (w *Lines) Tail() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.tail, "\n")
}

// Why is the reason a homelab command gave for stopping: its last "✗" line, or "" for none.
func Why(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if why, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "✗ "); ok {
			return strings.TrimSpace(why)
		}
	}
	return ""
}
