package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/tray"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// A look is due by the wall clock: a monotonic reading taken before a
// night's sleep must not hold the next look back.
func TestDue(t *testing.T) {
	now := time.Date(2026, 10, 29, 8, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		last time.Time
		want bool
	}{
		{time.Time{}, true},
		{now.Add(-16 * time.Minute), true},
		{now.Add(-15 * time.Minute), true},
		{now.Add(-14 * time.Minute), false},
	} {
		if got := due(c.last, now, lookEvery); got != c.want {
			t.Errorf("last %v: %v, want %v", c.last, got, c.want)
		}
	}
	// time.Now() carries a monotonic reading; due compares wall clocks.
	if !due(time.Now().Add(-time.Hour), time.Now(), lookEvery) {
		t.Error("an hour-old look is not due")
	}
}

// The homelab files and the app's build are one update, in words, with
// what blocks it said plainly.
func TestUpdateState(t *testing.T) {
	looked := time.Date(2026, 10, 29, 8, 0, 0, 0, time.UTC)
	files := UpgradeInfo{Check: upgrade.Check{Behind: 3, Version: "0.14.0", NewVersion: "0.15.0",
		Changes: []upgrade.Change{{Subject: "Backups, tidied (#286)"}}}, SelfUpdates: true}
	app := &PendingUpdate{Commit: "b", Version: "v0.15.0", Notes: []string{"Updates take one step (#287)"}, Ready: true, InstallOnQuit: true, CanInstallOnQuit: true}

	if s := updateState(UpgradeInfo{SelfUpdates: true}, nil, looked); s.State != "" || len(s.Notes) != 0 || !s.Looked.Equal(looked) {
		t.Errorf("nothing waits: %+v", s)
	}
	s := updateState(files, nil, looked)
	if s.State != "ready" || s.Files != 3 || s.App || s.Version != "0.15.0" || len(s.Notes) != 1 || s.Notes[0] != "Backups, tidied" {
		t.Errorf("the files: %+v", s)
	}
	s = updateState(UpgradeInfo{SelfUpdates: true}, app, looked)
	if s.State != "ready" || !s.App || !s.Downloaded || s.Version != "0.15.0" || s.Notes[0] != "Updates take one step" || !s.InstallOnQuit {
		t.Errorf("the app: %+v", s)
	}
	// The CHANGELOG's words come before the commits'.
	both := files
	both.Notes = []string{"Updates are found by themselves."}
	if s = updateState(both, app, looked); s.State != "ready" || s.Files != 3 || !s.App || s.Notes[0] != "Updates are found by themselves." {
		t.Errorf("both: %+v", s)
	}
	// A folder the app made gets its files with the new build.
	ours := files
	ours.Kit = true
	if s = updateState(ours, app, looked); s.Files != 0 || !s.App || s.State != "ready" || s.Finish {
		t.Errorf("a folder the app made: %+v", s)
	}
	// Once the new app opens, its files go in place by themselves.
	if s = updateState(ours, nil, looked); s.Files != 3 || s.App || s.State != "ready" || !s.Finish {
		t.Errorf("the new app's files: %+v", s)
	}
	// Those files are this app's own: named by its version, never by the VERSION file's lowest
	// number (0.68.0 offered to 0.73, a relative's Mac, Dec 25). A checkout's are its release's.
	was := version
	defer func() { version = was }()
	version = "0.73.6"
	ours.NewVersion = "0.68.0"
	if s = updateState(ours, nil, looked); s.Version != "0.73.6" {
		t.Errorf("the app's own files are called %q", s.Version)
	}
	checkout := files
	checkout.Target, checkout.NewVersion = "v0.73.6", "0.68.0"
	if s = updateState(checkout, nil, looked); s.Version != "0.73.6" {
		t.Errorf("a release's files are called %q", s.Version)
	}
	ahead := files
	ahead.Ahead = 1
	if s = updateState(ahead, nil, looked); s.State != "blocked" || !strings.Contains(s.Blocked, "changes of its own") {
		t.Errorf("changes of its own: %+v", s)
	}
	byHand := UpgradeInfo{SelfUpdates: true, AppUpdate: &AppUpdate{Commit: "b", Page: "https://github.com/o/r/releases/tag/v0.15.0"}}
	if s = updateState(byHand, nil, looked); s.State != "blocked" || s.Page == "" || !strings.Contains(s.Blocked, "download") {
		t.Errorf("a download by hand: %+v", s)
	}
	local := UpgradeInfo{AppBehind: 2}
	if s = updateState(local, nil, looked); s.State != "blocked" || !strings.Contains(s.Blocked, "by hand") {
		t.Errorf("a local build: %+v", s)
	}
}

