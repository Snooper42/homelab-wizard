package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// docs/SRE-Audit-2026-11.md, H1: psql carries on past an error and exits 0.
// Only the errors every pg_dumpall --clean load prints are let through.
func TestDumpErrors(t *testing.T) {
	expected := "psql:<stdin>:14: ERROR:  current user cannot be dropped\npsql:<stdin>:22: ERROR:  role \"immich\" already exists\nSET\nWARNING:  SET LOCAL can only be used in transaction blocks\n"
	if bad := backupcmd.DumpErrors([]byte(expected)); len(bad) != 0 {
		t.Errorf("the expected errors failed it: %q", bad)
	}
	for _, line := range []string{
		`psql:<stdin>:40: ERROR:  database "immich" is being accessed by other users`,
		`psql:<stdin>:90: ERROR:  relation "assets" already exists`,
		`psql:<stdin>:91: ERROR:  duplicate key value violates unique constraint "assets_pkey"`,
		`psql: FATAL:  the database system is shutting down`,
	} {
		bad := backupcmd.DumpErrors([]byte(expected + line + "\n"))
		if len(bad) != 1 || bad[0] != line {
			t.Errorf("%s: %q", line, bad)
		}
	}
}

// Immich's own restore instructions relax the dump's empty search_path; every
// other byte goes through as it was, a long COPY line and a last line without
// its newline included.
func TestSearchPathRelaxed(t *testing.T) {
	long := strings.Repeat("x", 200<<10)
	in := "-- dump\n" + string(backupcmd.SearchPathEmpty) + "\n" + long + "\nSELECT 1;\r\n" + string(backupcmd.SearchPathEmpty) + "\r\nlast"
	want := "-- dump\n" + string(backupcmd.SearchPathDefault) + "\n" + long + "\nSELECT 1;\r\n" + string(backupcmd.SearchPathDefault) + "\r\nlast"
	got, err := io.ReadAll(backupcmd.SearchPathRelaxed(strings.NewReader(in)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got %d bytes, want %d (the lines differ)", len(got), len(want))
	}
	// A reader that fails part way fails the load, not a short dump read as whole.
	_, err = io.ReadAll(backupcmd.SearchPathRelaxed(io.MultiReader(strings.NewReader("SELECT 1;\n"), errReader{})))
	if err == nil {
		t.Error("a broken dump read as whole")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func gzipped(t *testing.T, path, text string) {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write([]byte(text))
	_ = zw.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A dump that does not load cleanly is an error, not "loaded"; the database's
// other sessions are ended before it, and what psql gets has the relaxed
// search_path.
func TestRestoreDumpChecksThatItLoaded(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	calls := clitest.FakeDocker(t, nil)
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	dump := filepath.Join(t.TempDir(), "immich-database-20261127-010000.sql.gz")
	gzipped(t, dump, string(backupcmd.SearchPathEmpty)+"\nCREATE TABLE assets (id int);\n-- PostgreSQL database cluster dump complete\n")

	t.Setenv("FAKE_PSQL_OUT", `psql:<stdin>:3: ERROR:  current user cannot be dropped\npsql:<stdin>:5: ERROR:  role "postgres" already exists\n`)
	if out, err := backupcmd.RestoreDump(context.Background(), client, "immich_postgres", dump); err != nil {
		t.Fatalf("a clean load failed: %v\n%s", err, out)
	}
	log := clitest.ReadCalls(t, calls)
	end, load := strings.Index(log, "pg_terminate_backend"), strings.Index(log, "exec -i immich_postgres")
	if end < 0 || load < end {
		t.Fatalf("the other sessions are ended before the load:\n%s", log)
	}
	sent, _ := os.ReadFile(filepath.Join(filepath.Dir(calls), "psql-stdin.sql"))
	if !bytes.Contains(sent, backupcmd.SearchPathDefault) || bytes.Contains(sent, backupcmd.SearchPathEmpty) || !bytes.Contains(sent, []byte("CREATE TABLE assets")) {
		t.Errorf("psql was sent:\n%s", sent)
	}

	// A newer version's migration had already made the table: the load
	// half failed, and says so.
	t.Setenv("FAKE_PSQL_OUT", `psql:<stdin>:3: ERROR:  current user cannot be dropped\npsql:<stdin>:9: ERROR:  relation "assets" already exists\n`)
	_, err = backupcmd.RestoreDump(context.Background(), client, "immich_postgres", dump)
	if err == nil || !strings.Contains(err.Error(), `relation "assets" already exists`) {
		t.Fatalf("a half-loaded dump read as loaded: %v", err)
	}
}

// docs/SRE-Audit-2026-11.md, H2: a rollback whose data went back only in part
// leaves the app stopped, on neither image, and says where today's data is,
// rather than starting the older image on a mix of both days.
func TestARollbackThatPutsBackOnlyPartLeavesTheAppStopped(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755)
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
	calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:new")})
	t.Setenv("FAKE_LOAD_FAILS", "1")

	out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code == 0 || !strings.Contains(out, "left stopped") || !strings.Contains(out, "recovery-staging/rolled-back/ntfy") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if strings.Contains(log, "up --detach --no-deps --force-recreate ntfy") {
		t.Fatalf("started on half put-back data:\n%s", log)
	}
	// Nor by the awake job, which starts what a job left stopped, nor by up at
	// login, which starts all that isn't noted as stopped.
	if r := stopped.Load(stopped.Path(root)); len(r) != 1 || r["ntfy"].Why != stopped.HalfPutBack || len(r.Due(time.Now().AddDate(1, 0, 0))) != 0 {
		t.Fatalf("to be started on half put-back data: %+v", r)
	}
	if dirs, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "rolled-back", "ntfy", "*", "*.tar.gz")); len(dirs) != 2 {
		t.Errorf("today's data set aside before anything was put back: %v", dirs)
	}
	// Not recorded as rolled back: it can be tried again.
	if r := updates.LoadHistory(path).Apps["ntfy"]; r == nil || !r.RolledBack.IsZero() || r.Previous != "sha256:old" {
		t.Errorf("recorded as rolled back: %+v", r)
	}

	// Its earlier image is still kept, so a second try finds it, once the data loads.
	if strings.Contains(log, "image rm") || strings.Contains(log, "image tag") {
		t.Errorf("its images were changed with its data half put back:\n%s", log)
	}
	calls = clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:new")})
	t.Setenv("FAKE_LOAD_FAILS", "")
	out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
	log = clitest.ReadCalls(t, calls)
	load, tag, up := strings.LastIndex(log, "tar xzf"), strings.Index(log, "image tag "+updates.RollbackRef("ntfy")), strings.Index(log, "--force-recreate ntfy")
	if code != 0 || load < 0 || tag < load || up < tag {
		t.Fatalf("a second try: exit %d\n%s\n%s", code, out, log)
	}
	if dirs, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "rolled-back", "ntfy", "*")); len(dirs) != 2 {
		t.Errorf("what each try set aside: %v", dirs)
	}
	t.Setenv("FAKE_LOAD_FAILS", "1")

	// --data, after a rollback that kept today's data, does the same.
	hist = updates.LoadHistory(path)
	hist.Apps["ntfy"] = &updates.Record{Ref: "binwiederhier/ntfy:latest", Current: "sha256:old", RolledBack: time.Now(), Updated: time.Now().Add(-time.Hour)}
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	calls = clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--data", "--apply")
	if code == 0 || !strings.Contains(out, "left stopped") || strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-deps ntfy") {
		t.Fatalf("--data: exit %d\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
}

