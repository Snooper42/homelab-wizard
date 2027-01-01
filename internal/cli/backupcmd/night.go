package backupcmd

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

// The two jobs an app's night comes from.
const (
	appDataJob   = "Homelab AppData"
	stackDataJob = "Homelab Stack Data"
	databasesJob = "Homelab Databases"
)

// nightFolder is one of the app's folders in a night.
type nightFolder struct {
	here   string // on this machine
	job    string
	source string // as Duplicati sees it, ending in /
	target string // as the app sees it
	back   string // where this night's came back to
}

// night is what one app held on one night, and where it comes from.
type night struct {
	app     *catalog.App
	at      time.Time // the files' version
	folders []nightFolder
	beside  []string     // what else it writes to, which no night brings back: "library", "downloads"
	db      *catalog.App // its PostgreSQL, if it has one
	copies  time.Time    // the Databases job's version
	dump    string       // its database's copy, as Duplicati sees it; "" for none
	record  string       // the versions the apps ran, as Duplicati sees it
	dir     string       // where it is brought back to, on this machine
}

// quiet is err, unless the app holds the household's passwords: then what was
// being done alone, as an error from there may name its files.
func (n *night) quiet(err error, doing string) error {
	if err == nil || n.app.ID != "vaultwarden" || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return errors.New(doing)
}

// nightApart is how far a database's copy may be from the files it goes with.
const nightApart = 24 * time.Hour

// checkNight is homelab restore check: whether an app can go back to a night.
// It brings that night's data back into recovery-staging, holds it against
// Duplicati's own list, opens its database, and removes it all. The app and
// its data are not touched.
func (h *Cmd) checkNight(ctx context.Context, args []string) error {
	flags := cli.NewFlags("restore")
	date := flags.String("night", "", "")
	pos, err := cli.ParseFlags(flags, args)
	if err != nil {
		return err
	}
	day, derr := time.ParseInLocation("2006-01-02", *date, time.Local)
	if len(pos) != 1 || derr != nil {
		return errors.New("usage: homelab restore check <app> --night 2026-12-30 (homelab restore lists the nights)")
	}
	a, ok := h.Catalog.Get(pos[0])
	if !ok {
		return fmt.Errorf("unknown app %q", pos[0])
	}
	n := &night{app: a}
	if n.folders, n.beside, n.db, err = h.canGoBack(a); err != nil {
		return err
	}
	c, err := h.DuplicatiLogin(ctx)
	if err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	u := h.UI
	u.Title("Can " + a.Name() + " go back to " + day.Format("Mon, Jan 2 2006") + "?")
	u.Step(1, 3, "Finding that night")
	held, err := h.findNight(ctx, c, n, day)
	if err != nil {
		return err
	}
	if err := h.roomFor(held, 0); err != nil {
		return err
	}
	n.dir = h.StagingDir("night", a.ID)
	if err := h.ClearNight(ctx); err != nil { // one cut short
		return err
	}
	defer func() {
		if err := ClearRestore(n.dir); err != nil {
			u.Warn("what was brought back for the check is still in %s: %v", h.Rel(n.dir), n.quiet(err, "delete that folder"))
		}
	}()
	u.Step(2, 3, "Bringing its data back to one side")
	if err := h.fetchNight(ctx, c, n, held); err != nil {
		return err
	}
	u.Step(3, 3, "Checking it")
	if err := h.nightVersion(ctx, client, n); err != nil {
		return err
	}
	if err := h.nightDatabases(ctx, client, n); err != nil {
		return err
	}
	files := 0
	for _, e := range held {
		if !e.Dir {
			files++
		}
	}
	u.OK("%s can go back to %s: all %d files came back whole. Nothing was changed", a.Name(), nightWords(n.at), files)
	if len(n.beside) > 0 {
		u.Info("its %s would stay as now: after going back, %s knows that as it was that night, until it scans again", strings.Join(n.beside, " and "), a.Name())
	}
	return nil
}

// besideANight are the places an app may write to outside its own folders and
// still go back: the household's files, which stay as they are. By their
// setting, never by where they are, so that an app's own data kept on the same
// drive still refuses.
var besideANight = []struct{ setting, name string }{{"MEDIA_ROOT", "library"}, {"DOWNLOADS_ROOT", "downloads"}}

