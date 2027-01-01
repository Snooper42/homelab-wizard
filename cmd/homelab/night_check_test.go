package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// fakeNights is a Duplicati with a night of Memos and Docmost in it.
type fakeNights struct {
	root  string
	at    map[string]string            // each job's one version
	holds map[string]map[string]string // each job's files, a link as "->…"
	loses string                       // a file its restore leaves out, saying it completed
	cuts  string                       // one it writes short
	fails string                       // what its restore fails with
	asked []string
	open  []string // folders others could read while a night was coming back
}

var nightJobs = []string{"Homelab AppData", "Homelab Stack Data", "Homelab Databases"}

func gz(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// nightAt is that minute past 5 AM here, as Duplicati gives it. The zone is the machine's own: changing time.Local races
// with the servers of tests before this one.
func nightAt(day, minute int) string {
	return time.Date(2026, 12, day, 5, minute, 0, 0, time.Local).UTC().Format("2006-01-02T15:04:05-07:00")
}

func newNights(t *testing.T) (*fakeNights, string) {
	t.Helper()
	f := &fakeNights{
		at: map[string]string{"Homelab AppData": nightAt(30, 30), "Homelab Stack Data": nightAt(30, 30), "Homelab Databases": nightAt(30, 0)},
		holds: map[string]map[string]string{
			"Homelab AppData": {
				"/source/appdata/memos/memos_prod.db":  "SQLite format 3\x00torn",
				"/source/appdata/memos/assets/a.png":   "picture",
				"/source/appdata/memos/assets/latest":  "->a.png",
				"/source/appdata/memos/more/search.db": "SQLite format 3\x00its own",
				"/source/appdata/mealie/mealie.db":     "another app's",

				"/source/appdata/sonarr/sonarr.db":  "SQLite format 3\x00torn",
				"/source/appdata/sonarr/logs.db":    "SQLite format 3\x00torn too",
				"/source/appdata/sonarr/config.xml": "<Config/>",

				"/source/appdata/vaultwarden/db.sqlite3":               "SQLite format 3\x00torn",
				"/source/appdata/vaultwarden/rsa_key.pem":              "key",
				"/source/appdata/vaultwarden/attachments/c1/passport1": "sealed",
				"/source/appdata/vaultwarden/more.db":                  "SQLite format 3\x00its own",
			},
			"Homelab Stack Data": {"/source/homelab-appdata/docmost/files/one.pdf": "page"},
			"Homelab Databases": {
				"/staging/databases/memos/memos-20261229-033000.sqlite.gz":             gz(t, "SQLite format 3\x00older"),
				"/staging/databases/memos/memos-20261230-033000.sqlite.gz":             gz(t, "SQLite format 3\x00that night's"),
				"/staging/databases/sonarr/sonarr-20261230-033000.sqlite.gz":           gz(t, "SQLite format 3\x00that night's"),
				"/staging/databases/vaultwarden/vaultwarden-20261230-033000.sqlite.gz": gz(t, "SQLite format 3\x00that night's"),

				"/staging/databases/docmost-db/docmost-db-20261230-033000.sql.gz": gz(t, "CREATE TABLE pages();\n"),
				"/staging/databases/images/images-20261230-033000.json":           `{"apps":{"memos":{"ref":"neosmemo/memos:stable","imageId":"sha256:memos","digest":"neosmemo/memos@sha256:aa"},"docmost":{"ref":"docmost/docmost:latest","imageId":"sha256:docmost"},"sonarr":{"ref":"lscr.io/linuxserver/sonarr:latest","imageId":"sha256:sonarr"},"vaultwarden":{"ref":"vaultwarden/server:latest","imageId":"sha256:vw"}}}`,
			},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(f.answer))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	f.root, _ = clitest.RepoCopy(t, "DUPLICATI_PASSWORD=pw", "DUPLICATI_PORT="+port)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "memos", Image: "neosmemo/memos:stable", ImageID: "sha256:memos", Running: true, Project: "homelab_documents", Service: "memos"},
		{Name: "docmost", Image: "docmost/docmost:latest", ImageID: "sha256:docmost", Running: true, Project: "homelab_docmost", Service: "docmost"},
		{Name: "docmost-db", Image: "postgres:17", ImageID: "sha256:pg", Running: true, Project: "homelab_docmost", Service: "docmost-db"},
	})
	f.here(t, calls, "sha256:memos", "sha256:docmost", "sha256:vw", "sha256:sonarr")
	return f, calls
}