// docs/SRE-Audit-2026-11.md, H3: the copy kept before an update holds only a
// dump made for that update. An older one, left from a night when the
// database ran, would take the database back to that night on a rollback.
func TestAStaleDumpIsNotKeptAsTheOneBeforeAnUpdate(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	clitest.FakeDocker(t, nil)
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a, ok := h.Catalog.Get("paperless")
	if !ok {
		t.Fatal("no paperless in the catalog")
	}
	old := filepath.Join(root, "recovery-staging", "databases", "paperless-db", "paperless-db-20261120-010000.sql.gz")
	gzipped(t, old, "-- PostgreSQL database cluster dump complete\n")
	week := time.Now().Add(-7 * 24 * time.Hour)
	if err := os.Chtimes(old, week, week); err != nil {
		t.Fatal(err)
	}
	ctr := docker.Container{Name: "paperless", ImageID: "sha256:old"}

	// An update that made no dump of it (its database was stopped).
	h.DumpsSince = time.Now().Add(-time.Second)
	cp, err := h.BackupCmd().CopyBeforeUpdate(context.Background(), client, a, ctr)
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.Dumps) != 0 {
		t.Fatalf("last week's dump kept as the one before this update: %+v", cp.Dumps)
	}
	if said := h.BackupCmd().CopySaid(cp); !strings.Contains(said, "paperless-db's dump") || !strings.Contains(said, "leaves its database as it is") {
		t.Errorf("not said: %s", said)
	}

	// A command that made no dump at all keeps none either.
	h.DumpsSince = time.Time{}
	if cp, err = h.BackupCmd().CopyBeforeUpdate(context.Background(), client, a, ctr); err != nil || len(cp.Dumps) != 0 {
		t.Fatalf("no dump made, one kept: %+v %v", cp.Dumps, err)
	}

	// The dump made for this update is kept.
	h.DumpsSince = time.Now().Add(-time.Second)
	fresh := filepath.Join(root, "recovery-staging", "databases", "paperless-db", "paperless-db-"+time.Now().Format("20060102-150405")+".sql.gz")
	gzipped(t, fresh, "-- PostgreSQL database cluster dump complete\n")
	if cp, err = h.BackupCmd().CopyBeforeUpdate(context.Background(), client, a, ctr); err != nil || len(cp.Dumps) != 1 || cp.Dumps[0].App != "paperless-db" {
		t.Fatalf("today's dump not kept: %+v %v", cp.Dumps, err)
	}
}