// canGoBack is the folders an app keeps its data in, what it writes to beside
// them, and its PostgreSQL, or why the homelab can't take it back to an
// earlier night by itself.
func (h *Cmd) canGoBack(a *catalog.App) (folders []nightFolder, beside []string, db *catalog.App, err error) {
	no := func(why string) ([]nightFolder, []string, *catalog.App, error) {
		return nil, nil, nil, &notByItself{a.Name(), why}
	}
	switch {
	case a.Native() != nil:
		return no("it doesn't run in a container")
	case a.Stack() == "immich":
		return no("bring it back by hand (docs/Disaster Recovery.md)")
	case a.Meta.Dump == "postgres":
		return no("it is another app's database, which goes back with that app")
	}
	home, _ := os.UserHomeDir()
	lookup := compose.MapLookup(h.EnvMap())
	for _, v := range a.Volumes {
		if v.ReadOnly || v.Source == "" {
			continue
		}
		at, err := v.Resolve(lookup, a.File.Dir, home)
		if err != nil {
			return nil, nil, nil, err
		}
		if !at.Bind {
			return no("it keeps data in a Docker volume")
		}
		f := nightFolder{here: at.Source, target: at.Target}
		if rel, ok := below(at.Source, appdata.Dir(h.Root)); ok {
			f.job, f.source = appDataJob, "/source/appdata/"+rel+"/"
		} else if rel, ok := below(at.Source, filepath.Join(h.Root, "appdata")); ok {
			f.job, f.source = stackDataJob, "/source/homelab-appdata/"+rel+"/"
		} else if i := slices.IndexFunc(besideANight, func(b struct{ setting, name string }) bool { return strings.HasPrefix(v.Source, "${"+b.setting) }); i >= 0 {
			if name := besideANight[i].name; !slices.Contains(beside, name) {
				beside = append(beside, name)
			}
			continue
		} else {
			return no("it also writes to " + h.Rel(at.Source) + ", which isn't in the apps' folder")
		}
		folders = append(folders, f)
	}
	if len(folders) == 0 {
		return no("it keeps no data of its own")
	}
	for _, f := range folders {
		for _, other := range h.Catalog.Apps {
			if other.ID != a.ID && h.writesTo(other, f.here, lookup, home) {
				return no(other.Name() + " writes to the same folder")
			}
		}
		// Kept with the household's secrets, not in the night's files.
		for _, root := range h.appsFolders() {
			if rel, ok := below(f.here, root.Dir); ok && hasFiles(h.StagingDir("secrets", backup.AppKeysFolder, root.Name, rel)) {
				return no("some of its files are for it alone to read")
			}
		}
	}
	for _, id := range a.DependsOn {
		d, ok := h.Catalog.Get(id)
		if !ok || d.Meta.Dump != "postgres" {
			continue
		}
		if db != nil {
			return no("it has more than one database")
		}
		db = d
		for _, other := range h.Catalog.Apps {
			if other.ID != a.ID && slices.Contains(other.DependsOn, id) {
				return no(other.Name() + " uses the same database")
			}
		}
	}
	return folders, beside, db, nil
}

// below is path relative to dir, with /, when it is inside it.
func below(path, dir string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	return filepath.ToSlash(rel), err == nil && rel != "." && insideFolder(path, dir)
}

// writesTo is whether an app writes to dir, a folder in it, or one it is in.
func (h *Cmd) writesTo(a *catalog.App, dir string, lookup compose.Lookup, home string) bool {
	return slices.ContainsFunc(a.Volumes, func(v compose.Volume) bool {
		if v.ReadOnly || v.Source == "" {
			return false
		}
		at, err := v.Resolve(lookup, a.File.Dir, home)
		return err == nil && at.Bind && (insideFolder(at.Source, dir) || insideFolder(dir, at.Source))
	})
}

