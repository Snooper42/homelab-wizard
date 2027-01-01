package notify

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// The daily summary: the alerts whose kind waits for it, sent together once
// a day. Each is kept until then as its title and first line.

// Waiting is an alert that waits for the daily summary.
type Waiting struct {
	At   time.Time `json:"at"`
	Kind Kind      `json:"kind"`
	Line string    `json:"line"`
}

const (
	summaryMost  = 100 // kept, the newest
	summaryShown = 12  // named in one summary; more are counted
	summaryLine  = 160
)

func summaryPath(root string) string { return filepath.Join(root, "data", "alerts-summary.json") }

// summaryWords is m in one line: "Apps updated tonight: Updated: Komga".
func summaryWords(m Message) string {
	title, body := m.Title, m.Body
	if m.Kept != "" {
		title, body = m.Kept, "" // never an amount of money in a file
	}
	line := strings.TrimSpace(strings.TrimPrefix(title, "Homelab:"))
	if first, _, _ := strings.Cut(strings.TrimSpace(body), "\n"); first != "" {
		line += ": " + first
	}
	if r := []rune(line); len(r) > summaryLine {
		line = string(r[:summaryLine]) + "…"
	}
	if r := []rune(line); len(r) > 0 {
		line = strings.ToUpper(string(r[:1])) + string(r[1:])
	}
	return line
}

// KeepForSummary keeps m for the next daily summary.
func KeepForSummary(root string, m Message, at time.Time) error {
	if err := os.MkdirAll(filepath.Dir(summaryPath(root)), 0o755); err != nil { // #nosec G301 -- data/, as every record there
		return err
	}
	return lockedfile.Update(summaryPath(root), 0o600, func(old []byte) ([]byte, bool) {
		var list []Waiting
		_ = json.Unmarshal(old, &list)
		list = append(list, Waiting{At: at, Kind: m.Kind, Line: summaryWords(m)})
		if len(list) > summaryMost {
			list = list[len(list)-summaryMost:]
		}
		data, err := json.Marshal(list)
		return data, err == nil
	})
}

// SummaryDue takes out what waits for a summary whose hour has come, nil
// before then or while the alerts are paused.
func SummaryDue(root string, p Prefs, now time.Time) (due []Waiting) {
	if _, err := os.Stat(summaryPath(root)); err != nil || p.Paused(now) {
		return nil
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), p.Hour(), 0, 0, 0, now.Location())
	if now.Before(at) {
		at = at.AddDate(0, 0, -1)
	}
	_ = lockedfile.Update(summaryPath(root), 0o600, func(old []byte) ([]byte, bool) {
		var list, left []Waiting
		_ = json.Unmarshal(old, &list)
		for _, w := range list {
			if w.At.Before(at) {
				due = append(due, w)
			} else {
				left = append(left, w)
			}
		}
		if len(due) == 0 {
			return nil, false
		}
		if len(left) == 0 {
			return nil, true
		}
		data, err := json.Marshal(left)
		if err != nil {
			due = nil
		}
		return data, err == nil
	})
	return due
}

// Summary is what waited, as one alert, of the kinds keep says; false when
// none is left.
func Summary(list []Waiting, keep func(Kind) bool) (Message, bool) {
	var lines []string
	for _, w := range list {
		if keep(w.Kind) {
			lines = append(lines, w.Line)
		}
	}
	n := len(lines)
	if n == 0 {
		return Message{}, false
	}
	if n > summaryShown {
		lines = append(lines[:summaryShown], fmt.Sprintf("and %d more", n-summaryShown))
	}
	title := "Your daily summary"
	if n > 1 {
		title = fmt.Sprintf("Your daily summary: %d alerts", n)
	}
	return Message{Title: title, Body: strings.Join(lines, "\n"), Priority: 3, Tags: []string{"clipboard"}}, true
}