// docs/SRE-Audit-2026-11.md, H5 and H6: the nightly backup fails, and so
// alerts, when Duplicati would back up into a folder that isn't there, or back
// up an unplugged drive's empty folder as every photo deleted.
func TestBackupFailsWhenDuplicatiWouldBackUpNothing(t *testing.T) {
	dest, photos := t.TempDir(), t.TempDir()
	root, _ := clitest.RepoCopy(t, "BACKUP_DESTINATION="+filepath.Join(dest, "unplugged"), "IMMICH_UPLOAD_LOCATION="+photos)
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "duplicati", Image: "lscr.io/linuxserver/duplicati:latest", Running: true, Project: "homelab_system", Service: "duplicati"},
	})
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code == 0 || !strings.Contains(out, "unplugged is not there") {
		t.Fatalf("a missing backup folder: exit %d\n%s", code, out)
	}

	// The folder there, the photos backed up before, and their drive gone.
	env := filepath.Join(root, ".env")
	data, _ := os.ReadFile(env)
	_ = os.WriteFile(env, []byte(strings.Replace(string(data), filepath.Join(dest, "unplugged"), dest, 1)), 0o600)
	_ = os.MkdirAll(filepath.Join(dest, "photos"), 0o755)
	_ = os.WriteFile(filepath.Join(dest, "photos", "duplicati-20261126T010000Z.dlist.zip.aes"), []byte("x"), 0o644)
	out, code = homelabCmd(t, root, "", "backup", "--apply")
	if code == 0 || !strings.Contains(out, "Homelab Photos: "+photos+" is empty or missing") {
		t.Fatalf("an empty photos folder: exit %d\n%s", code, out)
	}

	// The photos back: the night is fine.
	_ = os.WriteFile(filepath.Join(photos, "IMG_1.HEIC"), []byte("x"), 0o644)
	if out, code := homelabCmd(t, root, "", "backup", "--apply"); code != 0 {
		t.Fatalf("all there: exit %d\n%s", code, out)
	}
}

// Phase 3, flow 3: an update stops the app for its copy; when its new image
// then can't start, it goes back on the image it ran, with that copy, rather
// than staying stopped with no earlier image any rollback knew of.
func TestAnUpdateWhoseNewImageCannotStartGoesBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	t.Setenv("FAKE_IMAGE_ID", "sha256:new")
	t.Setenv("FAKE_UP_FAILS", "ntfy")
	out, code := homelabCmd(t, root, "", "update", "ntfy")
	log := clitest.ReadCalls(t, calls)
	if code == 0 {
		t.Fatalf("a failed update reads as done:\n%s", out)
	}
	if !strings.Contains(out, "runs the one from before again") {
		t.Fatalf("not put back:\n%s\n%s", out, log)
	}
	stop, failedUp, back := strings.Index(log, "stop ntfy"), strings.Index(log, "up --detach ntfy"), strings.LastIndex(log, "up --detach --no-deps --force-recreate ntfy")
	tag := strings.Index(log, "tag sha256:old "+updates.RollbackRef("ntfy"))
	if stop < 0 || failedUp < stop || tag < failedUp || back < tag {
		t.Fatalf("stopped, its new image refused, the old one tagged, then started on it:\n%s", log)
	}
	r := updates.LoadHistory(updates.HistoryPath(root)).Apps["ntfy"]
	if r == nil || r.Current != "sha256:old" || r.RolledBack.IsZero() {
		t.Errorf("history: %+v", r)
	}
	if held := envMapOf(t, root)[updates.HeldKey]; !strings.Contains(held, "ntfy") {
		t.Errorf("its updates are not held (%q), so tonight would try again", held)
	}
}

