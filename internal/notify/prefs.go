package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// What an alert is about, and what the household chose for each: whether it
// comes at all, where, with a sound, at once or in the daily summary
// (Settings › Alerts). The computer's record keeps every alert whatever is
// chosen here; the apps whose alerts are off are apart (quiet.go).

// Kind is what an alert is about.
type Kind string

// The kinds, in the order Settings lists them.
const (
	KindDown     Kind = "down"
	KindBack     Kind = "back"
	KindUpdates  Kind = "updates"
	KindBackups  Kind = "backups"
	KindDrives   Kind = "drives"
	KindLibrary  Kind = "library"
	KindReady    Kind = "ready"
	KindFinances Kind = "finances"
	KindWeekly   Kind = "weekly"
)

// KindInfo is a kind as Settings shows it.
type KindInfo struct {
	ID   Kind   `json:"id"`
	Name string `json:"name"`
	Says string `json:"says"`
	// Serious: some of its alerts are serious (Priority 5), and sound in the quiet hours.
	Serious bool `json:"serious,omitempty"`
	// CanWait: it may come in the daily summary. Not what can't wait, nor what may hold an amount of
	// money, which is never kept in a file to send later.
	CanWait bool `json:"canWait,omitempty"`
}

// Kinds are every kind there is.
var Kinds = []KindInfo{
	{ID: KindDown, Name: "Something stops", Says: "An app, a public address or a check fails.", Serious: true},
	{ID: KindBack, Name: "Back to normal", Says: "What had stopped works again.", CanWait: true},
	{ID: KindUpdates, Name: "Updates", Says: "What the nightly updates did, and one undone.", CanWait: true},
	{ID: KindBackups, Name: "Backups", Says: "A backup that failed, and the monthly reminders.", Serious: true, CanWait: true},
	{ID: KindDrives, Name: "Drives and memory", Says: "A drive filling up, or memory nearly full.", CanWait: true},
	{ID: KindLibrary, Name: "Library", Says: "Broken links, and downloads that need a look.", CanWait: true},
	{ID: KindReady, Name: "Ready to watch", Says: "Something you asked for has arrived.", CanWait: true},
	{ID: KindFinances, Name: "Finances", Says: "Bills due, paydays, and a bank to sign in to."},
	{ID: KindWeekly, Name: "Weekly summary", Says: "The homelab's week, on Sundays."},
}

// KindNamed is the kind with id.
func KindNamed(id Kind) (KindInfo, bool) {
	i := slices.IndexFunc(Kinds, func(k KindInfo) bool { return k.ID == id })
	if i < 0 {
		return KindInfo{}, false
	}
	return Kinds[i], true
}

// KindOf is what m is about: its own Kind, or by the topic it goes to.
func KindOf(topic string, m Message) Kind {
	if m.Kind != "" {
		return m.Kind
	}
	switch topic {
	case "watchtower":
		return KindUpdates
	case "duplicati-alerts":
		return KindBackups
	}
	return KindDown
}

// Choice is what was chosen for one kind. The zero Choice is how each
// starts: everywhere, at once, with a sound.
type Choice struct {
	Off       bool `json:"off,omitempty"`
	ScreenOff bool `json:"screenOff,omitempty"` // not on this machine's screen
	PhonesOff bool `json:"phonesOff,omitempty"` // not on the devices, nor ntfy
	SoundOff  bool `json:"soundOff,omitempty"`
	WaitsOff  bool `json:"waitsOff,omitempty"` // a serious one keeps to the quiet hours too
	Summary   bool `json:"summary,omitempty"`  // in the daily summary, not at once
}

// Prefs is what was chosen for the alerts (data/alerts-choices.json).
type Prefs struct {
	Kinds map[Kind]Choice `json:"kinds,omitempty"`
	// ScreenSound: an alert on this machine's screen has a sound.
	ScreenSound bool `json:"screenSound,omitempty"`
	// SummaryHour is when the daily summary comes; nil: DefaultSummaryHour.
	SummaryHour *int `json:"summaryHour,omitempty"`
	// PausedUntil holds back every alert but the serious ones until then.
	PausedUntil time.Time `json:"pausedUntil,omitzero"`
}