// here says which images are on this machine.
func (f *fakeNights) here(t *testing.T, calls string, ids ...string) {
	t.Helper()
	by := map[string]string{}
	for _, id := range ids {
		by[id] = id
	}
	data, _ := json.Marshal(by)
	if err := os.WriteFile(filepath.Join(filepath.Dir(calls), "imageids.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeNights) answer(w http.ResponseWriter, r *http.Request) {
	give := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	job := func(id string) string {
		if i := strings.Index("123", id); id != "" && i >= 0 {
			return nightJobs[i]
		}
		return ""
	}
	parts := strings.Split(r.URL.Path, "/")
	switch {
	case r.URL.Path == "/api/v1/auth/login":
		give(map[string]string{"AccessToken": "tok"})
	case r.URL.Path == "/api/v1/backups":
		var all []any
		for i, n := range nightJobs {
			all = append(all, map[string]any{"Backup": map[string]any{"ID": string(rune('1' + i)), "Name": n, "Metadata": map[string]string{}}})
		}
		give(all)
	case strings.HasSuffix(r.URL.Path, "/filesets"):
		give([]map[string]string{{"Time": f.at[job(parts[4])]}})
	case r.URL.Path == "/api/v2/backup/list-folder":
		var in struct {
			BackupId, Time string
			Paths          []string
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		n := job(in.BackupId)
		if in.Time != f.at[n] {
			give(map[string]any{"Success": false, "Error": "No filesets found"})
			return
		}
		data, seen := []any{}, map[string]bool{}
		for p, holds := range f.holds[n] {
			rest, ok := strings.CutPrefix(p, in.Paths[0])
			if !ok {
				continue
			}
			if dir, _, more := strings.Cut(rest, "/"); more {
				if !seen[dir] {
					data = append(data, map[string]any{"Path": in.Paths[0] + dir + "/", "Size": -1, "IsDirectory": true})
				}
				seen[dir] = true
				continue
			}
			link, size := strings.HasPrefix(holds, "->"), len(holds)
			if link {
				size = -1
			}
			data = append(data, map[string]any{"Path": p, "Size": size, "IsSymlink": link})
		}
		give(map[string]any{"Success": true, "PageInfo": map[string]int{"Pages": 1}, "Data": data})
	case strings.HasSuffix(r.URL.Path, "/restore"):
		var in struct {
			Paths        []string
			Time         string
			Permissions  bool
			Restore_path string
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		n := job(parts[4])
		f.asked = append(f.asked, in.Paths...)
		if f.fails != "" {
			w.WriteHeader(http.StatusInternalServerError)
			give(map[string]string{"Error": f.fails})
			return
		}
		if in.Time != f.at[n] || !in.Permissions {
			http.Error(w, `{"Error":"asked wrongly"}`, http.StatusBadRequest)
			return
		}
		to := filepath.Join(f.root, "recovery-staging", filepath.FromSlash(strings.TrimPrefix(in.Restore_path, "/staging/")))
		for p, holds := range f.holds[n] {
			rel, ok := strings.CutPrefix(p, strings.TrimSuffix(in.Paths[0], "*"))
			if p == in.Paths[0] {
				rel = path.Base(p)
			}
			if !ok || p == f.loses {
				continue
			}
			if p == f.cuts {
				holds = holds[:1]
			}
			at := filepath.Join(to, filepath.FromSlash(rel))
			_ = os.MkdirAll(filepath.Dir(at), 0o755)
			if link, ok := strings.CutPrefix(holds, "->"); ok {
				_ = os.Symlink(link, at)
				continue
			}
			_ = os.WriteFile(at, []byte(holds), 0o600)
		}
		for d := filepath.Dir(to); filepath.Base(d) != "recovery-staging"; d = filepath.Dir(d) {
			// Windows has no modes: TestOnlyThisAccountOpensWhatComesBack reads who may open it there.
			if st, err := os.Stat(d); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
				f.open = append(f.open, d)
			}
		}
		give(map[string]any{"Status": "OK", "ID": 9})
	case r.URL.Path == "/api/v1/task/9":
		give(map[string]any{"Status": "Completed"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeNights) check(t *testing.T, app string) (string, int) {
	t.Helper()
	out, code := homelabCmd(t, f.root, "", "restore", "check", app, "--night", "2026-12-30")
	if left, _ := filepath.Glob(filepath.Join(f.root, "recovery-staging", "night", "*")); len(left) > 0 {
		t.Errorf("left behind: %q\n%s", left, out)
	}
	return out, code
}

// An app's night is brought back to one side, whole, with that night's copy of its database opened; the app itself is
// never stopped, and nothing stays.
func TestANightIsCheckedToOneSide(t *testing.T) {
	f, calls := newNights(t)
	out, code := f.check(t, "memos")
	if code != 0 || !strings.Contains(out, "Memos can go back to Wed, Dec 30 2026, 5:30 AM") || !strings.Contains(out, "Nothing was changed") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	want := []string{"/source/appdata/memos/*", "/staging/databases/images/images-20261230-033000.json", "/staging/databases/memos/memos-20261230-033000.sqlite.gz"}
	slices.Sort(f.asked)
	if !slices.Equal(f.asked, want) {
		t.Errorf("asked for %q, want %q", f.asked, want)
	}
	log := clitest.ReadCalls(t, calls)
	for _, w := range []string{"/night/database/copy.db", "/night/folder-1/more/search.db"} {
		if !strings.Contains(log, w) {
			t.Errorf("%s was not opened:\n%s", w, log)
		}
	}
	if strings.Contains(log, "/night/folder-1/memos_prod.db") {
		t.Error("the file copied while the app wrote was judged, though the night's copy takes its place")
	}

	f.asked = nil
	if out, code = f.check(t, "docmost"); code != 0 || !strings.Contains(out, "Docmost can go back to") {
		t.Fatalf("docmost: exit %d:\n%s", code, out)
	}
	log = clitest.ReadCalls(t, calls)
	run, gone := strings.Index(log, "run --detach --name homelab-night-docmost --network none"), strings.LastIndex(log, "rm --force --volumes homelab-night-docmost")
	if run < 0 || gone < run {
		t.Errorf("its own PostgreSQL, with no network, made and removed:\n%s", log)
	}
	if sent, _ := os.ReadFile(filepath.Join(filepath.Dir(calls), "psql-stdin.sql")); !strings.Contains(string(sent), "CREATE TABLE pages") {
		t.Errorf("loaded %q", sent)
	}
	for _, l := range strings.Split(log, "\n") {
		if strings.HasPrefix(l, "compose") && (strings.Contains(l, " stop") || strings.Contains(l, " up") || strings.Contains(l, " start")) || strings.Contains(l, "exec -i docmost-db ") {
			t.Errorf("the app itself was touched: %s", l)
		}
	}
}

// An app that also writes to the library and the downloads goes back by its own data alone, and the answer says what it
// won't know. What it logs, in a database of its own, is no reason to refuse.
func TestAnAppOfTheLibraryIsCheckedWithoutTheLibrary(t *testing.T) {
	f, calls := newNights(t)
	t.Setenv("FAKE_SQLITE", "/night/folder-1/logs.db=damaged")

	// Nothing there may be written, moved, or handed to a container: the same
	// names, sizes and times after.
	env, err := envfile.Load(filepath.Join(f.root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	media := env.Map()["MEDIA_ROOT"]
	film := filepath.Join(media, "tv", "Some Show", "one.mkv")
	if err := os.MkdirAll(filepath.Dir(film), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(film, []byte("an episode"), 0o600); err != nil {
		t.Fatal(err)
	}
	library := func() (seen []string) {
		err := filepath.WalkDir(media, func(p string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			st, err := os.Lstat(p)
			if err != nil {
				return err
			}
			is := fmt.Sprint(p, " ", st.Mode())
			if !st.IsDir() { // Windows writes a folder's own time late; what is made or removed in it shows by name
				is += fmt.Sprint(" ", st.Size(), " ", st.ModTime().UnixNano())
			}
			seen = append(seen, is)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return seen
	}
	before := library()
	defer func() {
		if after := library(); !slices.Equal(before, after) {
			t.Errorf("the library changed:\n%s\nwas:\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
		if log := clitest.ReadCalls(t, calls); strings.Contains(log, media) || strings.Contains(log, filepath.ToSlash(media)) || strings.Contains(log, "--volumes-from sonarr") {
			t.Errorf("a container was given the library:\n%s", log)
		}
	}()

	out, code := f.check(t, "sonarr")
	if code != 0 || !strings.Contains(out, "Sonarr can go back to Wed, Dec 30 2026, 5:30 AM") || !strings.Contains(out, "its library and downloads would stay as now: after going back, Sonarr knows that as it was that night") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	want := []string{"/source/appdata/sonarr/*", "/staging/databases/images/images-20261230-033000.json", "/staging/databases/sonarr/sonarr-20261230-033000.sqlite.gz"}
	slices.Sort(f.asked)
	if !slices.Equal(f.asked, want) {
		t.Errorf("asked for %q, want %q", f.asked, want)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "/night/database/copy.db") || strings.Contains(log, "logs.db") {
		t.Errorf("its database opened, and not its log:\n%s", log)
	}
	t.Setenv("FAKE_SQLITE", "/night/database/copy.db=damaged")
	if out, code := f.check(t, "sonarr"); code == 0 || !strings.Contains(out, "copy.db, is damaged") {
		t.Errorf("its own database damaged: exit %d:\n%s", code, out)
	}
	if out, code := f.check(t, "memos"); code == 0 || strings.Contains(out, "would stay as now") {
		t.Errorf("memos has no library: exit %d:\n%s", code, out)
	}
}

// Whatever is wrong with a night is said, and it never reads as one to go back to.
func TestANightThatIsNotWholeIsRefused(t *testing.T) {
	const images = "/staging/databases/images/images-20261230-033000.json"
	for _, c := range []struct {
		name, app string
		spoil     func(t *testing.T, f *fakeNights, calls string)
		says      string
	}{
		{"a link left out", "memos", func(_ *testing.T, f *fakeNights, _ string) { f.loses = "/source/appdata/memos/assets/latest" }, "not everything came back whole from that night: assets/latest"},
		{"a file cut short", "memos", func(_ *testing.T, f *fakeNights, _ string) { f.cuts = "/source/appdata/memos/assets/a.png" }, "assets/a.png"},
		{"a dump cut short", "memos", func(_ *testing.T, f *fakeNights, _ string) {
			f.cuts = "/staging/databases/memos/memos-20261230-033000.sqlite.gz"
		}, "memos-20261230-033000.sqlite.gz"},
		{"a dump that isn't one", "memos", func(_ *testing.T, f *fakeNights, _ string) {
			f.holds["Homelab Databases"]["/staging/databases/memos/memos-20261230-033000.sqlite.gz"] = "not packed"
		}, "doesn't read whole"},
		{"a damaged dump", "memos", func(t *testing.T, _ *fakeNights, _ string) {
			t.Setenv("FAKE_SQLITE", "/night/database/copy.db=damaged")
		}, "copy.db, is damaged"},
		{"another database damaged", "memos", func(t *testing.T, _ *fakeNights, _ string) {
			t.Setenv("FAKE_SQLITE", "/night/folder-1/more/search.db=damaged")
		}, "search.db, is damaged"},
		{"no dump of that night", "memos", func(_ *testing.T, f *fakeNights, _ string) {
			delete(f.holds["Homelab Databases"], "/staging/databases/memos/memos-20261230-033000.sqlite.gz")
		}, "the copy of its database: none from that night"},
		{"databases of another night", "memos", func(_ *testing.T, f *fakeNights, _ string) { f.at["Homelab Databases"] = nightAt(28, 0) }, "Homelab Databases has nothing from that night"},
		{"no files of that night", "memos", func(_ *testing.T, f *fakeNights, _ string) { f.at["Homelab AppData"] = nightAt(29, 30) }, "Homelab AppData has no backup from that night"},
		{"not installed then", "memos", func(_ *testing.T, f *fakeNights, _ string) {
			f.holds["Homelab AppData"] = map[string]string{"/source/appdata/mealie/mealie.db": "x"}
		}, "holds nothing of data/appdata/memos"},
		{"no version noted", "memos", func(_ *testing.T, f *fakeNights, _ string) { f.holds["Homelab Databases"][images] = `{"apps":{}}` }, "was not running that night"},
		{"its version gone from the registry", "memos", func(t *testing.T, f *fakeNights, calls string) { f.here(t, calls) }, "can't be downloaded"},
		{"its version made here, and gone", "docmost", func(t *testing.T, f *fakeNights, calls string) { f.here(t, calls) }, "made on this computer, and is gone"},
		{"a dump that doesn't load", "docmost", func(t *testing.T, _ *fakeNights, _ string) {
			t.Setenv("FAKE_PSQL_OUT", `ERROR:  syntax error at or near "x"\n`)
		}, "did not load cleanly"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, calls := newNights(t)
			c.spoil(t, f, calls)
			out, code := f.check(t, c.app)
			if code == 0 || !strings.Contains(out, c.says) || strings.Contains(out, "can go back to Wed, Dec 30 2026, 5") {
				t.Errorf("exit %d, want %q:\n%s", code, c.says, out)
			}
			if log := clitest.ReadCalls(t, calls); strings.Contains(log, "run --detach --name homelab-night-") && !strings.Contains(log[strings.Index(log, "run --detach"):], "rm --force --volumes homelab-night-") {
				t.Errorf("its PostgreSQL was left:\n%s", log)
			}
		})
	}
}

// What the homelab can't take back by itself yet is refused before Duplicati is asked for anything.
func TestAppsThatCannotGoBackToANightAreNamed(t *testing.T) {
	f, _ := newNights(t)
	for app, says := range map[string]string{
		"immich-server":       "by hand",
		"docmost-db":          "another app's database",
		"nginx-proxy-manager": "a Docker volume",
		"frigate":             "which isn't in the apps' folder", // its recordings, on the library's drive
		"syncthing":           "which isn't in the apps' folder",
		"nextcloud":           "writes to the same folder",
		"dozzle":              "keeps no data of its own",
		"jellyfin":            "doesn't run in a container",
	} {
		if out, code := f.check(t, app); code == 0 || !strings.Contains(out, says) {
			t.Errorf("%s: exit %d, want %q:\n%s", app, code, says, out)
		}
	}
	key := filepath.Join(f.root, "recovery-staging", "secrets", "app-keys", "appdata", "memos", "key")
	if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := f.check(t, "memos"); code == 0 || !strings.Contains(out, "for it alone to read") {
		t.Errorf("a key of its own: exit %d:\n%s", code, out)
	}
	if len(f.asked) > 0 {
		t.Errorf("brought back %q", f.asked)
	}
	for _, args := range [][]string{{"check", "memos"}, {"check", "--night", "2026-12-30"}, {"check", "memos", "--night", "yesterday"}, {"memos"}} {
		if out, code := homelabCmd(t, f.root, "", append([]string{"restore"}, args...)...); code == 0 || !strings.Contains(out, "usage: homelab restore") {
			t.Errorf("%q: exit %d:\n%s", args, code, out)
		}
	}
}

// The password vault is checked as any app is, in folders only this account opens, and whatever goes wrong, none of its
// files is named.
func TestThePasswordVaultIsCheckedWithoutNamingItsFiles(t *testing.T) {
	f, _ := newNights(t)
	if err := os.MkdirAll(filepath.Join(f.root, "recovery-staging", "night"), 0o755); err != nil { // made before, more open
		t.Fatal(err)
	}
	if out, code := f.check(t, "vaultwarden"); code != 0 || !strings.Contains(out, "can go back to Wed, Dec 30 2026, 5:30 AM") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if len(f.open) > 0 {
		t.Errorf("others could open %q", f.open)
	}
	const attached = "/source/appdata/vaultwarden/attachments/c1/passport1"
	for name, c := range map[string]struct {
		spoil func(t *testing.T, f *fakeNights)
		says  string
	}{
		"a file left out":   {func(_ *testing.T, f *fakeNights) { f.loses = attached }, "not everything came back whole from that night"},
		"a file cut short":  {func(_ *testing.T, f *fakeNights) { f.cuts = attached }, "not everything came back whole from that night"},
		"Duplicati refuses": {func(_ *testing.T, f *fakeNights) { f.fails = "cannot write " + attached }, "its own page says why"},
		"a database damaged": {func(t *testing.T, _ *fakeNights) {
			t.Setenv("FAKE_SQLITE", "/night/folder-1/more.db=damaged")
		}, "its database from that night is damaged"},
		"a database that can't be checked": {func(t *testing.T, _ *fakeNights) {
			t.Setenv("FAKE_SQLITE", "/night/folder-1/more.db=unreadable")
		}, "its database could not be checked"},
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := newNights(t)
			c.spoil(t, f)
			out, code := f.check(t, "vaultwarden")
			if code == 0 || !strings.Contains(out, c.says) || strings.Contains(out, "can go back to Wed, Dec 30 2026, 5") {
				t.Errorf("exit %d, want %q:\n%s", code, c.says, out)
			}
			for _, named := range []string{"passport1", "attachments", "more.db", "rsa_key"} {
				if strings.Contains(out, named) {
					t.Errorf("names %s:\n%s", named, out)
				}
			}
		})
	}
}

// What a check cut short left is removed by the background agent, and by the next check of any app.
func TestWhatACheckCutShortLeftIsRemoved(t *testing.T) {
	f, calls := newNights(t)
	night := filepath.Join(f.root, "recovery-staging", "night")
	leave := func(t *testing.T, app string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(night, app, "folder-1", "attachments"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(night, app, "folder-1", "attachments", "passport1"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := &homelab{Homelab: &cli.Homelab{Root: f.root, EnvFile: filepath.Join(f.root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: clitest.CatalogOf(t)}}
	ctx := context.Background()

	leave(t, "vaultwarden")
	release, err := turn.Hold(ctx, f.root, "a check still running")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.JobsCmd().ClearNightWhenDue(ctx); err != nil || !backupcmd.NightLeft(f.root) {
		t.Fatalf("a check still running lost its files (%v)", err)
	}
	release()
	before := clitest.ReadCalls(t, calls)
	if err := h.JobsCmd().ClearNightWhenDue(ctx); err != nil || backupcmd.NightLeft(f.root) {
		t.Fatalf("the vault's files are still there (%v)", err)
	}
	if after := clitest.ReadCalls(t, calls); after != before {
		t.Errorf("waited for Docker, though Vaultwarden's check makes no database:\n%s", strings.TrimPrefix(after, before))
	}
	if _, busy := turn.First(f.root); busy {
		t.Error("kept the turn")
	}

	// Docmost's check makes a PostgreSQL: it goes too.
	leave(t, "docmost")
	calls = clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab-night-docmost", Image: "postgres:17", ImageID: "sha256:pg", Running: true}})
	h.Client = nil
	if err := h.JobsCmd().ClearNightWhenDue(ctx); err != nil || backupcmd.NightLeft(f.root) {
		t.Fatalf("docmost's are still there (%v)", err)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "rm --force --volumes homelab-night-docmost") {
		t.Errorf("its PostgreSQL was left:\n%s", log)
	}

	// Without Docker its files go all the same, and its database is tried again.
	leave(t, "docmost")
	t.Setenv("PATH", t.TempDir())
	h.Client = nil
	if err := h.JobsCmd().ClearNightWhenDue(ctx); err == nil || !backupcmd.NightLeft(f.root) {
		t.Errorf("a database that couldn't be removed is forgotten (%v)", err)
	}
	if left, _ := os.ReadDir(filepath.Join(night, "docmost")); len(left) > 0 {
		t.Errorf("its files waited for Docker: %v", left)
	}
}

// A check of one app removes what another's left.
func TestACheckRemovesWhatAnotherLeft(t *testing.T) {
	f, _ := newNights(t)
	if err := os.MkdirAll(filepath.Join(f.root, "recovery-staging", "night", "vaultwarden", "folder-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, code := f.check(t, "memos"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}
