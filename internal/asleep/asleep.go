// Package asleep is the apps that sleep while nobody uses them: stopped, to give their memory back, and started again
// as someone opens them from Homelab Wizard (the owner, Dec 24, a 16 GB Mac: "we need to be better memory management").
// All of Apps do, but one kept running (homelab sleep off <app>): by day only what is needed runs (the owner, Dec 28).
// One that works unseen, such as a password manager, backups, or photos arriving from a phone, is never among them.
//
// An app is used while its page moves data or it is working (Look). A stop is noted in data/stopped.json as Why, so
// nothing that starts apps by itself starts it, and nothing alerts.
package asleep

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// Why is this stop in data/stopped.json.
const Why = "idle"

// App is one that may sleep.
type App struct {
	ID string
	// With are the parts that sleep and wake with it. A database stays up: it is small, and the nightly backup reads it.
	With []string
	// After is how long nobody has used it before it sleeps.
	After time.Duration
}

// Apps are the ones that may sleep. RomM waits half a day: a game played in the browser sends nothing for hours, and
// then saves.
var Apps = []App{
	{ID: "stirling-pdf", After: 2 * time.Hour},
	{ID: "open-webui", After: 2 * time.Hour},
	{ID: "kiwix", After: 2 * time.Hour},
	{ID: "dozzle", After: 2 * time.Hour},
	{ID: "grocy", After: 3 * time.Hour},
	{ID: "komga", After: 3 * time.Hour},
	{ID: "kavita", After: 3 * time.Hour},
	{ID: "romm", After: 12 * time.Hour},
	{ID: "seerrng", With: []string{"chaptarrng", "romarrng"}, After: 3 * time.Hour}, // not while a book or a game is on its way (jobscmd)
	{ID: "moneymatter-frontend", With: []string{"moneymatter-backend", "moneymatter-rates"}, After: 3 * time.Hour},
}

// picked are the apps someone let sleep (homelab sleep on <app>, an app's page), from before all did, and kept those
// to keep running.
var (
	picked = applist.List{File: "sleep.json"}
	kept   = applist.List{File: "sleep-off.json"}
)

// byItself is whether apps sleep without being asked to: not where one would then stay shut to someone at its address on
// the household's own domain, which on Docker Engine (Linux) can't wake it (domaincmd.WakeRoutes).
func byItself(goos string, env map[string]string) bool {
	return goos != "linux" || env["HOMELAB_DOMAIN"] == ""
}

// Sleeping are the apps that sleep while nobody uses them. None with an error: a list that can't be read must not put
// to sleep what someone keeps running.
func Sleeping(root string, env map[string]string) ([]string, error) {
	on, err := picked.Read(root)
	if err != nil {
		return nil, err
	}
	off, err := kept.Read(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range Apps {
		if !slices.Contains(off, a.ID) && (byItself(runtime.GOOS, env) || slices.Contains(on, a.ID)) {
			out = append(out, a.ID)
		}
	}
	return out, nil
}

// Picked is whether someone chose that id sleeps, rather than it doing so by itself.
func Picked(root, id string) bool {
	on, err := picked.Read(root)
	return err == nil && slices.Contains(on, id)
}

// Set lets id sleep, or keeps it running.
func Set(root, id string, on bool) error {
	return errors.Join(picked.Set(root, id, on), kept.Set(root, id, !on))
}

// Get is id's, when it may sleep.
func Get(id string) (App, bool) {
	i := slices.IndexFunc(Apps, func(a App) bool { return a.ID == id })
	if i < 0 {
		return App{}, false
	}
	return Apps[i], true
}

// All is the app and its parts, the app first.
func (a App) All() []string { return append([]string{a.ID}, a.With...) }

// Whole is ids with the sleeping parts of each: opening an app wakes all of it.
func Whole(ids []string, r stopped.Record) []string {
	out := slices.Clone(ids)
	for _, id := range ids {
		a, _ := Get(id)
		for _, w := range a.With {
			if r[w].Why == Why && !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	return out
}

// Use is what was last read of one app.
type Use struct {
	Net   int64     `json:"net"`   // bytes in and out since it started
	Quiet int64     `json:"quiet"` // the least it moved between two looks: what its checks take, with nobody there
	Used  time.Time `json:"used"`  // when someone last used it
	Seen  time.Time `json:"seen"`
}

const (
	// quietMost is the most that is taken for checks alone, between two looks.
	quietMost = 100 << 10
	// slack is how much more than twice that still counts as nobody.
	slack = 20 << 10
	// working is the processor use, in percent of one core, of an app doing something: reading its library, converting.
	working = 10
)

// Look is u after another look: net bytes moved since it started (-1: not known), cpu now. A counter that went back is a
// new start.
func (u Use) Look(net int64, cpu float64, now time.Time) Use {
	moved, first := net-u.Net, u.Seen.IsZero()
	used := first || net < 0 || moved < 0 || cpu >= working
	if !used {
		// It creeps up again, so one odd quiet moment (a monitor paused) doesn't make every check since look like use.
		if u.Quiet = u.Quiet + u.Quiet/8 + 256; u.Quiet == 256 || moved < u.Quiet {
			u.Quiet = max(moved, 1)
		}
		used = moved > 2*min(u.Quiet, quietMost)+slack
	}
	if used {
		u.Used = now.UTC()
	}
	u.Net, u.Seen = net, now.UTC()
	return u
}

// State is each app's Use, in data/sleep-use.json.
type State map[string]Use

func path(root string) string { return filepath.Join(root, "data", "sleep-use.json") }

// Load reads it; none yet is empty.
func Load(root string) State {
	s := State{}
	if b, err := os.ReadFile(path(root)); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s == nil {
		s = State{}
	}
	return s
}

// Save keeps it.
func (s State) Save(root string) error {
	if err := os.MkdirAll(filepath.Dir(path(root)), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return lockedfile.Write(path(root), append(b, '\n'), 0o644)
}
