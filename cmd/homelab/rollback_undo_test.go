package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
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
	if _, ok := backup.Unfinished(staging, "ntfy"); ok {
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
		if held := stopped.Load(stopped.Path(root)); len(held) != 0 {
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
		if _, ok := backup.Unfinished(filepath.Join(root, "recovery-staging"), "ntfy"); ok {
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
		if got, ok := backup.Unfinished(filepath.Join(root, "recovery-staging"), "ntfy"); !ok || got.Dir != today.Dir {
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
