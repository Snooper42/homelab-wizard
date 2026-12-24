package progress

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestLinesTakesTheSteps(t *testing.T) {
	var lines []string
	var steps []ui.StepEvent
	w := &Lines{Emit: func(s string) { lines = append(lines, s) }, Step: func(s ui.StepEvent) { steps = append(steps, s) }}
	var out bytes.Buffer
	u := &ui.UI{Out: &out, Progress: true}
	u.Step(2, 5, "Updating %s", "vikunja")
	_, _ = w.Write([]byte(" Container vikunja  Started\n" + out.String() + "  ✓ done"))
	w.Flush()
	if len(steps) != 1 || steps[0] != (ui.StepEvent{N: 2, Total: 5, Text: "Updating vikunja"}) {
		t.Errorf("steps: %+v", steps)
	}
	if strings.Join(lines, "|") != " Container vikunja  Started|  ✓ done" {
		t.Errorf("lines: %q", lines)
	}
	// Without a step handler, a step line is left out, not shown as JSON.
	lines = nil
	w = &Lines{Emit: func(s string) { lines = append(lines, s) }}
	_, _ = w.Write(out.Bytes())
	if len(lines) != 0 {
		t.Errorf("shown: %q", lines)
	}
}

// Why a command failed is its own last "✗" line, wherever it stands among the last ones; without one, its last line.
func TestLinesSayWhy(t *testing.T) {
	w := &Lines{Emit: func(string) {}}
	if w.Why() != "" || w.Tail() != "" {
		t.Errorf("before any line: %q %q", w.Why(), w.Tail())
	}
	_, _ = w.Write([]byte("one\ntwo\r\n   \nthree\nfour\nfive\nsix\nseven"))
	w.Flush()
	if w.Tail() != "two\nthree\nfour\nfive\nsix\nseven" || w.Why() != "seven" {
		t.Errorf("%q, because %q", w.Tail(), w.Why())
	}
	_, _ = w.Write([]byte("  ✗ first\n  ✗ The folder does not exist \nexit status 1\n"))
	if w.Why() != "The folder does not exist" {
		t.Errorf("because %q", w.Why())
	}
}
