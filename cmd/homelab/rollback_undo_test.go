package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// toRollBack is a homelab whose ntfy was updated an hour ago, with the copy from before.
func toRollBack(t *testing.T) (root, calls string) {
	t.Helper()
	root, _ = clitest.RepoCopy(t)
	if err := os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	t.Setenv("FAKE_IMAGE_ID", "sha256:new")
	if out, code := homelabCmd(t, root, "", "update", "ntfy"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	hist.Apps["ntfy"] = &updates.Record{Ref: "binwiederhier/ntfy:latest", Current: "sha256:new", Previous: "sha256:old", Updated: time.Now().Add(-time.Hour)}
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	return root, clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:new")})
}

// A rollback that fails halfway through the app's data puts today's back, all of it, and the app runs again on the
// version it had. It was left stopped, for the household to repair by hand.
func TestARollbackThatFailsHalfwayPutsTodaysDataBack(t *testing.T) {
	root, calls := toRollBack(t)
	t.Setenv("FAKE_LOAD_FAILS_AT", "2") // the first of its two is replaced already
	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code == 0 || !strings.Contains(out, "so nothing was changed") || !strings.Contains(out, "today's data was put back") || strings.Contains(out, "left stopped") || strings.Contains(out, "only partly") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if n := strings.Count(log, "tar xzf"); n != 4 {
		t.Errorf("%d loads: want the two, then both of today's:\n%s", n, log)
	}
	if load, start := strings.LastIndex(log, "tar xzf"), strings.LastIndex(log, " start ntfy\n"); start < load {
		t.Errorf("not started again after today's was back:\n%s", log)
	}
	if strings.Contains(log, "image tag") || strings.Contains(log, "--force-recreate") {
		t.Errorf("its image was changed:\n%s", log)
	}
	staging := filepath.Join(root, "recovery-staging")
	if _, ok, _ := backup.Unfinished(staging, "ntfy"); ok {
		t.Error("still noted as cut short")
	}
	if kept, _ := filepath.Glob(filepath.Join(staging, backup.RolledBackFolder, "ntfy", "*", "*.tar.gz")); len(kept) != 2 {
		t.Errorf("what was set aside stays: %v", kept)
	}
	if r := updates.LoadHistory(updates.HistoryPath(root)).Apps["ntfy"]; r == nil || !r.RolledBack.IsZero() || r.Previous != "sha256:old" {
		t.Errorf("recorded as rolled back: %+v", r)
	}
}

// cutApp is ntfy after a rollback was cut short: running or not, and last started then.
func cutApp(t *testing.T, root string, running bool, started time.Time) (calls string) {
	t.Helper()
	c := ntfyWith(root, "sha256:new")
	c.Running, c.StartedAt = running, started
	return clitest.FakeDocker(t, []docker.FakeContainer{c})
}

// Ended while it replaced the app's data, or while it put today's back (the power, a kill): what the app holds is a
// mix, and only the copy set aside first is today's.
func TestARollbackCutShort(t *testing.T) {
	cut := func(t *testing.T) (root, calls string, today backup.UpdateCopy) {
		root, _ = toRollBack(t)
		staging := filepath.Join(root, "recovery-staging")
		cp, ok := backup.LatestCopy(staging, "ntfy")
		if !ok {
			t.Fatal("no copy from before the update")
		}
		today = backup.UpdateCopy{App: "ntfy", When: time.Now().Add(-time.Minute), Mounts: cp.Mounts, Dir: filepath.Join(staging, backup.RolledBackFolder, "ntfy", "20260101-000000")}
		if err := os.MkdirAll(today.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, m := range today.Mounts {
			if err := os.WriteFile(filepath.Join(today.Dir, m.Archive), []byte("today"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := today.Save(); err != nil {
			t.Fatal(err)
		}
		if err := today.Begin(); err != nil {
			t.Fatal(err)
		}
		return root, cutApp(t, root, false, today.When.Add(-time.Hour)), today
	}

	t.Run("undo", func(t *testing.T) {
		root, calls, _ := cut(t)
		if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo"); code != 0 || strings.Contains(clitest.ReadCalls(t, calls), "tar xzf") {
			t.Fatalf("a preview changed something (exit %d):\n%s", code, out)
		}
		t.Setenv("FAKE_LOAD_FAILS_AT", "2")
		out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
		if code == 0 || !strings.Contains(out, "left stopped") || !strings.Contains(out, "homelab rollback ntfy --undo") || strings.Contains(clitest.ReadCalls(t, calls), " start ntfy\n") {
			t.Fatalf("an undo that failed (exit %d):\n%s", code, out)
		}
		if held := stopped.Load(stopped.Path(root)); len(held.Due(time.Now())) != 0 {
			t.Errorf("the awake job would start it on a mix: %v", held)
		}
		t.Setenv("FAKE_LOAD_FAILS_AT", "")
		out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
		log := clitest.ReadCalls(t, calls)
		if code != 0 || strings.LastIndex(log, " start ntfy\n") < strings.LastIndex(log, "tar xzf") {
			t.Fatalf("exit %d:\n%s\n%s", code, out, log)
		}
		if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply"); code == 0 || !strings.Contains(out, "nothing to undo") {
			t.Errorf("undone twice (exit %d):\n%s", code, out)
		}
	})

	t.Run("rolled back again", func(t *testing.T) {
		root, calls, today := cut(t)
		if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply"); code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		// Today's goes back before it is set aside again: else the mix would be kept as today's.
		log := clitest.ReadCalls(t, calls)
		if undo, aside := strings.Index(log, "tar xzf"), strings.Index(log, "tar czf"); undo < 0 || aside < undo || strings.Count(log, "tar xzf") != 4 {
			t.Errorf("order:\n%s", log)
		}
		if _, ok, _ := backup.Unfinished(filepath.Join(root, "recovery-staging"), "ntfy"); ok {
			t.Error("still noted as cut short")
		}
		if data, _ := os.ReadFile(filepath.Join(today.Dir, today.Mounts[0].Archive)); string(data) != "today" {
			t.Errorf("the first copy of today's: %q", data)
		}
	})

	// Started by hand after the cut, and used since: what was set aside is older than what it holds, and never
	// replaces it unasked.
	for name, running := range map[string]bool{"started since": true, "started since, and stopped": false} {
		t.Run(name, func(t *testing.T) {
			root, _, today := cut(t)
			calls := cutApp(t, root, running, today.When.Add(30*time.Second))
			out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
			if code == 0 || !strings.Contains(out, "has run since") || !strings.Contains(out, filepath.Base(today.Dir)) || strings.Contains(clitest.ReadCalls(t, calls), "tar xzf") {
				t.Fatalf("undo (exit %d):\n%s", code, out)
			}
			if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply"); code != 0 {
				t.Fatalf("exit %d:\n%s", code, out)
			}
			log := clitest.ReadCalls(t, calls)
			if aside, load := strings.LastIndex(log, "tar czf"), strings.Index(log, "tar xzf"); aside < 0 || load < aside || strings.Count(log, "tar xzf") != 2 {
				t.Errorf("want what it holds set aside, then only the earlier copy loaded:\n%s", log)
			}
			if data, _ := os.ReadFile(filepath.Join(today.Dir, today.Mounts[0].Archive)); string(data) != "today" {
				t.Errorf("the first copy: %q", data)
			}
		})
	}

	t.Run("the version alone", func(t *testing.T) {
		root, calls, _ := cut(t)
		out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--image-only", "--apply")
		log := clitest.ReadCalls(t, calls)
		if code == 0 || !strings.Contains(out, "--undo") || strings.Contains(log, "image tag") || strings.Contains(log, " up ") {
			t.Fatalf("started on a mix (exit %d):\n%s\n%s", code, out, log)
		}
	})

	t.Run("and today's can't go back", func(t *testing.T) {
		root, calls, today := cut(t)
		t.Setenv("FAKE_LOAD_FAILS", "1")
		out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
		log := clitest.ReadCalls(t, calls)
		if code == 0 || !strings.Contains(out, "left stopped") || !strings.Contains(out, "--undo") || strings.Contains(log, "tar czf") || strings.Contains(log, " start ntfy\n") {
			t.Fatalf("exit %d:\n%s\n%s", code, out, log)
		}
		if got, ok, _ := backup.Unfinished(filepath.Join(root, "recovery-staging"), "ntfy"); !ok || got.Dir != today.Dir {
			t.Errorf("the copy to put back: %+v", got)
		}
	})
}

// Ended while it set today's data aside: nothing of the app's was replaced, so there is nothing to undo, the awake job
// starts it again, and what was half set aside is never taken for a copy of today's.
func TestARollbackCutShortWhileSettingAside(t *testing.T) {
	root, calls := toRollBack(t)
	staging := filepath.Join(root, "recovery-staging")
	half := filepath.Join(staging, backup.RolledBackFolder, "ntfy", "20260101-000000")
	if err := os.MkdirAll(half, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(half, "1-ntfy.tar.gz"), []byte("hal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := stopped.NoteForAJob(stopped.Path(root), time.Now(), "ntfy"); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply"); code == 0 || !strings.Contains(out, "nothing to undo") || strings.Contains(clitest.ReadCalls(t, calls), "tar xzf") {
		t.Fatalf("undo (exit %d):\n%s", code, out)
	}
	if held := stopped.Load(stopped.Path(root)); len(held) != 1 {
		t.Errorf("the awake job no longer starts it: %v", held)
	}
	t.Setenv("FAKE_LOAD_FAILS_AT", "1")
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply"); code == 0 || !strings.Contains(out, "today's data was put back") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, half) || strings.Index(log, "tar czf") > strings.Index(log, "tar xzf") {
		t.Errorf("today's is set aside afresh first:\n%s", log)
	}
}

// Ctrl-C during rollback --data, with some of it replaced: today's goes back, and the app runs again. Its start was
// tried on the interrupted command's own time, so it stayed stopped.
func TestAnInterruptedDataRestoreRunsAgain(t *testing.T) {
	root, _ := toRollBack(t)
	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	hist.Apps["ntfy"] = &updates.Record{Ref: "binwiederhier/ntfy:latest", Current: "sha256:old", RolledBack: time.Now(), Updated: time.Now().Add(-time.Hour)}
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() { // interrupted once the first load has begun
		for ctx.Err() == nil {
			if data, _ := os.ReadFile(calls); strings.Contains(string(data), "tar xzf") {
				stop()
			}
			time.Sleep(time.Millisecond)
		}
	}()
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: c}}
	err = h.BackupCmd().Rollback(ctx, []string{"ntfy", "--data", "--apply"})
	log := clitest.ReadCalls(t, calls)
	if err == nil || !strings.Contains(err.Error(), "today's data was put back") {
		t.Fatalf("%v\n%s", err, log)
	}
	if up := strings.LastIndex(log, "up --detach --no-deps ntfy"); up < strings.LastIndex(log, "tar xzf") {
		t.Errorf("left stopped:\n%s", log)
	}
}