// Updated from a phone, macOS's question about the drive waited on the Mac with nobody there (Dec 25):
// the phone is told before Update is pressed.
func TestAnUpdateNamesTheDriveMacOSAsksAboutAgain(t *testing.T) {
	a, _ := testApp(t)
	ready := UpdateState{State: "ready", App: true}
	forgets := func(context.Context) bool { return true }
	set := func(line string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(a.root, ".env"), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	set("MEDIA_ROOT=/mnt/hobbies")
	if got := a.driveAsked(ready, forgets); got != "hobbies" {
		t.Errorf("an external drive: %q", got)
	}
	if got := a.driveAsked(ready, func(context.Context) bool { return false }); got != "" {
		t.Errorf("a build whose signer stays: %q", got)
	}
	if got := a.driveAsked(UpdateState{State: "ready", Files: 2}, forgets); got != "" {
		t.Errorf("the homelab's files alone: %q", got)
	}
	set("MEDIA_ROOT=" + filepath.Join(t.TempDir(), "Media"))
	if got := a.driveAsked(ready, forgets); got != "" {
		t.Errorf("the computer's own disk: %q", got)
	}
}

// Files that did not go in are never called Updated: they came up as the same update again,
// without end, with Later and Hide doing nothing (a relative's Mac, Dec 25).
func TestUpdateNowSaysWhenTheFilesDidNotGoIn(t *testing.T) {
	a, w := testApp(t)
	src, bundle := t.TempDir(), t.TempDir()
	for _, f := range []string{"compose.yaml", "VERSION"} {
		if err := os.WriteFile(filepath.Join(src, f), []byte("0.68.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pack := func(commit string, made int64) {
		t.Helper()
		f, err := os.Create(filepath.Join(bundle, kit.FileName))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := kit.Pack(f, src, []string{"compose.yaml", "VERSION"}, "0.68.0", commit, made); err != nil {
			t.Fatal(err)
		}
	}
	pack(strings.Repeat("a", 40), 100)
	root := filepath.Join(t.TempDir(), "Homelab")
	if _, err := kit.Extract(filepath.Join(bundle, kit.FileName), root); err != nil {
		t.Fatal(err)
	}
	was := kit.Executable
	kit.Executable = func() (string, error) { return filepath.Join(bundle, "app"), nil }
	defer func() { kit.Executable = was }()
	pack(strings.Repeat("b", 40), 200)
	launcher(t, root)
	a.root = root
	if _, err := a.UpgradeCheck(true); err != nil {
		t.Fatal(err)
	}
	if s := a.UpdateState(); s.State != "ready" || s.Files == 0 {
		t.Fatalf("before: %+v", s)
	}
	// The command ends well and changes nothing.
	if err := a.UpdateNow(); err == nil || !strings.Contains(err.Error(), "did not go in") {
		t.Fatalf("said to be done: %v", err)
	}
	if s := a.UpdateState(); s.Updated != nil {
		t.Errorf("Updated to: %+v", s.Updated)
	}
	if steps := w.sent("update:step"); steps[len(steps)-1].(UpdateStep).Step != "failed" {
		t.Errorf("steps: %v", steps)
	}
}

// Update now with only the homelab files: they are put in place, the
// window stays, and says what it was once.
func TestUpdateNowFiles(t *testing.T) {
	a, w := testApp(t)
	// Nothing waiting (Try again after the update went in by hand): no
	// failure to show, and what an earlier update left is cleared.
	saveUpdated(Updated{Version: "0.13.0", Commit: "old"})
	if err := a.UpdateNow(); err != nil {
		t.Fatalf("an update with nothing waiting: %v", err)
	}
	if evs := w.sent("update:step"); len(evs) != 1 || evs[0].(UpdateStep).Step != "done" {
		t.Fatalf("nothing waiting says: %v", evs)
	}
	if _, err := os.Stat(updatedPath()); err == nil {
		t.Error("the earlier update's record stayed")
	}
	w.mu.Lock()
	delete(w.events, "update:step")
	w.mu.Unlock()
	a.upgradeMu.Lock()
	a.lastUpgrade = &upgrade.Check{Behind: 2, Version: "0.14.0", NewVersion: "0.15.0", Notes: []string{"Backups, tidied."}, News: []selfupdate.News{{Kind: "improved", Title: "Backups", Text: "Tidied."}}}
	a.upgradeMu.Unlock()
	if s := a.UpdateState(); s.State != "ready" || s.Files != 2 {
		t.Fatalf("before: %+v", s)
	}
	if err := a.UpdateNow(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.lines("cli:log"), "homelab upgrade --apply") {
		t.Errorf("the files were not updated: %v", w.lines("cli:log"))
	}
	steps := w.sent("update:step")
	if len(steps) < 2 || steps[0].(UpdateStep).Step != "files" || steps[len(steps)-1].(UpdateStep).Step != "done" {
		t.Errorf("steps: %v", steps)
	}
	if w.quitting() {
		t.Error("the app quit for the files alone")
	}
	s := a.UpdateState()
	if s.Updated == nil || s.Updated.Version != "0.15.0" || len(s.Updated.Notes) != 1 {
		t.Fatalf("Updated to: %+v", s.Updated)
	}
	if f := tray.LoadFound(); f.Looked.IsZero() {
		t.Error("the menu bar item was not told")
	}
	if len(s.Updated.News) != 1 || s.Updated.News[0].Title != "Backups" {
		t.Errorf("What's new: %+v", s.Updated.News)
	}
	a.ClearUpdated()
	// Closed, its notes can still be read from Settings.
	if l := a.UpdateState().Last; l == nil || l.Version != "0.15.0" || len(l.News) != 1 {
		t.Errorf("the last update's notes went with the line: %+v", l)
	}
	if a.UpdateState().Updated != nil {
		t.Error("Updated to shows again after it was closed")
	}
}

// An update whose files are in but whose apps did not start is not done: it
// waits as a Finish, and Try again runs it, in place of saying it is done
// with the apps on the old version.
func TestUpdateNowFinishesOneThatStoppedHalfway(t *testing.T) {
	a, w := testApp(t)
	a.upgradeMu.Lock()
	a.lastUpgrade = &upgrade.Check{Version: "0.15.0", Unfinished: true}
	a.upgradeMu.Unlock()
	if s := a.UpdateState(); s.State != "ready" || !s.Finish || s.App {
		t.Fatalf("an unfinished update: %+v", s)
	}
	if err := a.UpdateNow(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.lines("cli:log"), "homelab upgrade --apply") {
		t.Errorf("it was not finished: %v", w.lines("cli:log"))
	}
}

// An update that starts while an app is being installed waits for it, and
// says so, in place of a red "another install or setup step is running" (a
// relative's Mac, Dec 25); an install pressed while it runs waits its turn.
func TestUpdateNowWaitsForAnInstall(t *testing.T) {
	a, w := testApp(t)
	busyRetry = 5 * time.Millisecond
	t.Cleanup(func() { busyRetry = 2 * time.Second })
	a.upgradeMu.Lock()
	a.lastUpgrade = &upgrade.Check{Version: "0.15.0", Unfinished: true}
	a.upgradeMu.Unlock()
	a.install.Lock() // an app is being installed
	done := make(chan error, 1)
	go func() { done <- a.UpdateNow() }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		evs := w.sent("update:step")
		if len(evs) > 1 && evs[len(evs)-1].(UpdateStep).Step == "wait" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("it does not say it waits: %v", evs)
		}
	}
	a.install.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	evs := w.sent("update:step")
	if evs[len(evs)-1].(UpdateStep).Step != "done" || !strings.Contains(w.lines("cli:log"), "homelab upgrade --apply") {
		t.Errorf("it did not go on: %v", evs)
	}

	// The other way round: behind another install it is refused, behind the
	// update it waits.
	a.install.Lock()
	if err := a.turnBusy("install:log"); !errors.Is(err, errBusy) {
		t.Fatalf("beside another install: %v", err)
	}
	a.updating.Store(true)
	got := make(chan error, 1)
	go func() { got <- a.turnBusy("install:log") }()
	for !strings.Contains(w.lines("install:log"), "Finishing the update first") {
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-got:
		t.Fatalf("it did not wait: %v", err)
	default:
	}
	a.updating.Store(false)
	a.install.Unlock()
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	a.install.Unlock()
}

// The app's new build restarts the background agent, which would end the nightly backup it runs halfway: the update waits
// for the job that has the turn, says so (on a phone too, however long), and then keeps the turn, so no other starts.
func TestTheAppsUpdateWaitsForARunningJob(t *testing.T) {
	a, w := testApp(t)
	helpers := newerBuild(t)
	sayWait = 5 * time.Millisecond
	t.Cleanup(func() { sayWait = 5 * time.Minute })
	a.checkAppUpdate()
	a.upgradeMu.Lock()
	a.lastUpgrade = &upgrade.Check{Version: "0.15.0"}
	a.upgradeMu.Unlock()
	if s := a.UpdateState(); s.State != "ready" || !s.App || s.Files != 0 {
		t.Fatalf("before: %+v", s)
	}
	backup, err := turn.Hold(context.Background(), a.root, "the nightly backup")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- a.UpdateNow() }()
	waits := func() (n int) {
		for _, e := range w.sent("update:step") {
			if e.(UpdateStep).Step == "wait" {
				n++
			}
		}
		return n
	}
	for deadline := time.Now().Add(10 * time.Second); waits() < 3; time.Sleep(time.Millisecond) {
		select {
		case err := <-done:
			t.Fatalf("it did not wait: %v, put in place %d times", err, len(*helpers))
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("it does not go on saying it waits: %v", w.sent("update:step"))
		}
	}
	if f := selfupdate.LoadFound(); f.Step != "wait" {
		t.Errorf("a phone is told %q", f.Step)
	}
	if len(*helpers) != 0 || w.quitting() {
		t.Fatal("put in place while the job ran")
	}
	if _, err := os.Stat(updatedPath()); err == nil {
		t.Error("said to be updated while it waited")
	}
	backup()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(*helpers) != 1 {
		t.Fatalf("put in place %d times", len(*helpers))
	}
	if first, ok := turn.First(a.root); !ok || first.What != "updating Homelab Wizard" {
		t.Errorf("the turn, as the app closes: %+v %v", first, ok)
	}
	w.waitQuit(t)
}