// findNight finds the versions that hold n's app on day, and returns all it
// is to bring back. A database's copy is taken from the run nearest the
// files', and must be from the same night.
func (h *Cmd) findNight(ctx context.Context, c *duplicati.Client, n *night, day time.Time) ([]duplicati.Held, error) {
	if len(slices.CompactFunc(slices.Clone(n.folders), func(a, b nightFolder) bool { return a.job == b.job })) > 1 {
		return nil, fmt.Errorf("%s can't go back to a night by itself yet: its folders are in two backups", n.app.Name())
	}
	job := n.folders[0].job
	nights, err := c.Nights(ctx, job)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", job, err)
	}
	i := slices.IndexFunc(nights, func(t time.Time) bool { return t.Local().Format(time.DateOnly) == day.Format(time.DateOnly) })
	if i < 0 {
		return nil, fmt.Errorf("%s has no backup from that night (homelab restore lists them)", job)
	}
	n.at = nights[i] // newest first: that day's last
	var held []duplicati.Held
	for _, f := range n.folders {
		in, err := c.Held(ctx, job, n.at, f.source)
		if err != nil {
			return nil, n.quiet(err, "Duplicati could not list that night; its own page says why")
		}
		if len(in) == 0 {
			return nil, fmt.Errorf("that night's backup holds nothing of %s", h.Rel(f.here))
		}
		held = append(held, in...)
	}

	runs, err := c.Nights(ctx, databasesJob)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", databasesJob, err)
	}
	for _, t := range runs {
		if t.Sub(n.at).Abs() < nightApart && (n.copies.IsZero() || t.Sub(n.at).Abs() < n.copies.Sub(n.at).Abs()) {
			n.copies = t
		}
	}
	if n.copies.IsZero() {
		return nil, fmt.Errorf("%s has nothing from that night, so its version and database can't be matched to its files", databasesJob)
	}
	of := func(id, suffix string) (duplicati.Held, error) {
		in, err := c.Held(ctx, databasesJob, n.copies, "/staging/databases/"+id+"/")
		if err != nil {
			return duplicati.Held{}, err
		}
		var newest duplicati.Held
		var made time.Time
		for _, e := range in {
			stamp, ok := strings.CutPrefix(path.Base(e.Path), id+"-")
			stamp, ok2 := strings.CutSuffix(stamp, suffix)
			t, err := time.ParseInLocation(backup.CopyStamp, stamp, time.Local)
			if ok && ok2 && err == nil && !e.Dir && !e.Link && t.After(made) {
				newest, made = e, t
			}
		}
		if newest.Path == "" || made.Sub(n.at).Abs() >= nightApart {
			return newest, errors.New("none from that night")
		}
		return newest, nil
	}
	record, err := of(backup.ImagesFolder, ".json")
	if err != nil {
		return nil, fmt.Errorf("the versions the apps ran: %w", err)
	}
	n.record = record.Path
	held = append(held, record)
	id, suffix := n.app.ID, ".sqlite.gz"
	if n.db != nil {
		id, suffix = n.db.ID, ".sql.gz"
	} else if n.app.Meta.Dump == "" {
		return held, nil
	}
	dump, err := of(id, suffix)
	if err != nil {
		return nil, fmt.Errorf("the copy of its database: %w", err)
	}
	n.dump = dump.Path
	return append(held, dump), nil
}

// roomFor refuses to bring held back where it would fill the drive: twice its
// size, for a database's copy is unpacked too, more, and what a drive needs
// free.
func (h *Cmd) roomFor(held []duplicati.Held, more uint64) error {
	need := more
	for _, e := range held {
		size := uint64(max(e.Size, 0)) // #nosec G115 -- never negative
		if strings.HasSuffix(e.Path, ".gz") {
			size *= 10
		}
		need += 2 * size
	}
	for _, v := range diskspace.Check([]diskspace.Location{{Name: "homelab", Path: h.Root}}) {
		if v.Free < need+roomLeft {
			return fmt.Errorf("not enough room for it: %s free, and it needs about %s", diskspace.Size(v.Free), diskspace.Size(need+roomLeft))
		}
	}
	return nil
}

// roomLeft is what a check leaves free on the drive.
const roomLeft = 2 << 30