// The earlier data is in, but its version can't be put under the app's name: the newer one must not start on it, and
// --undo puts today's back.
func TestARollbackWhoseVersionCantGoBackCanBeUndone(t *testing.T) {
	root, _ := toRollBack(t)
	calls := cutApp(t, root, true, time.Now().Add(-time.Hour))
	t.Setenv("FAKE_TAG_FAILS", "1")
	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
	if log := clitest.ReadCalls(t, calls); code == 0 || !strings.Contains(out, "homelab rollback ntfy --undo") || strings.Contains(log, " start ntfy\n") || strings.Contains(log, " up ") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	calls = cutApp(t, root, false, time.Now().Add(-time.Hour))
	out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
	if log := clitest.ReadCalls(t, calls); code != 0 || strings.Count(log, "tar xzf") != 2 || strings.LastIndex(log, " start ntfy\n") < strings.LastIndex(log, "tar xzf") {
		t.Fatalf("undo (exit %d):\n%s\n%s", code, out, log)
	}
}

// Nothing that starts apps by itself starts one whose data is half of each day: at login (the power went, the computer
// restarted), the nightly update, the watchdog, the awake job. --undo still works after each.
func TestNothingStartsAnAppWhoseRollbackWasCutShort(t *testing.T) {
	for name, args := range map[string][]string{
		"login":          {"up", "--apply"},
		"nightly update": {"update", "--all", "--nightly", "--apply"},
		"watchdog":       {"watchdog"},
	} {
		t.Run(name, func(t *testing.T) {
			root := cutForReal(t)
			calls := cutApp(t, root, false, time.Now().Add(-time.Hour))
			out, _ := homelabCmd(t, root, "", args...)
			if log := clitest.ReadCalls(t, calls); startsNtfy(log) {
				t.Fatalf("started on a mix:\n%s\n%s", out, log)
			}
			calls = cutApp(t, root, false, time.Now().Add(-time.Hour))
			out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
			if log := clitest.ReadCalls(t, calls); code != 0 || strings.Count(log, "tar xzf") != 2 || !startsNtfy(log) {
				t.Fatalf("undo (exit %d):\n%s\n%s", code, out, log)
			}
			if held := stopped.Load(stopped.Path(root)); len(held) != 0 {
				t.Errorf("still noted as stopped: %v", held)
			}
		})
	}
}

