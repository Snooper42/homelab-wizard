// Package logwatch reads an app's log for what goes wrong in it: each error once, with how often and when last, and a
// plain name and a way to the fix for the ones the homelab knows (known.go). A renewal that failed every hour for days
// stood in one app's log alone (the owner's Mac, Dec 24, 2026): this is what looks there.
package logwatch

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Problem is one thing wrong in a log, however many lines said it.
type Problem struct {
	// Text is the line, without its time and level; Title is the plain name of a known one, "" for one the homelab
	// doesn't know.
	Text  string    `json:"text"`
	Title string    `json:"title,omitempty"`
	Known string    `json:"known,omitempty"` // its name in known.go
	Fix   *Fix      `json:"fix,omitempty"`
	Count int       `json:"count"`
	First time.Time `json:"first,omitzero"`
	Last  time.Time `json:"last,omitzero"`
	// Repeating is one that keeps coming back (Repeats), not one bad moment.
	Repeating bool `json:"repeating,omitempty"`
}

// Fix is the way to put a known problem right: the button's words, and where it goes ("setting:KEY", "page:Storage",
// "app:id", "connect", "backups", "restart", "renew": the domain's certificate).
type Fix struct {
	Label string `json:"label"`
	Go    string `json:"go"`
}

// Most is how many problems are kept, the known and the most frequent first; maxText how long a line may be.
const (
	Most    = 8
	maxText = 220
)

var (
	ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	// stamp is the time Docker puts before each line (--timestamps).
	stamp = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d))\s*`)
	// lead is what an app puts before its words: times, levels, its own name in brackets ("[Nest] 6  - 12/24/2026,
	// 12:00:01 AM   ERROR [Microservices:{"id":…}]" is Immich's).
	lead = regexp.MustCompile(`^(?:\s|[›»|✖✘❯•-]|\[Nest\]\s+\d+\s+-\s+\d\d?/\d\d?/\d{4}, \d\d?:\d\d:\d\d(?: [AP]M)?|\[[^\]]{1,80}\]|\d{4}[-/]\d\d[-/]\d\d(?:[T ]\d\d:\d\d(?::\d\d)?(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?)?|\d\d:\d\d:\d\d(?:[.,]\d+)?|(?i:error|fatal|panic|crit(?:ical)?|err|warn(?:ing)?|info)\b:?)+`)
	bad  = regexp.MustCompile(`\b(?:ERROR|FATAL|PANIC|CRIT(?:ICAL)?|ERR)\b|(?i:level"?[=:]\s*"?(?:error|fatal|panic|crit))|✖|\[(?i:error|fatal|crit)\]|^\s*(?:Error|error|FATAL|fatal|panic)\b`)
	// vary is what differs between two sayings of the same thing: numbers, and long hex or random names.
	vary = regexp.MustCompile(`\b[0-9a-fA-F]{8,}(?:-[0-9a-fA-F]{4,})*\b|\d+`)
)

type group struct {
	Problem
	order int
}

// Read finds the problems in a log, each line with Docker's time before it (or without, when it has none).
func Read(log string) []Problem {
	groups := map[string]*group{}
	before := "" // the last problem's words
	for line := range strings.Lines(log) {
		line = strings.TrimSpace(ansi.ReplaceAllString(line, ""))
		var at time.Time
		if m := stamp.FindStringSubmatch(line); m != nil {
			at, _ = time.Parse(time.RFC3339Nano, m[1])
			line = line[len(m[0]):]
		}
		if isHarmless(line) {
			continue
		}
		k := find(line)
		isBad := bad.MatchString(line)
		if k == nil && !isBad {
			continue
		}
		text := strings.TrimSpace(lead.ReplaceAllString(line, ""))
		if len(text) < 4 {
			continue
		}
		// An error and then its trace, which starts with the same words again, is one.
		if len(text) < len(before) && strings.HasSuffix(before, text) {
			before = ""
			continue
		}
		before = text
		key := vary.ReplaceAllString(text, "#")
		if k != nil {
			key = "known:" + k.id
		}
		g := groups[key]
		if g == nil {
			g = &group{Problem: Problem{Text: short(text), First: at}, order: len(groups)}
			if k != nil {
				g.Known, g.Title, g.Fix = k.id, k.title, k.fix
			}
			groups[key] = g
		}
		g.Count++
		if !at.IsZero() {
			g.Last = at
			if g.First.IsZero() {
				g.First = at
			}
		}
	}
	list := make([]*group, 0, len(groups))
	for _, g := range groups {
		list = append(list, g)
	}
	slices.SortFunc(list, func(a, b *group) int {
		return cmp.Or(-cmp.Compare(rank(a), rank(b)), -cmp.Compare(a.Count, b.Count), cmp.Compare(a.order, b.order))
	})
	out := []Problem{}
	for _, g := range list[:min(len(list), Most)] {
		out = append(out, g.Problem)
	}
	return out
}

// rank puts the known ones first: they have a name and a way out.
func rank(g *group) int {
	if g.Known != "" {
		return 1
	}
	return 0
}

func short(text string) string {
	if r := []rune(text); len(r) > maxText {
		return string(r[:maxText-1]) + "…"
	}
	return text
}

// What keeps coming back: said at least repeats times, over at least spread, and still in the last recent.
const (
	repeats = 5
	spread  = 4 * time.Hour
	recent  = 3 * time.Hour
)

// Repeats reports whether p keeps coming back as of now: an hourly job that fails each time does; a restart that logged
// fifty errors in one minute doesn't, nor does one that was put right this morning.
func (p Problem) Repeats(now time.Time) bool {
	return p.Count >= repeats && p.Last.Sub(p.First) >= spread && now.Sub(p.Last) <= recent
}