// fetchNight has Duplicati bring n's files, database copy, and record of
// versions back into n.dir, and checks that all held is there.
func (h *Cmd) fetchNight(ctx context.Context, c *duplicati.Client, n *night, held []duplicati.Held) error {
	env := h.EnvMap()
	jobs := map[string]bool{n.folders[0].job: true, databasesJob: true}
	for _, j := range duplicati.HomelabJobs {
		if !jobs[j.Name] {
			continue
		}
		folder := filepath.Join(h.hostPath(cmp.Or(env["BACKUP_DESTINATION"], "./backups")), j.Folder)
		if online := OnlineOnly(folder); online > restoreDownloadLimit {
			return fmt.Errorf("%s: %s of its backup is kept online only; set the cloud drive to keep %s on this computer", j.Name, diskspace.Size(uint64(online)), folder) // #nosec G115 -- a size
		}
		if err := h.hydrateBackup(ctx, folder); err != nil {
			return fmt.Errorf("%s: %w", j.Name, err)
		}
	}
	bring := func(job string, at time.Time, name string, paths ...string) (string, error) {
		dir := filepath.Join(n.dir, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		// This account's only, one made before too; n.dir stays so whatever comes back in it.
		for _, d := range []string{h.StagingDir("night"), n.dir, dir} {
			if err := onlyThisAccount(d); err != nil {
				return "", fmt.Errorf("keeping other accounts out of %s: %w", h.Rel(d), err)
			}
		}
		h.giveToPUID(h.StagingDir("night"), n.dir, dir)
		if err := c.RestoreNight(ctx, job, at, paths, "/staging/night/"+n.app.ID+"/"+name, time.Hour); err != nil {
			return "", fmt.Errorf("%s: %w", job, n.quiet(err, "Duplicati could not bring that night back; its own page says why"))
		}
		return dir, nil
	}
	for i := range n.folders {
		f := &n.folders[i]
		dir, err := bring(f.job, n.at, fmt.Sprintf("folder-%d", i+1), f.source+"*")
		if err != nil {
			return err
		}
		f.back = dir
		if err := allBack(dir, f.source, held); err != nil {
			return n.quiet(err, "not everything came back whole from that night")
		}
	}
	// One at a time: Duplicati makes no folder for a file asked for alone.
	for name, file := range map[string]string{"versions": n.record, "database": n.dump} {
		if file == "" {
			continue
		}
		dir, err := bring(databasesJob, n.copies, name, file)
		if err != nil {
			return err
		}
		if err := allBack(dir, path.Dir(file)+"/", slices.DeleteFunc(slices.Clone(held), func(e duplicati.Held) bool { return e.Path != file })); err != nil {
			return err
		}
	}
	return nil
}

// allBack checks that dir has everything held names under source, of the
// size and kind it had.
func allBack(dir, source string, held []duplicati.Held) error {
	var lacking []string
	for _, e := range held {
		rel, ok := strings.CutPrefix(e.Path, source)
		if !ok {
			continue
		}
		rel = strings.TrimSuffix(rel, "/")
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			return fmt.Errorf("that night's backup names a file outside its folder: %s", e.Path)
		}
		st, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
		whole := err == nil
		switch {
		case !whole:
		case e.Dir:
			whole = st.IsDir()
		case e.Link:
			whole = st.Mode()&fs.ModeSymlink != 0
		default:
			whole = st.Mode().IsRegular() && st.Size() == e.Size
		}
		if !whole {
			lacking = append(lacking, rel)
		}
	}
	if len(lacking) == 0 {
		return nil
	}
	more := ""
	if len(lacking) > 3 {
		more = fmt.Sprintf(" and %d more", len(lacking)-3)
		lacking = lacking[:3]
	}
	return fmt.Errorf("not everything came back whole from that night: %s%s", strings.Join(lacking, ", "), more)
}

// ran is the version the app ran that night.
func (n *night) ran() (backup.AppImage, error) {
	im, err := backup.LoadImages(filepath.Join(n.dir, "versions", path.Base(n.record)))
	if err != nil {
		return backup.AppImage{}, fmt.Errorf("the versions the apps ran that night: %w", err)
	}
	rec, ok := im.Apps[n.app.ID]
	if !ok {
		return rec, fmt.Errorf("%s was not running that night, so the version it ran isn't known", n.app.Name())
	}
	return rec, nil
}

// ownDatabase is where in f the app's own SQLite database is, which the
// night's checked copy replaces; "" when it isn't there.
func (n *night) ownDatabase(f nightFolder) string {
	file, sqlite := strings.CutPrefix(n.app.Meta.Dump, "sqlite:")
	rel, here := strings.CutPrefix(file, strings.TrimSuffix(f.target, "/")+"/")
	if !sqlite || !here || n.dump == "" {
		return ""
	}
	return rel
}

// nightVersion checks that the version the app ran that night can be had: an
// app must not start on data an older or a newer one wrote.
func (h *Cmd) nightVersion(ctx context.Context, client *docker.Client, n *night) error {
	rec, err := n.ran()
	if err != nil {
		return err
	}
	if id, err := client.ImageID(ctx, rec.ImageID); err == nil && id != "" {
		return nil
	}
	if rec.Digest == "" {
		return fmt.Errorf("the version %s ran that night was made on this computer, and is gone", n.app.Name())
	}
	if _, err := client.RegistryDigest(ctx, rec.Digest); err != nil {
		return fmt.Errorf("the version %s ran that night can't be downloaded: %w", n.app.Name(), err)
	}
	return nil
}