// cutForReal leaves ntfy as a rollback that failed, and whose undo failed too, does.
func cutForReal(t *testing.T) (root string) {
	t.Helper()
	root, _ = toRollBack(t)
	t.Setenv("FAKE_LOAD_FAILS", "1")
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply"); code == 0 || !strings.Contains(out, "left stopped") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	t.Setenv("FAKE_LOAD_FAILS", "")
	return root
}

// startsNtfy says whether Compose was asked to start it.
func startsNtfy(log string) bool {
	for _, line := range strings.Split(log, "\n") {
		f := strings.Fields(line)
		if slices.Contains(f, "ntfy") && (slices.Contains(f, "up") || slices.Contains(f, "start") || slices.Contains(f, "restart")) {
			return true
		}
	}
	return false
}

// Start by hand (here, from Home or a phone, or by its address) doesn't take the mix with one press: it names --undo.
// Only --as-it-is, at the computer, does, and what was set aside stays.
func TestStartRefusesAnAppWhoseRollbackWasCutShort(t *testing.T) {
	root := cutForReal(t)
	calls := cutApp(t, root, false, time.Now().Add(-time.Hour))
	for _, args := range [][]string{{"start", "ntfy"}, {"start", "--ready", "ntfy"}, {"restart", "ntfy"}, {"update", "ntfy"}, {"install", "ntfy", "--apply"}} {
		out, code := homelabCmd(t, root, "", args...)
		if code == 0 || !strings.Contains(out, "homelab rollback ntfy --undo") {
			t.Errorf("%v: exit %d\n%s", args, code, out)
		}
	}
	if log := clitest.ReadCalls(t, calls); startsNtfy(log) && !strings.Contains(log, "pull") {
		t.Fatalf("started on a mix:\n%s", log)
	}
	// With others, those start.
	out, code := homelabCmd(t, root, "", "start", "ntfy", "uptime-kuma")
	if log := clitest.ReadCalls(t, calls); code != 0 || startsNtfy(log) || !strings.Contains(log, " start uptime-kuma") || !strings.Contains(out, "--undo") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	out, code = homelabCmd(t, root, "", "start", "ntfy", "--as-it-is")
	if code != 0 || !startsNtfy(clitest.ReadCalls(t, calls)) || !strings.Contains(out, "recovery-staging/rolled-back/ntfy/") {
		t.Fatalf("--as-it-is: exit %d\n%s", code, out)
	}
	if kept, _ := filepath.Glob(filepath.Join(root, "recovery-staging", backup.RolledBackFolder, "ntfy", "*", "*.tar.gz")); len(kept) != 2 {
		t.Errorf("what was set aside: %v", kept)
	}
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply"); code == 0 || !strings.Contains(out, "nothing to undo") {
		t.Errorf("undone over what it has held since (exit %d):\n%s", code, out)
	}
}