// One that fails gives its turn back, so the night's jobs still run.
func TestAFailedAppUpdateGivesItsTurnBack(t *testing.T) {
	a, _ := testApp(t)
	newerBuild(t)
	a.checkAppUpdate()
	a.upgradeMu.Lock()
	a.lastUpgrade = &upgrade.Check{Version: "0.15.0"}
	a.upgradeMu.Unlock()
	selfupdate.StartHelper = func(*exec.Cmd) error { return errors.New("no helper") }
	if err := a.UpdateNow(); err == nil {
		t.Fatal("said to be done")
	}
	if first, ok := turn.First(a.root); ok {
		t.Errorf("still has the turn: %+v", first)
	}
}

// Updated to … shows within the hour after the update, not later.
func TestLoadUpdated(t *testing.T) {
	testApp(t)
	at := time.Date(2026, 10, 29, 8, 0, 0, 0, time.UTC)
	saveUpdated(Updated{Version: "0.15.0", At: at})
	if u, ok := loadUpdated(at.Add(10 * time.Minute)); !ok || u.Version != "0.15.0" || u.Notes == nil {
		t.Errorf("ten minutes after: %+v %v", u, ok)
	}
	if _, ok := loadUpdated(at.Add(2 * time.Hour)); ok {
		t.Error("shown two hours after")
	}
	if _, ok := loadUpdated(at.Add(-time.Minute)); ok {
		t.Error("shown before it happened")
	}
	_ = os.Remove(updatedPath())
	if _, ok := loadUpdated(at); ok {
		t.Error("shown with no update")
	}
}