// Phase 4: a disk filling fast enough to be full within two weeks fails its
// watchdog check, in plain words, weeks before it is Low; a disk already Low
// is not alerted twice, and a steady one passes.
func TestRunwayChecks(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)
	const gb = 1 << 30
	var filling, steady []diskspace.Sample
	for i := 0; i < 10; i++ {
		day := now.AddDate(0, 0, i-9).Format(time.DateOnly)
		filling = append(filling, diskspace.Sample{Day: day, Free: uint64(57-5*i) * gb, Total: 1000 * gb})
		steady = append(steady, diskspace.Sample{Day: day, Free: 500 * gb, Total: 1000 * gb})
	}
	hist := diskspace.History{"homelab folder": filling, "media": steady, "photos": filling}
	vols := []diskspace.Volume{
		{Names: []string{"homelab folder", "backups"}, Free: 12 * gb, Total: 100 * gb}, // above its 10 GB threshold
		{Names: []string{"media"}, Free: 500 * gb, Total: 1000 * gb},
		{Names: []string{"photos"}, Free: 5 * gb, Total: 1000 * gb}, // Low already
	}
	rs := jobscmd.RunwayChecks(hist, vols, "this Mac", now)
	if len(rs) != 3 {
		t.Fatalf("%+v", rs)
	}
	if rs[0].Err == nil || !strings.Contains(rs[0].Err.Error(), "homelab folder, backups is filling by about 5.4 GB a day") {
		t.Errorf("filling: %v", rs[0].Err)
	}
	if rs[1].Err != nil || rs[2].Err != nil {
		t.Errorf("steady %v, already low %v", rs[1].Err, rs[2].Err)
	}
}

// Phase 4: homelab apps marks each app gold or experimental, --gold lists
// only the household's core apps, and --json says each one's tier; no app
// is removed for it.
func TestAppsSaysEachTier(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "apps", "--gold")
	if code != 0 || !strings.Contains(out, "vaultwarden") || !strings.Contains(out, "immich-server") || strings.Contains(out, "frigate") || strings.Contains(out, "Finance") {
		t.Fatalf("--gold: exit %d\n%s", code, out)
	}
	all, code := homelabCmd(t, root, "", "apps")
	if code != 0 || !strings.Contains(all, "frigate") || !strings.Contains(all, "experimental") {
		t.Fatalf("all: exit %d\n%s", code, all)
	}
	if out, code := homelabCmd(t, root, "", "apps", "--gold", "--category", "finance"); code == 0 || !strings.Contains(out, "no Gold Tier apps") {
		t.Errorf("an empty tier: exit %d\n%s", code, out)
	}
	js, code := homelabCmd(t, root, "", "--json", "apps")
	if code != 0 || !strings.Contains(js, `"id":"vaultwarden"`) || !strings.Contains(js, `"tier":"gold"`) || !strings.Contains(js, `"tier":"experimental"`) {
		t.Fatalf("--json: exit %d\n%.400s", code, js)
	}
}

