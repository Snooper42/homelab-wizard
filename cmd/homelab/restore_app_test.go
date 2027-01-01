package main

import (
	"encoding/json"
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
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// toGoBack is newNights with pages that answer as well says, and no long waits.
func toGoBack(t *testing.T, well *bool) (*fakeNights, string) {
	t.Helper()
	wait, every := backupcmd.GoBackWait, backupcmd.GoBackEvery
	backupcmd.GoBackWait, backupcmd.GoBackEvery = 2*time.Second, time.Millisecond
	t.Cleanup(func() { backupcmd.GoBackWait, backupcmd.GoBackEvery = wait, every })
	f, calls := newNights(t)
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !*well {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(page.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(page.URL, "http://"))
	env, err := envfile.Load(filepath.Join(f.root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"MEMOS_PORT", "DOCMOST_PORT", "SONARR_PORT"} {
		env.Set(k, port)
	}
	if err := env.Save(); err != nil {
		t.Fatal(err)
	}
	return f, calls
}

func (f *fakeNights) goBack(t *testing.T, app string, more ...string) (string, int) {
	t.Helper()
	out, code := homelabCmd(t, f.root, "", append([]string{"restore", "app", app, "--night", "2026-12-30", "--apply"}, more...)...)
	if left, _ := filepath.Glob(filepath.Join(f.root, "recovery-staging", "night", "*")); len(left) > 0 {
		t.Errorf("left behind: %q\n%s", left, out)
	}
	return out, code
}

func (f *fakeNights) aside(app string) []string {
	kept, _ := filepath.Glob(filepath.Join(f.root, "recovery-staging", backup.RolledBackFolder, app, "*"))
	return kept
}

func (f *fakeNights) held(t *testing.T) []string {
	t.Helper()
	env, err := envfile.Load(filepath.Join(f.root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	return updates.Held(env.Map())
}

// inOrder checks that each of want is in the log, after the one before it.
func inOrder(t *testing.T, log string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(log[at:], w)
		if i < 0 {
			t.Fatalf("no %q after the one before it:\n%s", w, log)
		}
		at += i + len(w)
	}
}

// untouched checks that an app was neither stopped nor started, nor its data or version changed.
func untouched(t *testing.T, log string) {
	t.Helper()
	for _, l := range strings.Split(log, "\n") {
		if strings.HasPrefix(l, "compose") && (strings.Contains(l, " stop") || strings.Contains(l, " up ") || strings.Contains(l, " start")) || strings.Contains(l, "tar xzf") || strings.Contains(l, "image tag") {
			t.Errorf("the app itself was touched: %s", l)
		}
	}
}

// An app goes back to a night: all of it is brought back and checked first, what it holds today is set aside, and it
// stays on that night's version until its updates are let go.
func TestAnAppGoesBackToANight(t *testing.T) {
	well := true
	f, calls := toGoBack(t, &well)
	out, code := f.goBack(t, "memos")
	log := clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(out, "Memos is back to Wed, Dec 30 2026, 5:30 AM") || !strings.Contains(out, "homelab updates release memos") || !strings.Contains(out, "homelab rollback memos --undo") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	staging := filepath.Join(f.root, "recovery-staging")
	inOrder(t, log,
		"/night/database/copy.db", // that night's copy, checked
		"/night/memos_prod.db that-night",
		"--exclude ./memos_prod.db.damaged-that-night*", // without the file it was writing
		" stop memos\n",
		"/data/appdata/memos:/data:ro alpine:3 tar czf", // today's, set aside
		"tar xzf",
		"image tag sha256:memos neosmemo/memos:stable",
		"up --detach --no-deps --force-recreate memos",
		"/data/memos_prod.db", // opened again, with the app on it
	)
	aside := f.aside("memos")
	if len(aside) != 1 || !strings.Contains(out, filepath.Base(aside[0])) {
		t.Fatalf("set aside: %v\n%s", aside, out)
	}
	if kept, _ := filepath.Glob(filepath.Join(aside[0], "*.tar.gz")); len(kept) != 1 {
		t.Errorf("what it held: %v", kept)
	}
	if _, cut, _ := backup.Unfinished(staging, "memos"); cut || len(stopped.Load(stopped.Path(f.root))) != 0 {
		t.Error("still noted as half done")
	}
	if held := f.held(t); !slices.Contains(held, "memos") {
		t.Errorf("updates held: %v", held)
	}
	// Not an update to roll back from, for the watchdog least of all.
	if r := updates.LoadHistory(updates.HistoryPath(f.root)).Apps["memos"]; r == nil || r.Current != "sha256:memos" || r.Previous != "" {
		t.Errorf("its record: %+v", r)
	}

	// Once more, and what was set aside isn't replaced, nor added to unasked.
	out, code = f.goBack(t, "memos")
	if code == 0 || !strings.Contains(out, "still set aside") || !strings.Contains(out, "--keep") || !strings.Contains(out, "homelab rollback memos --delete "+filepath.Base(aside[0])) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if out, code = f.goBack(t, "memos", "--keep"); code != 0 || len(f.aside("memos")) != 2 {
		t.Errorf("--keep: exit %d, set aside %v:\n%s", code, f.aside("memos"), out)
	}
}

// The version it ran that night is fetched when it is gone from here, before the app is stopped.
func TestAnAppGoesBackWithThatNightsVersion(t *testing.T) {
	well := true
	f, calls := toGoBack(t, &well)
	here := func(ids map[string]string) {
		data, _ := json.Marshal(ids)
		if err := os.WriteFile(filepath.Join(filepath.Dir(calls), "imageids.json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	here(map[string]string{"neosmemo/memos:stable": "sha256:newer", "neosmemo/memos@sha256:aa": "sha256:memos"})
	if err := os.WriteFile(filepath.Join(filepath.Dir(calls), "registry.json"), []byte(`{"neosmemo/memos@sha256:aa":"sha256:aa"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := f.goBack(t, "memos")
	log := clitest.ReadCalls(t, calls)
	if code != 0 {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	inOrder(t, log, "pull --quiet neosmemo/memos@sha256:aa", " stop memos\n", "tar xzf", "image tag sha256:memos neosmemo/memos:stable", "--force-recreate memos")
}

// An app with a PostgreSQL goes back with that night's dump, today's dumped and set aside first.
func TestAnAppGoesBackWithItsPostgreSQL(t *testing.T) {
	well := true
	f, calls := toGoBack(t, &well)
	out, code := f.goBack(t, "docmost")
	log := clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(out, "Docmost is back to") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	inOrder(t, log, "run --detach --name homelab-night-docmost", " stop docmost\n", "pg_dumpall", "tar xzf", "exec -i docmost-db ", "--force-recreate docmost", "pg_stat_activity")
	if sent, _ := os.ReadFile(filepath.Join(filepath.Dir(calls), "psql-stdin.sql")); !strings.Contains(string(sent), "CREATE TABLE pages") {
		t.Errorf("loaded %q", sent)
	}
	if kept, _ := filepath.Glob(filepath.Join(f.aside("docmost")[0], "docmost-db-*.sql.gz")); len(kept) != 1 {
		t.Errorf("today's database: %v", kept)
	}
}

// An app that doesn't come up well on that night's data gets today's back, data and version, and its updates go on.
func TestAnAppUnwellOnANightGetsTodayBack(t *testing.T) {
	for name, c := range map[string]struct {
		app, says string
		spoil     func(t *testing.T, well *bool)
	}{
		"its page doesn't answer":   {"memos", "its page doesn't answer", func(_ *testing.T, well *bool) { *well = false }},
		"its database isn't opened": {"docmost", "it hasn't opened its database", func(t *testing.T, _ *bool) { t.Setenv("FAKE_PG_IDLE", "1") }},
		"its database is damaged":   {"memos", "its database is damaged", func(t *testing.T, _ *bool) { t.Setenv("FAKE_SQLITE", "/data/memos_prod.db=damaged") }},
	} {
		t.Run(name, func(t *testing.T) {
			well := true
			f, calls := toGoBack(t, &well)
			c.spoil(t, &well)
			path := updates.HistoryPath(f.root)
			was := updates.History{Apps: map[string]*updates.Record{c.app: {Current: "sha256:" + c.app, Previous: "sha256:old", Updated: time.Now().Add(-time.Hour)}}}
			if err := was.Save(path); err != nil {
				t.Fatal(err)
			}
			out, code := f.goBack(t, c.app)
			log := clitest.ReadCalls(t, calls)
			if code == 0 || !strings.Contains(out, c.says) || !strings.Contains(out, "It is as it was before") {
				t.Fatalf("exit %d:\n%s\n%s", code, out, log)
			}
			inOrder(t, log, "tar xzf", "--force-recreate "+c.app, " stop "+c.app+"\n", "image tag sha256:"+c.app, "tar xzf", "--force-recreate "+c.app)
			if held := f.held(t); len(held) != 0 {
				t.Errorf("updates held: %v", held)
			}
			if r := updates.LoadHistory(path).Apps[c.app]; r == nil || r.Previous != "sha256:old" {
				t.Errorf("its record: %+v", r)
			}
			if len(f.aside(c.app)) != 1 || stopped.CutShort(f.root, c.app) || len(stopped.Load(stopped.Path(f.root))) != 0 {
				t.Errorf("set aside %v, noted %v", f.aside(c.app), stopped.Load(stopped.Path(f.root)))
			}
		})
	}
}

// Whatever fails while the data goes in, today's goes back; and where that fails too, the app stays stopped for --undo.
func TestGoingBackToANightThatFailsHalfway(t *testing.T) {
	well := true
	f, calls := toGoBack(t, &well)
	t.Setenv("FAKE_LOAD_FAILS_AT", "1")
	out, code := f.goBack(t, "memos")
	log := clitest.ReadCalls(t, calls)
	if code == 0 || !strings.Contains(out, "today's data was put back") || strings.Contains(out, "image-only") || strings.Contains(log, "image tag") || strings.LastIndex(log, " start memos\n") < strings.LastIndex(log, "tar xzf") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	if len(f.held(t)) != 0 {
		t.Error("its updates are held")
	}

	// Put back again after it didn't answer, and that load fails: the second of the run, the fourth of all.
	t.Setenv("FAKE_LOAD_FAILS_AT", "4")
	well = false
	out, code = f.goBack(t, "memos", "--keep")
	if code == 0 || !strings.Contains(out, "left stopped") || !strings.Contains(out, "homelab rollback memos --undo") || !stopped.CutShort(f.root, "memos") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	calls = clitest.FakeDocker(t, []docker.FakeContainer{{Name: "memos", Image: "neosmemo/memos:stable", ImageID: "sha256:memos", Project: "homelab_documents", Service: "memos"}})
	f.here(t, calls, "sha256:memos")
	t.Setenv("FAKE_LOAD_FAILS_AT", "")
	if out, code = f.goBack(t, "memos", "--keep"); code == 0 || !strings.Contains(out, "--undo") {
		t.Errorf("over half of each day: exit %d:\n%s", code, out)
	}
	untouched(t, clitest.ReadCalls(t, calls))
	if out, code = homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply"); code != 0 || !strings.Contains(clitest.ReadCalls(t, calls), " up --detach --no-deps memos\n") {
		t.Errorf("undo: exit %d:\n%s", code, out)
	}
}

// Every reason not to go back is found before the app is stopped.
func TestGoingBackIsRefusedBeforeTheAppIsStopped(t *testing.T) {
	for name, c := range map[string]struct {
		app, says string
		spoil     func(t *testing.T, f *fakeNights, calls string)
	}{
		"Vaultwarden":     {"vaultwarden", "by hand", nil},
		"Immich":          {"immich-server", "by hand", nil},
		"Tailscale":       {"tailscale", "off your tailnet", nil},
		"Duplicati":       {"duplicati", "it makes the backups", nil},
		"Kopia":           {"kopia", "it makes the backups", nil},
		"Gluetun":         {"gluetun", "connects through it", nil},
		"not installed":   {"sonarr", "not installed", nil},
		"from a phone":    {"memos", "only at the homelab's computer", func(t *testing.T, _ *fakeNights, _ string) { t.Setenv(cli.ActorEnv, "A phone") }},
		"no such night":   {"memos", "no backup from that night", func(_ *testing.T, f *fakeNights, _ string) { f.at["Homelab AppData"] = nightAt(29, 30) }},
		"Duplicati fails": {"memos", "busy", func(_ *testing.T, f *fakeNights, _ string) { f.fails = "busy" }},
		"not whole":       {"memos", "not everything came back", func(_ *testing.T, f *fakeNights, _ string) { f.cuts = "/source/appdata/memos/assets/a.png" }},
		"a damaged copy": {"memos", "is damaged", func(t *testing.T, _ *fakeNights, _ string) {
			t.Setenv("FAKE_SQLITE", "/night/database/copy.db=damaged")
		}},
		"no copy put": {"memos", "integrity check", func(t *testing.T, f *fakeNights, _ string) {
			f.holds["Homelab Databases"]["/staging/databases/memos/memos-20261230-033000.sqlite.gz"] = gz(t, "torn")
			t.Setenv("FAKE_BAD_COPY", "torn")
		}},
		"no version":   {"memos", "can't be downloaded", func(t *testing.T, f *fakeNights, calls string) { f.here(t, calls) }},
		"a full drive": {"memos", "not enough room", func(t *testing.T, _ *fakeNights, _ string) { t.Setenv("FAKE_DU_KB", "999999999999") }},
	} {
		t.Run(name, func(t *testing.T) {
			well := true
			f, calls := toGoBack(t, &well)
			if c.spoil != nil {
				c.spoil(t, f, calls)
			}
			out, code := f.goBack(t, c.app)
			if code == 0 || !strings.Contains(out, c.says) {
				t.Errorf("exit %d:\n%s", code, out)
			}
			untouched(t, clitest.ReadCalls(t, calls))
			if len(f.aside(c.app)) != 0 || len(f.held(t)) != 0 {
				t.Errorf("set aside %v, held %v", f.aside(c.app), f.held(t))
			}
		})
	}
}

// Without --apply it says what it would do, and brings nothing back.
func TestGoingBackToANightIsShownFirst(t *testing.T) {
	well := true
	f, calls := toGoBack(t, &well)
	out, _ := homelabCmd(t, f.root, "", "restore", "app", "memos", "--night", "2026-12-30")
	if !strings.Contains(out, "Take Memos back to Wed, Dec 30 2026, 5:30 AM") || !strings.Contains(out, "set aside") || len(f.asked) != 0 {
		t.Errorf("asked for %v:\n%s", f.asked, out)
	}
	untouched(t, clitest.ReadCalls(t, calls))
}

// The list of nights names the installed apps that can't go back by themselves, with why, and no other.
func TestTheNightsNameTheAppsThatCantGoBack(t *testing.T) {
	f, _ := newNights(t)
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "memos", Running: true, Project: "homelab_documents", Service: "memos"},
		{Name: "vaultwarden", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "docmost-db", Running: true, Project: "homelab_docmost", Service: "docmost-db"},
	})
	out, code := homelabCmd(t, f.root, "", "restore")
	_, no, ok := strings.Cut(out, "Can't go back by itself yet")
	if code != 0 || !ok || !strings.Contains(no, "Vaultwarden") || !strings.Contains(no, "by hand") || strings.Contains(no, "Memos") || strings.Contains(no, "Docmost") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// wentBack is a Memos on a newer version, taken back to the night and then given something new; calls is the log since.
func wentBack(t *testing.T, well *bool) (f *fakeNights, calls string) {
	t.Helper()
	f, _ = toGoBack(t, well)
	memos := func(image string) string {
		return clitest.FakeDocker(t, []docker.FakeContainer{{Name: "memos", Image: "neosmemo/memos:stable", ImageID: image, Running: true, Project: "homelab_documents", Service: "memos"}})
	}
	put := func(calls, name string, v any) {
		data, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(filepath.Dir(calls), name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	calls = memos("sha256:newer")
	put(calls, "imageids.json", map[string]string{"neosmemo/memos:stable": "sha256:newer", "sha256:newer": "sha256:newer", "sha256:memos": "sha256:memos"})
	put(calls, "digests.json", map[string][]string{"sha256:newer": {"neosmemo/memos@sha256:bb"}})
	if out, code := f.goBack(t, "memos"); code != 0 {
		t.Fatalf("exit %d:\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
	// The newer version is gone from here since, and only its registry has it.
	calls = memos("sha256:memos")
	put(calls, "imageids.json", map[string]string{"neosmemo/memos:stable": "sha256:memos", "sha256:memos": "sha256:memos", "neosmemo/memos@sha256:bb": "sha256:newer"})
	put(calls, "registry.json", map[string]string{"neosmemo/memos@sha256:bb": "sha256:bb"})
	return f, calls
}

// A return to the wrong night is undone: what the app held goes back in with the version it ran, fetched again, and what
// it got since is set aside in its turn.
func TestAReturnToANightIsUndone(t *testing.T) {
	for name, held := range map[string]bool{"updates on before": false, "updates held before": true} {
		t.Run(name, func(t *testing.T) {
			well := true
			f, calls := wentBack(t, &well)
			staging := filepath.Join(f.root, "recovery-staging")
			first, ok := backup.ToUndo(staging, "memos")
			if !ok || first.ImageID != "sha256:newer" || first.Digest != "neosmemo/memos@sha256:bb" || first.WentBack.Held {
				t.Fatalf("its record: %+v, %v", first, ok)
			}
			if held {
				first.WentBack.Held = true
				if err := first.Save(); err != nil {
					t.Fatal(err)
				}
			}
			out, code := homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply")
			log := clitest.ReadCalls(t, calls)
			if code != 0 || !strings.Contains(out, "Undo taking Memos back to Wed, Dec 30 2026, 5:30 AM") || !strings.Contains(out, "again. What it held until now is in") {
				t.Fatalf("exit %d:\n%s\n%s", code, out, log)
			}
			inOrder(t, log, "pull --quiet neosmemo/memos@sha256:bb", " stop memos\n", "/data/appdata/memos:/data:ro alpine:3 tar czf", "tar xzf", "image tag sha256:newer neosmemo/memos:stable", "--force-recreate memos", "/data/memos_prod.db")
			if got := slices.Contains(f.held(t), "memos"); got != held {
				t.Errorf("updates held: %v, want %v", got, held)
			}
			if r := updates.LoadHistory(updates.HistoryPath(f.root)).Apps["memos"]; r == nil || r.Current != "sha256:newer" || r.Previous != "" {
				t.Errorf("its record: %+v", r)
			}
			// Both stay, and there is nothing more to undo: not the undo either.
			if kept, _ := filepath.Glob(filepath.Join(staging, backup.RolledBackFolder, "memos", "*", "*.tar.gz")); len(kept) != 2 {
				t.Errorf("set aside: %v", kept)
			}
			if out, code = homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply"); code == 0 || !strings.Contains(out, "nothing to undo") {
				t.Errorf("once more: exit %d:\n%s", code, out)
			}
		})
	}
}

// What can't be undone is found before the app is stopped, and can still be undone after.
func TestAReturnToANightThatCantBeUndone(t *testing.T) {
	for name, c := range map[string]struct {
		says  string
		spoil func(t *testing.T, f *fakeNights, calls string)
	}{
		"from a phone": {"only at the homelab's computer", func(t *testing.T, _ *fakeNights, _ string) { t.Setenv(cli.ActorEnv, "A phone") }},
		"no version": {"isn't here", func(t *testing.T, f *fakeNights, calls string) { f.here(t, calls, "sha256:memos") }},
		"a full drive": {"not enough room", func(t *testing.T, _ *fakeNights, _ string) { t.Setenv("FAKE_DU_KB", "999999999999") }},
		"a torn copy": {"isn't whole, so nothing was changed", func(t *testing.T, f *fakeNights, _ string) {
			kept, _ := filepath.Glob(filepath.Join(f.aside("memos")[0], "*.tar.gz"))
			if err := os.WriteFile(kept[0], []byte("torn"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			well := true
			f, calls := wentBack(t, &well)
			c.spoil(t, f, calls)
			out, code := homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply")
			if code == 0 || !strings.Contains(out, c.says) {
				t.Errorf("exit %d:\n%s", code, out)
			}
			untouched(t, clitest.ReadCalls(t, calls))
			if _, ok := backup.ToUndo(filepath.Join(f.root, "recovery-staging"), "memos"); !ok || len(f.aside("memos")) != 1 {
				t.Errorf("set aside: %v, to undo: %v", f.aside("memos"), ok)
			}
		})
	}
}

// An app that isn't well on what it is given back stays on the night, still held, and can be tried again.
func TestAnUndoneReturnThatIsntWell(t *testing.T) {
	well := true
	f, calls := wentBack(t, &well)
	well = false
	out, code := homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code == 0 || !strings.Contains(out, "did not get back what was set aside") || !strings.Contains(out, "It is as it was before") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	inOrder(t, log, "image tag sha256:newer", "--force-recreate memos", "image tag sha256:memos", "tar xzf", "--force-recreate memos")
	if to, ok := backup.ToUndo(filepath.Join(f.root, "recovery-staging"), "memos"); !ok || to.ImageID != "sha256:newer" || !slices.Contains(f.held(t), "memos") {
		t.Errorf("to undo: %+v, %v; held %v", to, ok, f.held(t))
	}
}

// A return that failed and put today's back leaves nothing to undo, and neither does a plain rollback.
func TestOnlyAReturnThatWorkedIsUndone(t *testing.T) {
	well := false
	f, _ := toGoBack(t, &well)
	if out, code := f.goBack(t, "memos"); code == 0 {
		t.Fatalf("it went back:\n%s", out)
	}
	if out, code := homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply"); code == 0 || !strings.Contains(out, "nothing to undo") || len(f.aside("memos")) != 1 {
		t.Errorf("after one that failed: exit %d:\n%s", code, out)
	}
	root, _ := toRollBack(t)
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply"); code == 0 || !strings.Contains(out, "nothing to undo") {
		t.Errorf("after a plain rollback: exit %d:\n%s", code, out)
	}
}

// Cut short with the night's version under the app's name already: today's version goes back with today's data.
func TestAReturnCutShortGetsItsVersionBack(t *testing.T) {
	well := true
	f, calls := wentBack(t, &well)
	cut, _ := backup.ToUndo(filepath.Join(f.root, "recovery-staging"), "memos")
	if err := cut.Begin(); err != nil {
		t.Fatal(err)
	}
	stop := []docker.FakeContainer{{Name: "memos", Image: "neosmemo/memos:stable", ImageID: "sha256:memos", Project: "homelab_documents", Service: "memos"}}
	was := filepath.Dir(calls)
	calls = clitest.FakeDocker(t, stop)
	for _, n := range []string{"imageids.json", "registry.json"} {
		data, err := os.ReadFile(filepath.Join(was, n))
		if err == nil {
			err = os.WriteFile(filepath.Join(filepath.Dir(calls), n), data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	out, code := homelabCmd(t, f.root, "", "rollback", "memos", "--undo", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code != 0 {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	inOrder(t, log, "image tag sha256:newer neosmemo/memos:stable", "tar xzf", "up --detach --no-deps memos")
	if r := updates.LoadHistory(updates.HistoryPath(f.root)).Apps["memos"]; r == nil || r.Current != "sha256:newer" || len(f.held(t)) != 0 {
		t.Errorf("its record: %+v, held %v", r, f.held(t))
	}
	if _, ok := backup.ToUndo(filepath.Join(f.root, "recovery-staging"), "memos"); ok || stopped.CutShort(f.root, "memos") {
		t.Error("still something to undo")
	}
}