// Started outside the homelab (Docker Desktop) and used since, then its container made again, which has never run as
// far as Docker knows: the awake job saw it running, so --undo still doesn't replace what it holds.
func TestAnAppRunOutsideSinceItsRollbackWasCutShort(t *testing.T) {
	root := cutForReal(t)
	cutApp(t, root, true, time.Now().Add(time.Minute))
	h, client := homelabAt(t, root)
	cs, err := client.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.JobsCmd().StartWhenDue(context.Background(), client, cs, time.Now())
	if held := stopped.Load(stopped.Path(root)); len(held) != 0 {
		t.Errorf("still noted as stopped: %v", held)
	}
	calls := cutApp(t, root, false, time.Time{})
	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
	if code == 0 || !strings.Contains(out, "has run since") || strings.Contains(clitest.ReadCalls(t, calls), "tar xzf") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "start", "ntfy"); code != 0 {
		t.Errorf("start: exit %d\n%s", code, out)
	}
}

// Ended between the mark and the note, in either order: the app holds one day's data, and comes back.
func TestTheNoteOfAHalfPutBackAppWithoutItsMark(t *testing.T) {
	root, _ := toRollBack(t)
	calls := cutApp(t, root, false, time.Now().Add(-time.Hour))
	path := stopped.Path(root)
	if err := stopped.HoldHalf(path, time.Now(), "ntfy"); err != nil {
		t.Fatal(err)
	}
	h, client := homelabAt(t, root)
	cs, err := client.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the note first, the start a minute later
		h.JobsCmd().StartWhenDue(context.Background(), client, cs, time.Now().Add(time.Second))
	}
	if !startsNtfy(clitest.ReadCalls(t, calls)) || len(stopped.Load(path)) != 0 {
		t.Errorf("not started: %v", stopped.Load(path))
	}
}

