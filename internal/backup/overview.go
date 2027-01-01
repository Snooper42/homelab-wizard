package backup

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StaleAfter is how old the newest copy may be before it counts as stale:
// a nightly job plus two hours of slack, as the watchdog uses.
const StaleAfter = 26 * time.Hour

// Source is something the nightly backup copies: an app's database dump,
// or a named volume's archive.
type Source struct {
	ID     string // the app, or the volume
	Name   string // what a person calls it
	App    string // the app it is of (a volume's app)
	Volume bool
	// WaitingFor is the drive its app waits for, stopped until the drive
	// is plugged in ("/Volumes/Hobbies"): the backup cannot copy it then.
	WaitingFor string
}

// Copy is one source's newest copy in recovery-staging.
type Copy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// App is the app it is of: its state says why a copy is stale.
	App    string    `json:"app,omitempty"`
	Volume bool      `json:"volume,omitempty"`
	Newest time.Time `json:"newest"` // zero when there is none yet
	Size   int64     `json:"size"`
	Count  int       `json:"count"`
	// Before is the size of the copy before the newest (the night before's),
	// 0 when there is only one; Shrank says the newest is less than half of
	// it, from at least ShrinkFrom: an app that may have lost its data.
	Before int64  `json:"before,omitempty"`
	Shrank bool   `json:"shrank,omitempty"`
	State  string `json:"state"` // fresh, stale, none, or paused
	// WaitingFor is the drive its app waits for; its copy is then paused,
	// not stale.
	WaitingFor string `json:"waitingFor,omitempty"`
}

// ShrinkFrom is the smallest copy whose halving is worth a warning: a few
// kilobytes of a small app's database come and go.
const ShrinkFrom = 1 << 20

// Shrank says a copy of size is less than half of the one before it, when
// that one was at least ShrinkFrom.
func Shrank(size, before int64) bool { return before >= ShrinkFrom && size*2 < before }

// Overview is the state of the backups, read from the files the nightly
// job leaves in recovery-staging and from the restore-test log.
type Overview struct {
	Destination     string     `json:"destination"`
	DestinationOK   bool       `json:"destinationOK"` // a folder other than the local default
	LastRun         time.Time  `json:"lastRun"`       // the newest file the backup wrote
	EnvCopied       time.Time  `json:"envCopied"`     // the .env copy
	Copies          []Copy     `json:"copies"`
	Stale           int        `json:"stale"`
	Paused          int        `json:"paused"` // not fresh, while their apps wait for a drive
	Shrank          int        `json:"shrank"` // copies less than half the night before's
	RestoreTest     RestoreLog `json:"restoreTest"`
	RestoreDue      bool       `json:"restoreDue"` // none in the last 30 days
	StaleAfterHours int        `json:"staleAfterHours"`
	// The newest encrypted Bitwarden export in recovery-staging/secrets,
	// whether one is due, and plain exports that should be deleted.
	VaultExport  time.Time `json:"vaultExport"`
	VaultDue     bool      `json:"vaultDue"`
	PlainExports []string  `json:"plainExports,omitempty"`
	// Kopia is the second engine's line (ADR-0019), when it is installed.
	Kopia *Engine `json:"kopia,omitempty"`
	// Nights is each of the last fourteen nightly backups' result per app, oldest first (quality-loop Q4 (a)).
	Nights []Night `json:"nights,omitempty"`
	// Asides is what rollbacks set aside, newest first (core.Backups fills it in).
	Asides []Aside `json:"asides,omitempty"`
}

// Engine is a second backup engine's line on Backups: where it keeps its
// repository, and how its own restore test went.
type Engine struct {
	Repository string    `json:"repository"`
	LastTest   time.Time `json:"lastTest"`         // its last passing restore test
	Failed     string    `json:"failed,omitempty"` // the newest test's summary, when that one failed
	Due        bool      `json:"due"`              // none passed in the last 30 days
}

// KopiaLine is Kopia's line, from the restore log and .env.
func KopiaLine(l RestoreLog, env map[string]string, now time.Time) *Engine {
	e := &Engine{Repository: env["KOPIA_REPOSITORY"], LastTest: l.LastKopiaTest, Due: now.Sub(l.LastKopiaTest) > 30*24*time.Hour}
	if e.Repository == "" {
		e.Repository = "./backups-kopia"
	}
	if r, ok := l.Newest("kopia"); ok && !r.Passed {
		e.Failed = r.Summary
	}
	return e
}

// Read builds the overview for the homelab at root.
func Read(root string, sources []Source, env map[string]string, now time.Time) Overview {
	o := Overview{Destination: env["BACKUP_DESTINATION"], StaleAfterHours: int(StaleAfter.Hours())}
	if dest := o.Destination; dest != "" && dest != "./backups" {
		if st, err := os.Stat(resolve(root, dest)); err == nil && st.IsDir() {
			o.DestinationOK = true
		}
	}
	staging := filepath.Join(root, "recovery-staging")
	if fi, err := os.Stat(filepath.Join(staging, "secrets", "homelab.env")); err == nil {
		o.EnvCopied = fi.ModTime()
		o.LastRun = o.EnvCopied
	}
	for _, s := range sources {
		c := Copy{ID: s.ID, Name: s.Name, App: s.App, Volume: s.Volume, State: "none", WaitingFor: s.WaitingFor}
		dir := filepath.Join(staging, "databases", s.ID)
		if s.Volume {
			dir = filepath.Join(staging, "volumes", s.ID)
		}
		files, _ := filepath.Glob(filepath.Join(dir, s.ID+"-*"))
		var before time.Time
		for _, f := range files {
			fi, err := os.Stat(f)
			if err != nil || fi.IsDir() || strings.HasSuffix(f, ".partial") {
				continue
			}
			c.Count++
			switch at := fi.ModTime(); {
			case at.After(c.Newest):
				before, c.Before = c.Newest, c.Size
				c.Newest, c.Size = at, fi.Size()
			case at.After(before):
				before, c.Before = at, fi.Size()
			}
		}
		if c.Shrank = Shrank(c.Size, c.Before); c.Shrank {
			o.Shrank++
		}
		if !c.Newest.IsZero() {
			c.State = "fresh"
			if now.Sub(c.Newest) > StaleAfter {
				c.State = "stale"
				o.Stale++
			}
			if c.Newest.After(o.LastRun) {
				o.LastRun = c.Newest
			}
		}
		// An app waiting for its drive is stopped: the backup copies it
		// again once the drive is back, so its copy is paused.
		if c.State != "fresh" && c.WaitingFor != "" {
			if c.State == "stale" {
				o.Stale--
			}
			c.State = "paused"
			o.Paused++
		}
		o.Copies = append(o.Copies, c)
	}
	o.VaultExport, o.PlainExports = VaultExports(filepath.Join(staging, "secrets"))
	o.VaultDue = now.Sub(o.VaultExport) > 30*24*time.Hour
	o.RestoreTest = LoadRestoreLog(filepath.Join(root, "scripts", "logs", "restore-test.json"))
	o.RestoreDue = now.Sub(o.RestoreTest.LastTest) > 30*24*time.Hour
	o.Nights = LoadNights(NightsPath(root))
	return o
}

func resolve(root, p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		return filepath.Join(root, p)
	}
	return p
}
