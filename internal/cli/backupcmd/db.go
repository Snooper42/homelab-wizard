package backupcmd

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// DbCmd is homelab db upgrade: a PostgreSQL database to a new major
// version, the way the runbook did it by hand (dump, start the new
// version, restore, check), and back again if any step fails.
func (h *Cmd) DbCmd(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "upgrade" {
		return fmt.Errorf("usage: homelab db upgrade <database> [--to <major>]")
	}
	fs := cli.NewFlags("db upgrade")
	apply := cli.ApplyFlag(fs)
	to := fs.Int("to", 0, "")
	pos, err := cli.ParseFlags(fs, args[1:])
	if err != nil {
		return err
	}
	var can []string
	for _, a := range h.Catalog.Apps {
		if a.Meta.Version != "" {
			can = append(can, a.ID)
		}
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: homelab db upgrade <database> [--to <major>] (one of %s)", strings.Join(can, ", "))
	}
	a, ok := h.Catalog.Get(pos[0])
	if !ok || a.Meta.Version == "" {
		return fmt.Errorf("%s is not a database homelab db upgrade knows (%s)", pos[0], strings.Join(can, ", "))
	}
	if HalfDBUpgrade(h.Root) != "" {
		return h.undoOnly(ctx, *apply)
	}
	key := a.Meta.Version
	cur, err := strconv.Atoi(strings.TrimSpace(h.EnvMap()[key]))
	if err != nil {
		return fmt.Errorf("%s in .env is not a major version number", key)
	}
	if *to == 0 {
		*to = cur + 1
	}
	if *to <= cur {
		return fmt.Errorf("%s runs PostgreSQL %d; --to must be a later major version (going back is a restore: docs/Disaster Recovery.md)", a.ID, cur)
	}
	image := versionRef.ReplaceAllString(a.Image, strconv.Itoa(*to))
	vol, layout := pgVolume(a)
	if vol == "" {
		return fmt.Errorf("%s has no named volume for its data", a.ID)
	}
	volume := a.Project() + "_" + vol

	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	ctr, ok := cli.RunningContainer(report, a.ID)
	if !ok {
		return fmt.Errorf("%s is not running, so it cannot be dumped first: homelab start %s", a.ID, a.ID)
	}
	// The apps of the same project that run now: stopped while the
	// database moves, started again after.
	var others []*catalog.App
	for _, o := range h.Catalog.Apps {
		if st, _ := report.State(o.ID); o.File == a.File && o.ID != a.ID && st == detect.Running {
			others = append(others, o)
		}
	}

	u := h.UI
	u.Title(fmt.Sprintf("%s: PostgreSQL %d → %d", a.Name(), cur, *to))
	u.Info("download %s first", image)
	if len(others) > 0 {
		u.Info("stop %s, so nothing is written meanwhile", strings.Join(IDs(others), ", "))
	}
	u.Info("dump every database in %s → %s", a.ID, h.Rel(h.StagingDir("databases", a.ID)))
	u.Info("stop %s", a.ID)
	if layout == pgDataDir {
		u.Info("archive the %s volume → %s (to go back to)", volume, h.Rel(h.StagingDir("volumes", a.ID+"-before-pg"+strconv.Itoa(*to))))
	} else {
		u.Info("PostgreSQL %d gets a folder of its own in %s; %d's stays there to go back to", *to, volume, cur)
	}
	if layout == pgDataDir {
		u.Info("empty the %s volume", volume)
	}
	u.Info("start %s on PostgreSQL %d (%s=%d in .env), load the dump, and check it", a.ID, *to, key, *to)
	if len(others) > 0 {
		u.Info("start %s again", strings.Join(IDs(others), ", "))
	}
	u.Info("if a step fails, go back to PostgreSQL %d as it was", cur)
	if err := h.GoAhead(*apply, "\nUpgrade the database?"); err != nil {
		return err
	}

	if err := client.Pull(ctx, image); err != nil {
		// Already here (offline, or the registry's rate limit): use it.
		if _, ierr := client.Runner.Output(ctx, client.Bin, "image", "inspect", image); ierr != nil {
			return fmt.Errorf("downloading %s (nothing was changed): %w", image, err)
		}
		u.Warn("could not download %s again, so the copy already here is used: %v", image, err)
	}
	p := h.Project(a.File)
	profiles := a.Profiles
	for _, o := range others {
		profiles = append(profiles, o.Profiles...)
	}
	all := append([]string{a.ID}, IDs(others)...)
	// Until the volume is emptied nothing is changed: a step that fails starts
	// again what was stopped for it, the database first.
	again := func(ids []string, err error) error {
		if len(ids) == 0 {
			h.jobDone(all...)
			return fmt.Errorf("%w (nothing was changed)", err)
		}
		if serr := client.Compose(context.WithoutCancel(ctx), p, profiles, append([]string{"start"}, ids...)...); serr != nil {
			return fmt.Errorf("%w (nothing was changed); homelab start %s", err, strings.Join(ids, " "))
		}
		h.jobDone(all...)
		return fmt.Errorf("%w (nothing was changed, and they run again)", err)
	}
	// Noted first: this machine going down before the volume is touched
	// doesn't leave them off.
	if err := stopped.NoteForAJob(stopped.Path(h.Root), time.Now(), all...); err != nil {
		return fmt.Errorf("%w (nothing was changed)", err)
	}
	// The apps stop before the dump: what one wrote after it would be in the
	// old volume alone, and gone with it.
	if len(others) > 0 {
		if err := client.Compose(ctx, p, profiles, append([]string{"stop"}, IDs(others)...)...); err != nil {
			return again(IDs(others), fmt.Errorf("stopping them first: %w", err))
		}
	}
	now := time.Now()
	dump, err := backup.PostgresDump(ctx, client, ctr.Name, h.StagingDir("databases", a.ID), a.ID, now)
	if err != nil {
		return again(IDs(others), err)
	}
	u.OK("dumped to %s", h.Rel(dump))
	// And the database before its volume's archive: copied while it runs, the
	// way back could be torn.
	if err := client.Compose(ctx, p, profiles, "stop", a.ID); err != nil {
		return again(all, fmt.Errorf("stopping %s first: %w", a.ID, err))
	}
	archive := ""
	if layout == pgDataDir {
		dir := h.StagingDir("volumes", a.ID+"-before-pg"+strconv.Itoa(*to))
		if archive, _, err = backup.VolumeArchive(ctx, client, volume, dir, vol, now); err != nil {
			return again(all, err)
		}
		u.OK("archived %s to %s", volume, h.Rel(archive))
	}

	note := dbHalf{App: a.ID, From: cur, To: *to, Archive: archive, Others: IDs(others)}
	step := func() error {
		if err := note.save(h.Root); err != nil {
			return fmt.Errorf("noting that it is under way: %w", err)
		}
		// That note has them now: nothing else may start an app on a volume
		// that is empty or half loaded.
		h.jobDone(all...)
		if layout == pgDataDir {
			if err := client.RunTo(ctx, io.Discard, "-v", volume+":/v", "alpine:3", "sh", "-c", "rm -rf /v/* /v/.[!.]* /v/..?*"); err != nil {
				return fmt.Errorf("emptying %s: %w", volume, err)
			}
		}
		if err := h.SetEnv(key, strconv.Itoa(*to)); err != nil {
			return err
		}
		if err := client.Compose(ctx, p, a.Profiles, "up", "--detach", "--no-deps", a.ID); err != nil {
			return err
		}
		if err := pgReady(ctx, client, ctr.Name, 3*time.Minute); err != nil {
			return err
		}
		if out, err := RestoreDump(ctx, client, ctr.Name, dump); err != nil {
			return fmt.Errorf("loading the dump: %w\n%s", err, lastLines(out, 5))
		}
		n, err := client.Exec(ctx, ctr.Name, "sh", "-c", `psql -tA -U "$POSTGRES_USER" -d postgres -c "select count(*) from pg_database where not datistemplate and datname <> 'postgres'"`)
		if err != nil || strings.TrimSpace(string(n)) == "0" {
			return fmt.Errorf("after loading the dump the database is empty (%s)", strings.TrimSpace(string(n)))
		}
		return nil
	}
	if err := step(); err != nil {
		u.Fail("%v", err)
		ctx := context.WithoutCancel(ctx) // an interrupted upgrade too: its volume may be empty
		u.Info("going back to PostgreSQL %d", cur)
		if berr := h.pgBack(ctx, client, a, key, cur, volume, archive); berr != nil {
			return fmt.Errorf("the upgrade failed (%v), and going back failed too: %w; the dump is %s and the archive %s (docs/Disaster Recovery.md)", err, berr, h.Rel(dump), h.Rel(archive))
		}
		if ferr := forgetDBHalf(h.Root); ferr != nil {
			u.Warn("%v", ferr)
		}
		if len(others) > 0 {
			if serr := client.Compose(ctx, p, profiles, append([]string{"up", "--detach"}, IDs(others)...)...); serr != nil {
				u.Warn("%s did not start again: homelab start %s", strings.Join(IDs(others), ", "), strings.Join(IDs(others), " "))
			}
		}
		return fmt.Errorf("the upgrade failed and %s is back on PostgreSQL %d: %w", a.ID, cur, err)
	}
	if err := forgetDBHalf(h.Root); err != nil {
		return fmt.Errorf("the upgrade is done, but its note stays, and would undo it: %w (delete %s)", err, h.Rel(dbHalfPath(h.Root)))
	}
	u.OK("%s runs PostgreSQL %d with the data loaded", a.ID, *to)
	if len(others) > 0 {
		if err := client.Compose(ctx, p, profiles, append([]string{"up", "--detach"}, IDs(others)...)...); err != nil {
			return err
		}
		u.OK("started %s again", strings.Join(IDs(others), ", "))
	}
	u.Info("check the app works; the dump (%s) stays in recovery-staging until the nightly backup rotates it", h.Rel(dump))
	return nil
}