// Installing on quit is on until it is turned off.
func TestInstallOnQuitDefault(t *testing.T) {
	a, _ := testApp(t)
	if !installOnQuit() {
		t.Fatal("off before it was ever chosen")
	}
	if err := a.SetInstallOnQuit(false); err != nil || installOnQuit() {
		t.Fatalf("turned off: %v", err)
	}
	if err := a.SetInstallOnQuit(true); err != nil || !installOnQuit() {
		t.Fatalf("turned on: %v", err)
	}
}

// An app that opens on another build than the one it was updating to says
// the update did not install, with the update's own reason when it left one
// (Windows blocked the new build); on that build, it was updated.
func TestNotInstalled(t *testing.T) {
	u := Updated{Version: "0.15.10", Commit: "17b32549fcae0647353f8a0d070669ee3af919b1"}
	why, failed := notInstalled(u, "c7752f1aaaa", "Windows blocked it")
	if !failed || !strings.Contains(why, "The update to 0.15.10 did not install: Windows blocked it.") {
		t.Errorf("on the old build: %q %v", why, failed)
	}
	if why, _ := notInstalled(u, "c7752f1aaaa", ""); !strings.Contains(why, "the new build was not put in place") {
		t.Errorf("no reason in the log: %q", why)
	}
	for _, built := range []string{"17b32549fcae0647353f8a0d070669ee3af919b1", "17b3254", ""} {
		if _, failed := notInstalled(u, built, "x"); failed {
			t.Errorf("built from %q counts as not installed", built)
		}
	}
	if _, failed := notInstalled(Updated{Version: "0.15.10"}, "c7752f1", "x"); failed {
		t.Error("an update of the files only (no commit) counts as not installed")
	}
}

