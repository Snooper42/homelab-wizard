package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/move"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// fakeSystemctl stands in for systemctl, so installing and removing the
// scheduled jobs touches nothing on this machine.
func fakeSystemctl(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if os.Getenv(clitest.FakeBinDir) == "" {
		t.Setenv(clitest.FakeBinDir, dir)
	}
	clitest.InstallFake(t, dir, "systemctl", "loginctl", "launchctl")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), ".config"))
}

// stepsIn is the numbered steps a command said, in order.
func stepsIn(out string) string {
	return strings.Join(regexp.MustCompile(`\[\d+/\d+\] .*`).FindAllString(out, -1), ", ")
}

func TestMoveOutAndIn(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	old, media := clitest.RepoCopy(t)
	for _, d := range []string{"photos", "downloads"} {
		_ = os.MkdirAll(filepath.Join(media, d), 0o755)
	}
	if err := os.MkdirAll(filepath.Join(old, "data", "appdata", "mealie"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(old, "data", "appdata", "mealie", "mealie.db"), []byte("recipes"), 0o600)
	bundle := filepath.Join(t.TempDir(), "move.tar")

	if out, code := homelabCmd(t, old, "", "move", "out", "--to", filepath.Join(old, "inside.tar"), "--apply"); code == 0 || !strings.Contains(out, "outside the homelab folder") {
		t.Errorf("a move file inside the folder (exit %d):\n%s", code, out)
	}
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code != 0 {
		t.Fatalf("move out: exit %d:\n%s", code, out)
	}
	// The app's bar goes one way: the backup's own steps are not said beside these.
	if got := stepsIn(out); got != "[1/3] Backing up, [2/3] Stopping your apps, [3/3] Packing your apps' data" {
		t.Errorf("move out's steps: %s", got)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "pg_dumpall") || !strings.Contains(log, " stop") {
		t.Errorf("move out did not back up and stop:\n%s", log)
	}

	fresh, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(fresh, ".env"))
	out, code = homelabCmd(t, fresh, "", "move", "in", bundle, "--apply")
	if got := stepsIn(out); got != "[1/4] Unpacking your apps' data, [2/4] Loading the databases, [3/4] Starting your apps, [4/4] Turning the nightly jobs on" {
		t.Errorf("move in's steps: %s", got)
	}
	if code != 0 {
		t.Fatalf("move in: exit %d:\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
	if data, _ := os.ReadFile(filepath.Join(fresh, "data", "appdata", "mealie", "mealie.db")); string(data) != "recipes" {
		t.Errorf("the data did not come along: %q", data)
	}
	log := clitest.ReadCalls(t, calls)
	for _, want := range []string{"up --detach --no-deps ghostfolio-db", "exec -i homelab_ghostfolio-ghostfolio-db-1"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if _, err := os.Stat(filepath.Join(fresh, "data", "homelab-move-done.json")); err != nil {
		t.Error("the move is not marked done")
	}
	// The old machine stays stopped, and the new one takes no job's note along.
	for _, root := range []string{old, fresh} {
		if r := stopped.Load(stopped.Path(root)); len(r) != 0 {
			t.Errorf("%s: noted as stopped by a job: %+v", root, r)
		}
	}
	if out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply"); code == 0 || !strings.Contains(out, "already has apps' data") {
		t.Errorf("moving in twice (exit %d):\n%s", code, out)
	}
}

// In the app, the backup is the first step of moving out, with how far it is:
// its own steps, on the same bar, would send it back to the start.
func TestMoveOutsBackupIsOneStepOfTheBar(t *testing.T) {
	clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	root, _ := clitest.RepoCopy(t)
	var said strings.Builder
	u := &ui.UI{Out: &said, In: bufio.NewReader(strings.NewReader("")), Progress: true}
	code := run(t.Context(), u, []string{"--root", root, "move", "out", "--to", filepath.Join(t.TempDir(), "move.tar"), "--apply"})
	out := said.String()
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	last, percents := 0, 0
	for _, line := range strings.Split(out, "\n") {
		var ev struct {
			Type string       `json:"type"`
			Data ui.StepEvent `json:"data"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Type != "step" {
			continue
		}
		at := ev.Data.N*1000 + ev.Data.Percent
		if ev.Data.Total != 3 || at < last {
			t.Errorf("the bar went back, or is another's: %+v after %d", ev.Data, last)
		}
		if last = at; ev.Data.Percent > 0 {
			percents++
		}
	}
	if percents < 2 || last != 3000 {
		t.Errorf("%d percents, ending at %d:\n%s", percents, last, out)
	}
}

// What is made for Intel is named before anything is unpacked, by the app and
// not its database, on a computer that isn't (the fake Docker is a Mac's).
// MoneyMatter is one every homelab starts with.
func TestMoveInNamesWhatIsMadeForIntel(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_dawarich-dawarich-1", Image: "docker.io/freikin/dawarich:latest", Project: "homelab_dawarich", Service: "dawarich", Running: true},
		{Name: "homelab_dawarich-dawarich-db-1", Image: "docker.io/postgis/postgis:17-3.5-alpine", Project: "homelab_dawarich", Service: "dawarich-db", Running: true},
	})
	fakeSystemctl(t)
	old, media := clitest.RepoCopy(t)
	for _, d := range []string{"photos", "downloads"} {
		_ = os.MkdirAll(filepath.Join(media, d), 0o755)
	}
	bundle := filepath.Join(t.TempDir(), "move.tar")
	if out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply"); code != 0 {
		t.Fatalf("move out: exit %d:\n%s", code, out)
	}
	fresh, _ := clitest.RepoCopy(t)
	out, _ := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply")
	said, unpacked := strings.Index(out, "made for Intel processors, so slower here: Dawarich, MoneyMatter\n"), strings.Index(out, "Unpacking")
	if said < 0 || unpacked < said {
		t.Errorf("said at %d, unpacked at %d:\n%s", said, unpacked, out)
	}
}

// A file only an app's own container may read is never left out: there is no
// move file, it is named, and what ran runs again.
func TestAMoveThatCannotReadAFileMakesNone(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this account may read any file")
	}
	calls := clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	key := filepath.Join(old, "data", "appdata", "npm", "keys.json")
	if err := os.MkdirAll(filepath.Dir(key), 0o755); err != nil {
		t.Fatal(err)
	}
	// Too big for the backup before it, which goes on without it.
	if err := os.WriteFile(key, bytes.Repeat([]byte("the key itself"), backup.AppKeysMax/10), 0); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "move.tar")
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code == 0 || !strings.Contains(out, "data/appdata/npm/keys.json") || !strings.Contains(out, "the apps are started again") || strings.Contains(out, "the key itself") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if left, _ := filepath.Glob(bundle + "*"); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start ghostfolio-db") {
		t.Errorf("what ran did not start again:\n%s", log)
	}
}

// A key the backup before the move can't copy ends it there: no app is
// stopped, and no file is made.
func TestAMoveThatCannotBackUpAKeyStopsNothing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this account may read any file")
	}
	calls := clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	key := filepath.Join(old, "data", "appdata", "npm", "keys.json")
	if err := os.MkdirAll(filepath.Dir(key), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("the key itself"), 0); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "move.tar")
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code == 0 || !strings.Contains(out, "npm/keys.json did not come") || !strings.Contains(out, "nothing was stopped") || strings.Contains(out, "the key itself") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if left, _ := filepath.Glob(bundle + "*"); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop ") {
		t.Errorf("an app was stopped:\n%s", log)
	}
}

// The move file holds every password unencrypted: it is not made where a cloud
// drive would send it off, and says so when it is made anywhere else.
func TestMoveOutKeepsItsFileOutOfTheCloud(t *testing.T) {
	clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	folder := map[string]string{"darwin": "Library/CloudStorage/Dropbox"}[runtime.GOOS]
	cloud := filepath.Join(home, filepath.FromSlash(cmp.Or(folder, "Dropbox")))
	if err := os.MkdirAll(cloud, 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, old, "", "move", "out", "--to", filepath.Join(cloud, "move.tar"), "--apply")
	if code == 0 || !strings.Contains(out, "Dropbox keeps that folder in the cloud") || strings.Contains(out, "Backing up") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if left, _ := os.ReadDir(cloud); len(left) != 0 {
		t.Errorf("%s was made in the cloud's folder", left[0].Name())
	}
	// A folder that is a link into the cloud's is the cloud's too.
	link := filepath.Join(home, "handy")
	if err := os.Symlink(cloud, link); err == nil {
		out, code = homelabCmd(t, old, "", "move", "out", "--to", filepath.Join(link, "move.tar"), "--apply")
		if code == 0 || !strings.Contains(out, "Dropbox keeps that folder in the cloud") {
			t.Errorf("through a link, exit %d:\n%s", code, out)
		}
	} else if runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	bundle := filepath.Join(home, "move.tar")
	out, code = homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code != 0 || !strings.Contains(out, "holds every password and key, unencrypted") || strings.Contains(out, "or the cloud") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if st, err := os.Stat(bundle); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the move file: %v, %v", st, err)
	}
}

// oneStopped is Ghostfolio's database running and the app itself
// stopped on purpose.
func oneStopped() []docker.FakeContainer {
	return append(ghostfolioDB(),
		docker.FakeContainer{Name: "homelab_ghostfolio-ghostfolio-1", Image: "ghostfolio/ghostfolio:latest", Project: "homelab_ghostfolio", Service: "ghostfolio"})
}

// A move that can't be finished leaves this machine as it was: what ran runs
// again, what was stopped stays stopped, and no half file is left to carry over.
func TestAMoveThatCannotPackStartsOnlyWhatRan(t *testing.T) {
	calls := clitest.FakeDocker(t, oneStopped())
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	// The name is taken by a folder with a file in it, so the finished file can't take its place.
	bundle := filepath.Join(t.TempDir(), "move.tar")
	if err := os.MkdirAll(filepath.Join(bundle, "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(t.TempDir(), "stopped.json")
	t.Setenv("FAKE_ON_STOP", stopped.Path(old)+">"+seen)
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	// What ran was noted as it stopped, for a machine that goes down while it packs.
	if r := stopped.Load(seen); len(r) != 1 || r["ghostfolio-db"].Why != stopped.ForAJob {
		t.Errorf("noted as they stopped: %+v", r)
	}
	if r := stopped.Load(stopped.Path(old)); len(r) != 0 {
		t.Errorf("still noted once started again: %+v", r)
	}
	if code == 0 || !strings.Contains(out, "the apps are started again") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if _, err := os.Stat(bundle + ".partial"); !os.IsNotExist(err) {
		t.Errorf("a half-made move file is left: %v", err)
	}
	started := 0
	for _, line := range strings.Split(clitest.ReadCalls(t, calls), "\n") {
		_, what, ok := strings.Cut(line, " start")
		if !ok || !strings.Contains(line, "compose") {
			continue
		}
		started++
		if strings.TrimSpace(what) != "ghostfolio-db" {
			t.Errorf("started more than what ran: %q", line)
		}
	}
	if started != 1 {
		t.Errorf("%d starts, want the database's only:\n%s", started, clitest.ReadCalls(t, calls))
	}
}

// An app that did not stop would be packed while it writes its database.
func TestAMoveDoesNotPackWhileAnAppStillRuns(t *testing.T) {
	calls := clitest.FakeDocker(t, oneStopped())
	t.Setenv("FAKE_STOPS_FAIL_AFTER", "0")
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	bundle := filepath.Join(t.TempDir(), "move.tar")
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code == 0 || !strings.Contains(out, "nothing was packed") || !strings.Contains(out, "ghostfolio-db") || strings.Contains(out, "stopped the apps") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, f := range []string{bundle, bundle + ".partial"} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s was made: %v", f, err)
		}
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, " start ghostfolio-db") {
		t.Errorf("what ran was not started again:\n%s", log)
	}
}

// With no backup made first, the move stops nothing.
func TestAMoveWhoseBackupFailsStopsNothing(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	if err := os.WriteFile(filepath.Join(old, "recovery-staging"), nil, 0o600); err != nil { // no folder to back up into
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "move.tar")
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code == 0 || !strings.Contains(out, "so nothing was stopped") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, " stop") {
		t.Errorf("apps were stopped:\n%s", log)
	}
	if _, err := os.Stat(bundle); !os.IsNotExist(err) {
		t.Errorf("a move file was made: %v", err)
	}
}

func TestMoveInStopsForMissingFolders(t *testing.T) {
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t, "MEDIA_ROOT=/Volumes/NotHere")
	bundle := filepath.Join(t.TempDir(), "move.tar")
	if out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply"); code != 0 {
		t.Fatalf("move out: exit %d:\n%s", code, out)
	}
	fresh, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply")
	if code == 0 || !strings.Contains(out, "MEDIA_ROOT") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	// The same file again carries on too: what is here came from it, and is
	// not unpacked over.
	note := filepath.Join(fresh, "data", "appdata", "ntfy", "here.txt")
	_ = os.MkdirAll(filepath.Dir(note), 0o755)
	_ = os.WriteFile(note, []byte("as it is"), 0o600)
	if out, _ := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply"); !strings.Contains(out, "MEDIA_ROOT") || strings.Contains(out, "--force") || strings.Contains(out, "unpacked") {
		t.Errorf("its file again:\n%s", out)
	}
	if from := move.Left(fresh); from == "" {
		t.Error("the app doesn't see a move in to carry on")
	}
	// Carrying on after fixing the setting needs no file.
	if out, _ := homelabCmd(t, fresh, "", "move", "in", "--apply"); !strings.Contains(out, "MEDIA_ROOT") {
		t.Errorf("carrying on:\n%s", out)
	}
}

// A move in that stops with some of its files here (the drive pulled out,
// the disk full) is never carried on with half of them, and its file again
// needs no --force: what is here came from it. Another move's file does.
func TestMoveInRunAgainAfterStoppingHalfway(t *testing.T) {
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old, media := clitest.RepoCopy(t)
	for _, d := range []string{"photos", "downloads"} {
		_ = os.MkdirAll(filepath.Join(media, d), 0o755)
	}
	mealie := filepath.Join("data", "appdata", "mealie", "mealie.db")
	_ = os.MkdirAll(filepath.Dir(filepath.Join(old, mealie)), 0o755)
	_ = os.WriteFile(filepath.Join(old, mealie), []byte("recipes"), 0o600)
	_ = os.WriteFile(filepath.Join(old, "data", "zz-last.txt"), []byte("last"), 0o600)
	bundle, other := filepath.Join(t.TempDir(), "move.tar"), filepath.Join(t.TempDir(), "other.tar")
	for _, to := range []string{bundle, other} {
		if out, code := homelabCmd(t, old, "", "move", "out", "--to", to, "--apply"); code != 0 {
			t.Fatalf("move out: exit %d:\n%s", code, out)
		}
	}
	whole, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	// Cut short inside its last file, past the tar's 1024 closing bytes.
	if err := os.WriteFile(bundle, whole[:len(whole)-1536], 0o600); err != nil {
		t.Fatal(err)
	}
	fresh, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(fresh, ".env"))
	if out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply"); code == 0 || !strings.Contains(out, "unpacking") {
		t.Fatalf("half a file (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(fresh, mealie)); !os.IsNotExist(err) {
		t.Fatalf("unpacked from a file that isn't whole: %v", err)
	}
	if err := os.WriteFile(bundle, whole, 0o600); err != nil {
		t.Fatal(err)
	}
	// A folder with something in it, where a later file goes, stops it halfway.
	inTheWay := filepath.Join(fresh, "data", "zz-last.txt")
	if err := os.MkdirAll(filepath.Join(inTheWay, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply"); code == 0 || !strings.Contains(out, "unpacking") {
		t.Fatalf("stopped halfway (exit %d):\n%s", code, out)
	}
	if got, _ := os.ReadFile(filepath.Join(fresh, mealie)); string(got) != "recipes" {
		t.Fatalf("no apps' data here yet, so this proves nothing: %q", got)
	}
	if out, code := homelabCmd(t, fresh, "", "move", "in", "--apply"); code == 0 || !strings.Contains(out, "stopped before all its files were here") {
		t.Errorf("carried on with half the files (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, fresh, "", "move", "in", other, "--apply"); code == 0 || !strings.Contains(out, "already has apps' data") {
		t.Errorf("another move's file (exit %d):\n%s", code, out)
	}
	if err := os.RemoveAll(inTheWay); err != nil {
		t.Fatal(err)
	}
	// Set up afresh after it failed, and used: what is here is newer than the backup.
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_mealie-mealie-1", Image: "x", Project: "homelab_mealie", Service: "mealie"}})
	if out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply"); code == 0 || !strings.Contains(out, "apps have started here since") {
		t.Fatalf("replaced a homelab in use (exit %d):\n%s", code, out)
	}
	clitest.FakeDocker(t, nil)
	if out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply"); code != 0 {
		t.Fatalf("its file again (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(fresh, "data", "homelab-move-started.json")); !os.IsNotExist(err) {
		t.Errorf("still marked as half here: %v", err)
	}
}

// Every folder the old computer's settings name is asked for, the backups'
// first of all: made here instead, they would go to this disk and look fine.
func TestMoveInMakesNoFolderOfTheOldComputers(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	gone := filepath.ToSlash(filepath.Join(t.TempDir(), "old"))
	keys := []string{"BACKUP_DESTINATION", "KOPIA_REPOSITORY", "KIWIX_ZIM_ROOT", "FRIGATE_RECORDINGS"}
	for _, value := range []string{gone, "~/not here"} {
		var env []string
		for _, k := range keys {
			env = append(env, k+"="+value)
		}
		old, media := clitest.RepoCopy(t, env...)
		for _, d := range []string{"photos", "downloads"} {
			_ = os.MkdirAll(filepath.Join(media, d), 0o755)
		}
		bundle := filepath.Join(t.TempDir(), "move.tar")
		if out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply"); code != 0 {
			t.Fatalf("move out: exit %d:\n%s", code, out)
		}
		_ = os.WriteFile(calls, nil, 0o600)
		fresh, _ := clitest.RepoCopy(t)
		out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply")
		if code == 0 {
			t.Errorf("%s: moved in:\n%s", value, out)
		}
		for _, k := range keys {
			if !strings.Contains(out, k+" (") {
				t.Errorf("%s: %s isn't asked for:\n%s", value, k, out)
			}
		}
		if log := clitest.ReadCalls(t, calls); strings.Contains(log, " up ") {
			t.Errorf("%s: an app started before the folders were right:\n%s", value, log)
		}
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Errorf("the old computer's folder was made here: %v", err)
	}
}

func TestMoveInFromAnotherSystem(t *testing.T) {
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t, `MEDIA_ROOT=Q:\Hobbies`, "ADGUARD_DNS_BIND_IP=10.9.9.9", "PUID=4242", "PGID=4242")
	bundle := filepath.Join(t.TempDir(), "move.tar")
	if out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply"); code != 0 {
		t.Fatalf("move out: exit %d:\n%s", code, out)
	}
	fresh, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, fresh, "", "move", "in", bundle, "--apply")
	if code == 0 || !strings.Contains(out, `MEDIA_ROOT (the media drive) is Q:\Hobbies, which is not on this machine`) {
		t.Fatalf("a Windows drive moved here (exit %d):\n%s", code, out)
	}
	data, _ := os.ReadFile(filepath.Join(fresh, ".env"))
	if strings.Contains(string(data), "10.9.9.9") {
		t.Errorf("AdGuard Home still listens on the old machine's address:\n%s", data)
	}
	if os.Getuid() > 0 && strings.Contains(string(data), "PUID=4242") {
		t.Errorf("the old machine's account ids came along:\n%s", data)
	}
}

// Two records written within the same tick share a modification time: the
// later name, the later record, is the newest.
func TestNewestInBreaksATieByName(t *testing.T) {
	dir := t.TempDir()
	same := time.Date(2026, 10, 27, 3, 30, 0, 0, time.UTC)
	for _, name := range []string{"images-20260927-033000.json", "images-20261027-043000.json", "images-20261027-033000.json"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, same, same); err != nil {
			t.Fatal(err)
		}
	}
	if got := filepath.Base(backupcmd.NewestIn(dir)); got != "images-20261027-043000.json" {
		t.Errorf("newest: %s", got)
	}
	// A newer time still wins over a later name.
	newer := filepath.Join(dir, "images-20260927-033000.json")
	if err := os.Chtimes(newer, same.Add(time.Second), same.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := backupcmd.NewestIn(dir); got != newer {
		t.Errorf("newest: %s", got)
	}
}

// The apps' data kept outside the homelab folder (APPDATA_ROOT, quality-loop D3) would be left behind by a move: Move
// out says so and packs nothing.
func TestMoveOutRefusesDataKeptElsewhere(t *testing.T) {
	clitest.FakeDocker(t, ghostfolioDB())
	fakeSystemctl(t)
	old, _ := clitest.RepoCopy(t)
	elsewhere := t.TempDir()
	env, err := os.ReadFile(filepath.Join(old, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, ".env"), append(env, []byte("\nAPPDATA_ROOT="+elsewhere+"\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "move.tar")
	out, code := homelabCmd(t, old, "", "move", "out", "--to", bundle, "--apply")
	if code == 0 || !strings.Contains(out, "APPDATA_ROOT") || !strings.Contains(out, "leave it behind") {
		t.Errorf("Move out with the apps' data elsewhere (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(bundle); err == nil {
		t.Error("a move file was made anyway")
	}
}