// versionRef is the version in a database image, ${KEY:-N}.
var versionRef = regexp.MustCompile(`\$\{[A-Z0-9_]+:-[^}]*\}`)

// The two places a PostgreSQL volume is mounted: the data folder itself
// (PGDATA, images up to 17 and ours with PGDATA set), or its parent, where
// 18 and later keep one folder per major version.
const (
	pgDataDir = "/var/lib/postgresql/data"
	pgParent  = "/var/lib/postgresql"
)

// pgVolume is the database's named data volume and where it is mounted.
func pgVolume(a *catalog.App) (string, string) {
	for _, v := range a.Volumes {
		if v.Source != "" && (v.Target == pgDataDir || v.Target == pgParent) && !strings.ContainsAny(v.Source, "/.~$") {
			return v.Source, v.Target
		}
	}
	return "", ""
}

func IDs(apps []*catalog.App) []string {
	var out []string
	for _, a := range apps {
		out = append(out, a.ID)
	}
	return slices.Clip(out)
}

// pgReady waits until PostgreSQL answers on TCP: during first start it
// answers only on its socket, while it initialises the cluster.
func pgReady(ctx context.Context, client *docker.Client, ctr string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		if _, err := client.Exec(ctx, ctr, "sh", "-c", `pg_isready -q -h 127.0.0.1 -U "$POSTGRES_USER"`); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("PostgreSQL did not start within %s (homelab logs %s)", limit, ctr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// RestoreDump loads a gzipped pg_dumpall into the database's container and
// checks that it loaded: psql carries on past an error and still exits 0,
// so a dump that failed halfway (a database it could not drop while an app
// held it open, tables that a newer version's migration had already
// changed) would otherwise read as loaded, leaving a database that is
// neither the dump nor today's (docs/SRE-Audit-2026-11.md, H1).
//
// The database's other sessions are ended first, so the dump's DROP
// DATABASE can go ahead; and the dump's empty search_path is relaxed, as
// Immich's own restore instructions do, or its indexes on functions it
// names without their schema fail to build. The errors every such load
// prints are allowed (restoreDumpExpected); any other fails it.
func RestoreDump(ctx context.Context, client *docker.Client, ctr, dump string) ([]byte, error) {
	f, err := os.Open(dump)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	_, _ = client.Exec(ctx, ctr, "sh", "-c", `psql -q -U "$POSTGRES_USER" -d postgres -c "select pg_terminate_backend(pid) from pg_stat_activity where pid <> pg_backend_pid() and datname is not null"`)
	in := SearchPathRelaxed(zr)
	out, err := client.ExecStdin(ctx, in, ctr, "sh", "-c", `psql -q -U "$POSTGRES_USER" -d postgres`)
	in.CloseWithError(io.ErrClosedPipe) // psql gone early: the copier stops
	if err != nil {
		return out, err
	}
	if bad := DumpErrors(out); len(bad) > 0 {
		return out, fmt.Errorf("the dump did not load cleanly: %d error(s), the first: %s", len(bad), bad[0])
	}
	return out, nil
}

// restoreDumpExpected are the errors a pg_dumpall --clean load always
// prints and which change nothing: the role psql connects as cannot drop
// itself, so it is still there when the dump creates it.
var restoreDumpExpected = []*regexp.Regexp{
	regexp.MustCompile(`current user cannot be dropped`),
	regexp.MustCompile(`role "[^"]*" already exists`),
}

// DumpErrors are psql's ERROR and FATAL lines in out, but the expected ones.
func DumpErrors(out []byte) []string {
	var bad []string
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "ERROR:") && !strings.Contains(line, "FATAL:") {
			continue
		}
		expected := false
		for _, re := range restoreDumpExpected {
			expected = expected || re.MatchString(line)
		}
		if !expected {
			bad = append(bad, strings.TrimSpace(line))
		}
	}
	return bad
}