// nightDatabases opens every database that came back: the copy made for the
// night, and any other SQLite one among the app's files.
func (h *Cmd) nightDatabases(ctx context.Context, client *docker.Client, n *night) error {
	dump := filepath.Join(n.dir, "database", path.Base(n.dump))
	var check []string // files under n.dir
	switch {
	case n.db != nil:
		if err := h.tryPostgres(ctx, client, n, dump); err != nil {
			return fmt.Errorf("the copy of its database from that night: %w", err)
		}
	case n.dump != "":
		if err := unpack(dump, filepath.Join(n.dir, "database", "copy.db")); err != nil {
			return fmt.Errorf("the copy of its database from that night doesn't read whole: %w", err)
		}
		check = append(check, "database/copy.db")
	}
	for _, f := range n.folders {
		own := n.ownDatabase(f)
		err := filepath.WalkDir(f.back, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			rel, _ := filepath.Rel(f.back, p)
			if own != "" && filepath.ToSlash(rel) == own {
				return nil
			}
			// What Sonarr and its like log, written all the time, so often torn in a night. They run with a damaged one
			// (seen with Sonarr 4.0.20), and make it when there is none: nothing to go back to.
			if own != "" && filepath.ToSlash(rel) == path.Join(path.Dir(own), "logs.db") {
				return nil
			}
			if is, err := isSQLite(p); err != nil || !is {
				return err
			}
			rel, _ = filepath.Rel(n.dir, p)
			check = append(check, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return n.quiet(err, "what came back could not be read")
		}
	}
	if len(check) == 0 {
		return nil
	}
	if err := h.ensureSQLiteImage(ctx, client); err != nil {
		return err
	}
	for _, p := range check {
		state, err := backup.CheckSQLite(ctx, client, n.dir, "/night", "/night/"+p)
		if err != nil {
			return n.quiet(fmt.Errorf("%s could not be checked: %w", path.Base(p), err), "its database could not be checked")
		}
		if state != backup.SQLiteGood {
			return n.quiet(fmt.Errorf("a database of that night's, %s, is %s", path.Base(p), state), fmt.Sprintf("its database from that night is %s", state))
		}
	}
	return nil
}

// isSQLite is whether a file is an SQLite database, by how it begins.
func isSQLite(p string) (bool, error) {
	f, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer f.Close()
	begins := make([]byte, 16)
	if _, err := io.ReadFull(f, begins); err != nil {
		return false, nil // shorter than any
	}
	return bytes.Equal(begins, []byte("SQLite format 3\x00")), nil
}

// unpack writes gz, unpacked, to a new file.
func unpack(gz, to string) error {
	in, err := os.Open(gz)
	if err != nil {
		return err
	}
	defer in.Close()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, zr) // #nosec G110 -- our own copy, and roomFor asked for the room
	return errors.Join(err, out.Close())
}

// tryPostgres loads the night's dump into a PostgreSQL of its own: the
// version the app's runs, with no network, an empty volume, and gone
// afterwards. The app's own is only asked for its user's name.
func (h *Cmd) tryPostgres(ctx context.Context, client *docker.Client, n *night, dump string) error {
	ctr, err := h.containerOf(ctx, client, n.db)
	if err != nil {
		return fmt.Errorf("%s isn't running, so its version isn't known: start %s first", n.db.Name(), n.app.Name())
	}
	user, err := client.Exec(ctx, ctr, "printenv", "POSTGRES_USER")
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(containers, func(c docker.Container) bool { return c.Name == ctr })
	if i < 0 {
		return fmt.Errorf("%s went away", ctr)
	}
	name := nightContainer + n.app.ID
	gone := func(ctx context.Context) error { return removeNightDatabase(ctx, client, n.app.ID) }
	_ = gone(ctx) // one cut short; an error when there is none
	defer func() {
		if err := gone(context.WithoutCancel(ctx)); err != nil {
			h.UI.Warn("the database made for the check is still there: docker rm --force --volumes %s (%v)", name, err)
		}
	}()
	if _, err := client.Runner.Output(ctx, client.Bin, "run", "--detach", "--name", name, "--network", "none",
		"--env", "POSTGRES_USER="+strings.TrimSpace(string(user)), "--env", "POSTGRES_HOST_AUTH_METHOD=trust", containers[i].ImageID); err != nil {
		return err
	}
	if err := pgReady(ctx, client, name, 2*time.Minute); err != nil {
		return err
	}
	if out, err := RestoreDump(ctx, client, name, dump); err != nil {
		return fmt.Errorf("%w\n%s", err, lastLines(out, 3))
	}
	// An empty dump loads without an error too.
	out, err := client.Exec(ctx, name, "sh", "-c", tablesScript)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) == "" {
		return errors.New("it holds no tables")
	}
	return nil
}

// tablesScript prints a line for each database that has a table of its own.
const tablesScript = `for d in $(psql -U "$POSTGRES_USER" -d postgres -Atc "select datname from pg_database where not datistemplate"); do
psql -U "$POSTGRES_USER" -d "$d" -Atc "select 'tables' from pg_tables where schemaname not in ('pg_catalog','information_schema') limit 1"
done`