// DefaultSummaryHour is when the daily summary comes unless it was changed: 6 PM.
const DefaultSummaryHour = 18

// Hour is when the daily summary comes.
func (p Prefs) Hour() int {
	if p.SummaryHour == nil || *p.SummaryHour < 0 || *p.SummaryHour > 23 {
		return DefaultSummaryHour
	}
	return *p.SummaryHour
}

// Paused says whether the alerts are paused at now.
func (p Prefs) Paused(now time.Time) bool { return now.Before(p.PausedUntil) }

// PrefsPath is the record in the homelab folder.
func PrefsPath(root string) string { return filepath.Join(root, "data", "alerts-choices.json") }

// LoadPrefs reads what was chosen; one that can't be read chooses nothing,
// so every alert comes. READY_ALERTS in env is Ready to watch's own switch,
// from before the rest.
func LoadPrefs(root string, env map[string]string) Prefs {
	var p Prefs
	if data, err := os.ReadFile(PrefsPath(root)); err == nil && json.Unmarshal(data, &p) != nil {
		p = Prefs{}
	}
	if strings.EqualFold(strings.TrimSpace(env["READY_ALERTS"]), "false") {
		c := p.Kinds[KindReady]
		c.Off = true
		if p.Kinds == nil {
			p.Kinds = map[Kind]Choice{}
		}
		p.Kinds[KindReady] = c
	}
	return p
}

// ChangePrefs changes the record under its lock.
func ChangePrefs(root string, fn func(*Prefs) error) error {
	path := PrefsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- data/, as every record there
		return err
	}
	var failed error
	err := lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		var p Prefs
		if json.Unmarshal(old, &p) != nil {
			p = Prefs{}
		}
		if failed = fn(&p); failed != nil {
			return nil, false
		}
		data, err := json.MarshalIndent(p, "", "  ")
		failed = err
		return data, err == nil
	})
	return errors.Join(failed, err)
}

// SetChoice keeps what was chosen for a kind.
func SetChoice(root string, id Kind, c Choice) error {
	k, ok := KindNamed(id)
	if !ok {
		return fmt.Errorf("there is no kind of alert called %q", id)
	}
	if c.Summary && !k.CanWait {
		return fmt.Errorf("%s can't wait for the daily summary", k.Name)
	}
	return ChangePrefs(root, func(p *Prefs) error {
		if c == (Choice{}) {
			delete(p.Kinds, id)
			return nil
		}
		if p.Kinds == nil {
			p.Kinds = map[Kind]Choice{}
		}
		p.Kinds[id] = c
		return nil
	})
}

// maxPause is the longest the alerts can be paused.
const maxPause = 7 * 24 * time.Hour

// Pause holds the alerts back until then; the zero time ends it.
func Pause(root string, until, now time.Time) error {
	if !until.IsZero() && (!until.After(now) || until.Sub(now) > maxPause) {
		return errors.New("alerts are paused for a week at most")
	}
	return ChangePrefs(root, func(p *Prefs) error { p.PausedUntil = until; return nil })
}

// Way is how an alert goes out.
type Way struct {
	Message Message // as it is sent: its priority lowered where it makes no sound
	Screen  bool    // on this machine's screen
	Phones  bool    // on the devices and in ntfy
	Later   bool    // in the daily summary instead
}

// Decide is how m goes out at now, by what was chosen for its kind and the
// quiet hours (setting quiet).
func (p Prefs) Decide(m Message, quiet string, now time.Time) Way {
	c := p.Kinds[m.Kind]
	if c.Off {
		return Way{Message: m}
	}
	if m.Priority >= Serious && c.WaitsOff {
		m.Priority = Serious - 1
	}
	serious := m.Priority >= Serious
	if !serious && p.Paused(now) {
		return Way{Message: m}
	}
	if !serious && c.Summary {
		return Way{Message: m, Later: true}
	}
	if c.SoundOff && (m.Priority == 0 || m.Priority > hushed) {
		m.Priority = hushed
	}
	return Way{Message: Hush(m, quiet, now), Screen: !c.ScreenOff, Phones: !c.PhonesOff}
}

// Silent says whether m is shown without a sound.
func (m Message) Silent() bool { return m.Priority > 0 && m.Priority <= hushed }