// The line pg_dump writes at the start of each database, and what Immich's
// restore instructions put in its place (outside a transaction it keeps the
// default search_path).
var (
	SearchPathEmpty   = []byte("SELECT pg_catalog.set_config('search_path', '', false);")
	SearchPathDefault = []byte("SELECT pg_catalog.set_config('search_path', 'public, pg_catalog', true);")
)

// SearchPathRelaxed is r with each SearchPathEmpty line replaced, read a
// line at a time (a COPY line can be long), every other byte as it was.
func SearchPathRelaxed(r io.Reader) *io.PipeReader {
	pr, pw := io.Pipe()
	go func() {
		br := bufio.NewReaderSize(r, 64<<10)
		for {
			line, err := br.ReadBytes('\n')
			if body := bytes.TrimRight(line, "\r\n"); bytes.Equal(body, SearchPathEmpty) {
				line = append(append([]byte{}, SearchPathDefault...), line[len(body):]...)
			}
			if len(line) > 0 {
				if _, werr := pw.Write(line); werr != nil {
					return
				}
			}
			if err != nil {
				if err == io.EOF {
					err = nil
				}
				pw.CloseWithError(err)
				return
			}
		}
	}()
	return pr
}

// pgBack returns a database to the major version it had: the setting,
// and, when its volume was emptied, the archive made before.
func (h *Cmd) pgBack(ctx context.Context, client *docker.Client, a *catalog.App, key string, version int, volume, archive string) error {
	p := h.Project(a.File)
	// The archive replaces the volume's files: never under a database
	// that may still be running.
	if err := client.Compose(ctx, p, a.Profiles, "stop", a.ID); err != nil {
		return fmt.Errorf("could not stop %s, so %s was left as it is: %w", a.ID, volume, err)
	}
	if archive != "" {
		if err := loadVolume(ctx, client, volume, archive); err != nil {
			return fmt.Errorf("restoring %s: %w", volume, err)
		}
	}
	if err := h.SetEnv(key, strconv.Itoa(version)); err != nil {
		return err
	}
	return client.Compose(ctx, p, a.Profiles, "up", "--detach", "--no-deps", a.ID)
}

func lastLines(out []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