// A build newer than the one the update was going to (installed by hand
// from a later release, after the update failed) counts as updated, to
// this version: no "did not install", no Try again.
func TestUpdatedByHandToANewerBuild(t *testing.T) {
	a, _ := testApp(t)
	savedV, savedC := version, commit
	t.Cleanup(func() { version, commit = savedV, savedC })
	version, commit = "0.18.8", "c8888888"
	saveUpdated(Updated{Version: "0.18.7", Commit: "c7777777", Notes: []string{"x"}, At: time.Now()})
	s := a.UpdateState()
	if s.NotInstalled != "" || s.Updated == nil || s.Updated.Version != "0.18.8" {
		t.Fatalf("a newer build by hand: %+v %+v", s.NotInstalled, s.Updated)
	}
	version = "0.18.6"
	if s := a.UpdateState(); s.NotInstalled == "" {
		t.Error("an older build is still not installed")
	}
	for _, c := range []struct {
		have, want string
		ok         bool
	}{{"0.18.8", "0.18.7", true}, {"v0.18.10", "0.18.9", true}, {"0.18.7", "0.18.7", true}, {"0.18.6", "0.18.7", false},
		{"0.19.0", "0.18.10", true}, {"1.0.0", "0.99.99", true}, {"dev", "0.18.7", false}, {"0.18.8", "", false}} {
		if versionAtLeast(c.have, c.want) != c.ok {
			t.Errorf("versionAtLeast(%q, %q) = %v", c.have, c.want, !c.ok)
		}
	}
}