// Today's database can't be dumped (it isn't running): that is found before anything changes, folders or not, so the app
// starts again on the version and data it has. Found only after the folders were put back, it left the app stopped on a
// mix of both days; and with no folders, it ran the older version on data the newer one may have converted.
func TestRollbackWhoseDatabaseIsDownChangesNothing(t *testing.T) {
	for _, folders := range []bool{true, false} {
		root, _ := clitest.RepoCopy(t)
		data := filepath.Join(root, "data", "appdata", "paperless")
		if err := os.MkdirAll(data, 0o755); err != nil {
			t.Fatal(err)
		}
		cp := backup.NewCopy(filepath.Join(root, "recovery-staging"), "paperless", "sha256:old", time.Now().Add(-time.Hour))
		if err := os.MkdirAll(cp.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		cp.Dumps = []backup.CopiedDump{{App: "paperless-db", File: "paperless-db-before.sql.gz"}}
		files := []string{"paperless-db-before.sql.gz"}
		if folders {
			cp.Mounts = []backup.CopiedMount{{Kind: "folder", Source: data, Target: "/usr/src/paperless/data", Archive: "1-paperless.tar.gz"}}
			files = append(files, "1-paperless.tar.gz")
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(cp.Dir, f), []byte("before"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := cp.Save(); err != nil {
			t.Fatal(err)
		}
		hist := updates.LoadHistory(updates.HistoryPath(root))
		hist.Apps["paperless"] = &updates.Record{Ref: "ghcr.io/paperless-ngx/paperless-ngx:latest", Current: "sha256:new", Previous: "sha256:old", Updated: time.Now().Add(-time.Hour)}
		if err := hist.Save(updates.HistoryPath(root)); err != nil {
			t.Fatal(err)
		}
		calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:new", Running: true, Project: "homelab_paperless", Service: "paperless"}})

		out, code := homelabCmd(t, root, "", "rollback", "paperless", "--apply")
		log := clitest.ReadCalls(t, calls)
		if code == 0 {
			t.Fatalf("folders %v: a rollback without its database came back as done:\n%s", folders, out)
		}
		if strings.Contains(log, "psql") {
			t.Errorf("folders %v: the earlier dump was loaded with today's not kept:\n%s", folders, log)
		}
		if strings.Contains(log, "tar xzf") {
			t.Errorf("folders %v: folders were put back without their database:\n%s", folders, log)
		}
		if strings.Contains(log, " tag ") || strings.Contains(log, "--force-recreate") {
			t.Errorf("folders %v: its image was changed:\n%s", folders, log)
		}
		if stop, start := strings.Index(log, " stop paperless\n"), strings.LastIndex(log, " start paperless\n"); stop < 0 || start < stop {
			t.Errorf("folders %v: not started again:\n%s", folders, log)
		}
		if !strings.Contains(out, "so nothing was changed") || !strings.Contains(out, "--image-only") || strings.Contains(out, "is left stopped") {
			t.Errorf("folders %v: said:\n%s", folders, out)
		}
		if held := stopped.Load(stopped.Path(root)); len(held) != 0 {
			t.Errorf("folders %v: still noted as stopped: %v", folders, held)
		}
		if dirs, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "rolled-back", "paperless", "*")); len(dirs) != 0 {
			t.Errorf("folders %v: a copy of what is still there was left: %v", folders, dirs)
		}
		if r := updates.LoadHistory(updates.HistoryPath(root)).Apps["paperless"]; r == nil || !r.RolledBack.IsZero() || r.Previous != "sha256:old" || r.Current != "sha256:new" {
			t.Errorf("folders %v: recorded %+v", folders, r)
		}
	}
}

// With its database running, all of today's data is set aside, the database's too, before the first folder is put back.
func TestRollbackSetsTodaysDatabaseAsideFirst(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	data := filepath.Join(root, "data", "appdata", "paperless")
	cp := backup.NewCopy(filepath.Join(root, "recovery-staging"), "paperless", "sha256:old", time.Now().Add(-time.Hour))
	for _, d := range []string{data, cp.Dir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cp.Mounts = []backup.CopiedMount{{Kind: "folder", Source: data, Target: "/usr/src/paperless/data", Archive: "1-paperless.tar.gz"}}
	cp.Dumps = []backup.CopiedDump{{App: "paperless-db", File: "paperless-db-before.sql.gz"}}
	var dump bytes.Buffer
	zw := gzip.NewWriter(&dump)
	_, _ = zw.Write([]byte("CREATE TABLE before_the_update ();\n"))
	_ = zw.Close()
	for _, f := range []string{"1-paperless.tar.gz", "paperless-db-before.sql.gz"} {
		if err := os.WriteFile(filepath.Join(cp.Dir, f), dump.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cp.Save(); err != nil {
		t.Fatal(err)
	}
	hist := updates.LoadHistory(updates.HistoryPath(root))
	hist.Apps["paperless"] = &updates.Record{Ref: "ghcr.io/paperless-ngx/paperless-ngx:latest", Current: "sha256:new", Previous: "sha256:old", Updated: time.Now().Add(-time.Hour)}
	if err := hist.Save(updates.HistoryPath(root)); err != nil {
		t.Fatal(err)
	}
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:new", Running: true, Project: "homelab_paperless", Service: "paperless"},
		{Name: "paperless-db", Image: "docker.io/library/postgres:18", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
	})
	if out, code := homelabCmd(t, root, "", "rollback", "paperless", "--apply"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log, from := clitest.ReadCalls(t, calls), 0
	for _, want := range []string{" stop paperless\n", "tar czf", "pg_dumpall", "tar xzf", "pg_terminate_backend", "--force-recreate paperless"} {
		i := strings.Index(log[from:], want)
		if i < 0 {
			t.Fatalf("no %q, or out of order, in:\n%s", want, log)
		}
		from += i + len(want)
	}
	if aside, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "rolled-back", "paperless", "*", "paperless-db-*.sql.gz")); len(aside) != 1 {
		t.Errorf("today's database set aside: %v", aside)
	}
}
