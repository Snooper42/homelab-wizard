package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/transfer"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// The first look for updates, a minute after the app starts (the rest
// every lookEvery, updates.go).
const firstUpdateCheck = time.Minute

// pending is the newer build found in the background: what changed, and
// whether it is already downloaded for installing when the app quits.
type pending struct {
	mu       sync.Mutex
	release  *selfupdate.Release
	notes    []string
	staged   string // the downloaded app, ready to put in place
	stagedAt string // the commit it was built from
	staging  bool
	swapping bool // an update is already being put in place
}

// claim waits until no build is being downloaded, and keeps others from starting until staging is false again.
func (p *pending) claim(ctx context.Context) error {
	for {
		p.mu.Lock()
		if !p.staging {
			p.staging = true
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return errors.New("the download took too long: try again")
		case <-time.After(claimEvery):
		}
	}
}

var claimEvery = 200 * time.Millisecond

// prefs is what the app remembers about updating, beside config.json.
// InstallOnQuit is on unless it was turned off (nil: never chosen).
type prefs struct {
	InstallOnQuit *bool `json:"installOnQuit,omitempty"`
}

func prefsPath() string { return configFile("update.json") }

func loadPrefs() prefs {
	var p prefs
	if data, err := os.ReadFile(prefsPath()); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	return p
}

func savePrefs(p prefs) error {
	path := prefsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(p, "", "  ")
	return os.WriteFile(path, data, 0o644)
}

// watchUpdates looks for updates a minute after starting, then whenever
// the last look is lookEvery old by the wall clock: asked each minute, so
// a Mac that slept through a look looks again soon after it wakes.
func (a *App) watchUpdates() {
	t := time.NewTimer(firstUpdateCheck)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
		a.looks.mu.Lock()
		look := due(a.looks.looked, time.Now(), lookEvery)
		a.looks.mu.Unlock()
		if look {
			a.look()
		}
		t.Reset(time.Minute)
	}
}

// checkAppUpdate asks GitHub for the newest build; one that can replace
// this app is kept, with what changed, and downloaded ahead, so Update now
// takes seconds (not where installing asks for a password: that installer
// downloads when it runs).
func (a *App) checkAppUpdate() {
	if commit == "" || selfupdate.Current().Kind == "" {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	a.upgradeMu.Lock()
	repo := a.appRepo()
	a.upgradeMu.Unlock()
	r, err := selfupdate.For(ctx, repo, upgrade.Channel(a.root))
	if err != nil || !r.Newer(commit) || !selfupdate.CanInstall(r) {
		return
	}
	p := &a.update
	p.mu.Lock()
	same := p.release != nil && p.release.Commit == r.Commit
	p.mu.Unlock()
	if !same {
		notes := selfupdate.Notes(ctx, repo, commit, r.Commit)
		p.mu.Lock()
		p.release, p.notes = &r, notes
		p.mu.Unlock()
	}
	if !selfupdate.Current().AsksPermission() {
		a.stageUpdate()
	}
	emitEvent(a.ctx, "app:update", a.PendingAppUpdate())
}

// stageUpdate downloads the pending build into the cache folder, unless it
// is there already or on its way.
func (a *App) stageUpdate() {
	p := &a.update
	p.mu.Lock()
	r := p.release
	if r == nil || p.staging || p.swapping || p.stagedAt == r.Commit {
		p.mu.Unlock()
		return
	}
	p.staging = true
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
	defer cancel()
	staged, err := selfupdate.Stage(ctx, *r, selfupdate.StageDir(), a.downloading)
	p.mu.Lock()
	p.staging = false
	if err == nil {
		p.staged, p.stagedAt = staged, r.Commit
	}
	p.mu.Unlock()
	if err == nil {
		emitEvent(a.ctx, "app:update", a.PendingAppUpdate())
	}
}

// Download is how far a download of the app's newer build has come in, sent
// as "app:download" while it runs.
type Download struct {
	Done    int64 `json:"done"`
	Total   int64 `json:"total"`   // -1 when GitHub did not say
	Percent int   `json:"percent"` // 0 to 100; -1 when the size is not known
}

// downloading tells the window how far the app's download is.
func (a *App) downloading(done, total int64) {
	pct := transfer.Percent(done, total)
	emitEvent(a.ctx, "app:download", Download{Done: done, Total: total, Percent: pct})
	a.share.download(pct)
}

// PendingUpdate is the newer build the background check found.
type PendingUpdate struct {
	Commit        string   `json:"commit"`
	Version       string   `json:"version,omitempty"`
	Notes         []string `json:"notes"`
	Ready         bool     `json:"ready"` // downloaded: installs in seconds
	InstallOnQuit bool     `json:"installOnQuit"`
	// CanInstallOnQuit is false where installing asks for an
	// administrator's password (the Windows installer, a Linux package).
	CanInstallOnQuit bool `json:"canInstallOnQuit"`
}

// pendingRelease is the newer build found in the background, or nil.
func (a *App) pendingRelease() *selfupdate.Release {
	p := &a.update
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.release
}

// PendingAppUpdate is the newer build found in the background, or nil.
func (a *App) PendingAppUpdate() *PendingUpdate {
	p := &a.update
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.release == nil {
		return nil
	}
	notes := p.notes
	if notes == nil {
		notes = []string{}
	}
	return &PendingUpdate{Commit: p.release.Commit, Version: p.release.Version, Notes: notes,
		Ready: p.stagedAt == p.release.Commit, InstallOnQuit: installOnQuit(),
		CanInstallOnQuit: !selfupdate.Current().AsksPermission()}
}

// SetInstallOnQuit turns installing updates when the app quits on or off;
// on, a pending update is downloaded now so quitting stays quick.
func (a *App) SetInstallOnQuit(on bool) error {
	if err := savePrefs(prefs{InstallOnQuit: &on}); err != nil {
		return err
	}
	if on {
		go a.stageUpdate()
	}
	return nil
}

// shutdown puts a downloaded update in place as the app quits, when that
// is turned on; the new version opens next time.
func (a *App) shutdown(context.Context) {
	if a.uninstalled.Load() {
		return // an update put in place now would install the app again
	}
	p := &a.update
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.swapping || p.release == nil || p.stagedAt != p.release.Commit || !installOnQuit() || selfupdate.Current().AsksPermission() {
		return
	}
	p.swapping = true
	_ = selfupdate.Swap(p.staged, false)
}
