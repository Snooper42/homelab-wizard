package main

import (
	"context"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// UpgradeInfo is the homelab folder against GitHub, and this app against
// the folder.
type UpgradeInfo struct {
	upgrade.Check
	AppCommit string `json:"appCommit,omitempty"` // what this build was made from
	AppBehind int    `json:"appBehind"`           // later commits in the folder that changed the app
	// SelfUpdates: this app replaces itself with a newer build once one
	// is published, so it never asks for a download by hand.
	SelfUpdates bool `json:"selfUpdates,omitempty"`
	// Previous is the version before the last upgrade, to go back to.
	Previous *upgrade.Point `json:"previous,omitempty"`
	// AppUpdate is a newer build of this app on GitHub, nil when there is none.
	AppUpdate *AppUpdate `json:"appUpdate,omitempty"`
}

// AppUpdate is the newest published build of the app.
type AppUpdate struct {
	Commit     string `json:"commit"`
	Version    string `json:"version,omitempty"` // the release on the stable channel
	Page       string `json:"page"`
	CanInstall bool   `json:"canInstall"` // Update replaces this app and opens it again
}

// UpgradeCheck compares the homelab folder with GitHub (the changes
// waiting, whether the app or the settings changed, and local edits) and
// this app with the folder. It fetches at most every 10 minutes unless
// force is set.
func (a *App) UpgradeCheck(force bool) (UpgradeInfo, error) {
	a.upgradeMu.Lock()
	defer a.upgradeMu.Unlock()
	if force || a.lastUpgrade == nil || time.Since(a.lastUpgrade.Checked) >= 10*time.Minute {
		ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
		defer cancel()
		c, err := upgrade.Inspect(ctx, a.root, true)
		if err != nil {
			return UpgradeInfo{Check: c}, err
		}
		a.lastUpgrade = &c
		a.lastApp = nil
		if r, err := selfupdate.For(ctx, a.appRepo(), c.Channel); err == nil {
			a.lastApp = &r
		}
	}
	return a.upgradeInfoLocked(), nil
}

// upgradeInfoLocked is the last check as the window shows it; upgradeMu
// is held.
func (a *App) upgradeInfoLocked() UpgradeInfo {
	info := UpgradeInfo{Check: *a.lastUpgrade, AppCommit: commit}
	if p, ok := upgrade.LoadPoint(a.root); ok {
		info.Previous = &p
	}
	// An installed app that replaces itself waits for the newer build to be
	// published and offers it then; only a copy that cannot (a local build)
	// is told to fetch one by hand.
	info.SelfUpdates = selfupdate.Current().Kind != "" && a.appRepo() != ""
	if !info.SelfUpdates {
		info.AppBehind, _ = upgrade.AppBehind(a.ctx, a.root, commit)
	}
	if r := a.lastApp; r != nil && r.Newer(commit) {
		info.AppUpdate = &AppUpdate{Commit: r.Commit, Version: r.Version, Page: r.Page, CanInstall: selfupdate.CanInstall(*r)}
	}
	return info
}

// appRepo is where this app's builds are published: the repository it was
// built in, else the homelab folder's.
func (a *App) appRepo() string {
	if repo != "" {
		return repo
	}
	if a.lastUpgrade != nil {
		return selfupdate.Repo(a.lastUpgrade.Web)
	}
	return ""
}

// InstallAppUpdate downloads the newest build of the app, puts it in place
// of this one, and quits; the new one opens by itself a moment later.
func (a *App) InstallAppUpdate() error {
	a.upgradeMu.Lock()
	repo := a.appRepo()
	a.upgradeMu.Unlock()
	channel := upgrade.Channel(a.root)
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
	defer cancel()
	r, err := selfupdate.For(ctx, repo, channel)
	if err != nil {
		return err
	}
	p := &a.update
	// The build may be on its way already, downloaded ahead: a second download empties the folder under the first, and
	// both fail (the owner's Mac, Dec 29). Its turn comes, and it is used when it is the build asked for.
	if err := p.claim(ctx); err != nil {
		return err
	}
	p.mu.Lock()
	staged := ""
	if p.stagedAt == r.Commit {
		staged = p.staged
	} else {
		p.staged, p.stagedAt = "", "" // Install empties the folder it is in
	}
	p.mu.Unlock()
	if staged != "" {
		err = selfupdate.Swap(staged, true)
	} else {
		err = selfupdate.Install(ctx, r, a.downloading)
	}
	p.mu.Lock()
	p.staging = false
	if err != nil {
		p.mu.Unlock()
		return err
	}
	p.swapping = true
	p.mu.Unlock()
	go func() {
		time.Sleep(300 * time.Millisecond)
		quitApp(a.ctx)
	}()
	return nil
}