// An update that did not install offers a page to install it by hand even
// before the newer build is found again: the newest release.
func TestNotInstalledOffersTheReleasePage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	oldCommit, oldRepo := commit, repo
	commit, repo = "c7752f1aaaa", "Snooper42/homelab-wizard"
	t.Cleanup(func() { commit, repo = oldCommit, oldRepo })
	if err := os.MkdirAll(filepath.Dir(updatedPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	saveUpdated(Updated{Version: "0.16.42", Commit: "17b32549fcae0647353f8a0d070669ee3af919b1", At: time.Now()})
	s := (&App{}).UpdateState()
	if s.NotInstalled == "" || s.Page != "https://github.com/Snooper42/homelab-wizard/releases/latest" {
		t.Fatalf("not installed %q, page %q", s.NotInstalled, s.Page)
	}
}

// The web page on a phone follows Update now in found.json: how far, why it
// stopped, and, as the new build opens, that it is in.
func TestThePhoneFollowsAnUpdate(t *testing.T) {
	config := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} {
		t.Setenv(k, config)
	}
	was := version
	t.Cleanup(func() { version = was })
	if err := tray.SaveFound(tray.Found{Looked: time.Now(), Ready: true, Version: "0.74.0", Notes: []string{"Tidier"}}); err != nil {
		t.Fatal(err)
	}
	var u updateShare
	u.at("files", true)
	noteStep("files", 5, "")
	u.app(progress.Update{App: "a", Percent: -1})
	u.app(progress.Update{App: "a", Done: true})
	f := tray.LoadFound()
	if f.Step != "files" || f.Percent != 54 || !f.Ready || len(f.Notes) != 1 {
		t.Fatalf("the files' part: %+v", f)
	}
	u.app(progress.Update{App: "b", Percent: 0}) // met later: the whole is longer, the bar never shorter
	if got := tray.LoadFound().Percent; got != 54 {
		t.Fatalf("the bar went back to %d", got)
	}
	u.at("app", true)
	u.download(50)
	if f = tray.LoadFound(); f.Step != "app" || f.Percent != 77 {
		t.Fatalf("the download: %+v", f)
	}
	version = "0.73.9" // opened again on the old build: not in
	updateIsIn()
	if f = tray.LoadFound(); !f.Ready || f.Step != "app" {
		t.Fatalf("said to be in on the old build: %+v", f)
	}
	// The helper said why: so does the page, at once.
	if err := os.MkdirAll(filepath.Dir(selfupdate.LogPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(selfupdate.LogPath(), []byte("2026 ERROR: the app was still open\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	updateIsIn()
	if f = tray.LoadFound(); !f.Ready || f.Step != "" || f.Error != "the app was still open" {
		t.Fatalf("not put in place: %+v", f)
	}
	noteStep("failed", 0, "no room")
	if f = tray.LoadFound(); !f.Ready || f.Step != "" || f.Error != "no room" {
		t.Fatalf("stopped: %+v", f)
	}
	noteStep("app", 60, "")
	version = "0.74.0"
	updateIsIn()
	if f = tray.LoadFound(); f.Ready || f.Step != "" || f.Error != "" {
		t.Fatalf("in: %+v", f)
	}
	// Closed halfway: after a while nothing is under way.
	if err := tray.SaveFound(tray.Found{Ready: true, Step: "app", Percent: 70, StepAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if f = tray.LoadFound(); f.Step != "" || !f.Ready {
		t.Fatalf("an hour later: %+v", f)
	}
}