// The record beside the mark can't be read: the data is a mix all the same, so nothing starts it or puts anything back,
// and the folder is named.
func TestARollbackCutShortWhoseRecordCantBeRead(t *testing.T) {
	root := cutForReal(t)
	was, _, err := backup.Unfinished(filepath.Join(root, "recovery-staging"), "ntfy")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(was.Dir, "copy.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := cutApp(t, root, false, time.Now().Add(-time.Hour))
	for _, args := range [][]string{{"rollback", "ntfy", "--undo", "--apply"}, {"rollback", "ntfy", "--apply"}, {"rollback", "ntfy", "--image-only", "--apply"}, {"start", "ntfy"}, {"up", "--apply"}} {
		out, code := homelabCmd(t, root, "", args...)
		if args[0] != "up" && (code == 0 || !strings.Contains(out, filepath.Base(was.Dir))) {
			t.Errorf("%v: exit %d\n%s", args, code, out)
		}
	}
	if log := clitest.ReadCalls(t, calls); startsNtfy(log) || strings.Contains(log, "tar xzf") || strings.Contains(log, "image tag") {
		t.Fatalf("something was changed:\n%s", log)
	}
}

// Stopped by the household before the rollback: still theirs after --undo, which doesn't start it.
func TestUndoLeavesAnAppTheHouseholdStoppedStopped(t *testing.T) {
	root, _ := toRollBack(t)
	cutApp(t, root, false, time.Now().Add(-time.Hour))
	mine := stopped.Stop{Since: time.Now().Add(-time.Hour).Truncate(time.Second).UTC()}
	if err := (stopped.Record{"ntfy": mine}).Save(stopped.Path(root)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_LOAD_FAILS", "1")
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply"); code == 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	t.Setenv("FAKE_LOAD_FAILS", "")
	calls := cutApp(t, root, false, time.Now().Add(-time.Hour))
	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
	if log := clitest.ReadCalls(t, calls); code != 0 || strings.Count(log, "tar xzf") != 2 || startsNtfy(log) {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	if got := stopped.Load(stopped.Path(root))["ntfy"]; !got.Since.Equal(mine.Since) || got.Why != "" || got.Was != nil {
		t.Errorf("their stop is %+v, want %+v", got, mine)
	}
}

// Removed after the cut, it has no container to start: --undo makes one.
func TestUndoAfterTheAppWasRemoved(t *testing.T) {
	root := cutForReal(t)
	calls := clitest.FakeDocker(t, nil)
	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
	if log := clitest.ReadCalls(t, calls); code != 0 || !strings.Contains(log, "up --detach ntfy") || strings.Count(log, "tar xzf") != 2 {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
}

// The night's backup doesn't keep a mix of two days as a good copy: it says the app wasn't backed up.
func TestTheBackupLeavesOutAnAppHalfPutBack(t *testing.T) {
	root := cutForReal(t)
	cutApp(t, root, false, time.Now().Add(-time.Hour))
	out, _ := homelabCmd(t, root, "", "backup", "--apply", "--apps", "ntfy")
	if !strings.Contains(out, "ntfy is not running: not backed up") {
		t.Errorf("%s", out)
	}
}

func homelabAt(t *testing.T, root string) (*homelab, *docker.Client) {
	t.Helper()
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: c}}
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return h, client
}

// A rollback that worked is undone too: today's data goes back in with the version it belongs to, and the updates run
// again as they did. One set aside without its version isn't guessed at.
func TestARollbackThatWorkedIsUndone(t *testing.T) {
	answers := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(answers.Close)
	wait, every := backupcmd.GoBackWait, backupcmd.GoBackEvery
	backupcmd.GoBackWait, backupcmd.GoBackEvery = 2*time.Second, time.Millisecond
	t.Cleanup(func() { backupcmd.GoBackWait, backupcmd.GoBackEvery = wait, every })
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(answers.URL, "http://"))
	for name, c := range map[string]struct {
		before []string // what was run to go back
		image  string   // what it runs then
		held   bool
	}{
		"with its data":       {[]string{"--apply"}, "sha256:old", false},
		"its data on its own": {[]string{"--data", "--apply"}, "sha256:old", true},
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := toRollBack(t)
			env, err := envfile.Load(filepath.Join(root, ".env"))
			if err != nil {
				t.Fatal(err)
			}
			env.Set("NTFY_PORT", port)
			if err := env.Save(); err != nil {
				t.Fatal(err)
			}
			if c.held { // its data stayed when it was rolled back
				if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--image-only", "--apply"); code != 0 {
					t.Fatalf("exit %d:\n%s", code, out)
				}
				clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
			}
			out, code := homelabCmd(t, root, "", append([]string{"rollback", "ntfy"}, c.before...)...)
			if code != 0 || !strings.Contains(out, "homelab rollback ntfy --undo") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
			was, ok := backup.ToUndo(filepath.Join(root, "recovery-staging"), "ntfy")
			if want := map[bool]string{false: "sha256:new", true: "sha256:old"}[c.held]; !ok || was.ImageID != want || was.WentBack.Held != c.held {
				t.Fatalf("its record: %+v, %v", was, ok)
			}
			calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, c.image)})
			ids, _ := json.Marshal(map[string]string{"sha256:new": "sha256:new", "sha256:old": "sha256:old", was.ImageID: was.ImageID})
			if err := os.WriteFile(filepath.Join(filepath.Dir(calls), "imageids.json"), ids, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("FAKE_IMAGE_ID", c.image)
			out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
			log := clitest.ReadCalls(t, calls)
			if code != 0 || !strings.Contains(out, "Undo the rollback of ntfy") || !strings.Contains(out, "again. What it held until now is in") {
				t.Fatalf("exit %d:\n%s\n%s", code, out, log)
			}
			if tagged := strings.Contains(log, "image tag sha256:new"); tagged == c.held {
				t.Errorf("its version: %v\n%s", tagged, log)
			}
			f := fakeNights{root: root}
			if got := slices.Contains(f.held(t), "ntfy"); got != c.held {
				t.Errorf("updates held: %v, want %v", got, c.held)
			}
			if r := updates.LoadHistory(updates.HistoryPath(root)).Apps["ntfy"]; r == nil || r.Current != was.ImageID || r.Previous != "" {
				t.Errorf("its record: %+v", r)
			}
		})
	}
}

func TestWhatWasSetAsideWithoutItsVersionStays(t *testing.T) {
	root, calls := toRollBack(t)
	old := backup.UpdateCopy{App: "ntfy", When: time.Now(), Dir: filepath.Join(root, "recovery-staging", backup.RolledBackFolder, "ntfy", "20261230-053100")}
	if err := os.MkdirAll(old.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := old.Save(); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply")
	if code == 0 || !strings.Contains(out, "can't tell which one it belongs to") || !strings.Contains(out, "20261230-053100") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	untouched(t, clitest.ReadCalls(t, calls))
}
