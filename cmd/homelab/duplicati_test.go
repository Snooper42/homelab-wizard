package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestDuplicatiChecks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backups":
			w.Write([]byte(`[
			 {"Backup":{"ID":"1","Name":"Homelab Secrets","Metadata":{"LastBackupFinished":"20261010T050212Z"}}},
			 {"Backup":{"ID":"2","Name":"Homelab Databases","Metadata":{"LastBackupFinished":"20261009T050212Z","LastErrorDate":"20261010T050100Z","LastErrorMessage":"The folder does not exist"}}},
			 {"Backup":{"ID":"3","Name":"Homelab Calibre","Metadata":{"LastBackupFinished":"20260920T050212Z"}}},
			 {"Backup":{"ID":"4","Name":"Homelab Photos","Metadata":{}}}
			]`))
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))

	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	running := detect.Analyze(h.Catalog, []docker.Container{{Name: "duplicati", Running: true, Labels: map[string]string{
		"com.docker.compose.project": "homelab_system", "com.docker.compose.service": "duplicati",
	}}})
	env := map[string]string{"DUPLICATI_PORT": port, "DUPLICATI_PASSWORD": "pw"}
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

	results := h.JobsCmd().DuplicatiChecks(context.Background(), running, env, now)
	got := map[string]string{}
	for _, r := range results {
		msg := ""
		if r.Err != nil {
			msg = r.Err.Error()
		}
		got[r.Name] = msg
	}
	if len(results) != 3 || got["duplicati Homelab Secrets"] != "" ||
		got["duplicati Homelab Databases"] != "the last run failed: The backup folder isn't there. Open the backup folder's app, or plug its drive in, then back up again." ||
		!strings.Contains(got["duplicati Homelab Calibre"], "no successful run since") {
		t.Fatalf("results: %v", got)
	}
	if _, ok := got["duplicati Homelab Photos"]; ok {
		t.Error("a job never run yet is being set up, not failing")
	}
	if r := h.JobsCmd().DuplicatiChecks(context.Background(), running, map[string]string{"DUPLICATI_PORT": port}, now); r != nil {
		t.Errorf("no password: no checks, got %v", r)
	}
	if r := h.JobsCmd().DuplicatiChecks(context.Background(), detect.Analyze(h.Catalog, nil), env, now); r != nil {
		t.Errorf("Duplicati not running: no checks, got %v", r)
	}
}

// TestDuplicatiRun: Home's Back up now runs one job by its name and says how it ended; one whose files failed their
// check has them checked again.
func TestDuplicatiRun(t *testing.T) {
	end := `"Status":"Completed"`
	verify := `"Status":"Completed"`
	var ran []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{"LastBackupFinished":"20261009T050212Z"}}}]`))
		case "POST /api/v1/backup/2/run", "POST /api/v1/backup/2/verify":
			ran = append(ran, filepath.Base(r.URL.Path))
			w.Write([]byte(map[string]string{"run": `{"Status":"OK","ID":12}`, "verify": `{"Status":"OK","ID":13}`}[filepath.Base(r.URL.Path)]))
		case "GET /api/v1/task/12":
			w.Write([]byte(`{"ID":12,` + end + `}`))
		case "GET /api/v1/task/13":
			w.Write([]byte(`{"ID":13,` + verify + `}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	root, _ := clitest.RepoCopy(t)
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	env.Set("DUPLICATI_PORT", port)
	env.Set("DUPLICATI_PASSWORD", "duplicati-pw")
	if err := env.Save(); err != nil {
		t.Fatal(err)
	}
	run := func(job string) (string, int) {
		ran = nil
		return homelabCmd(t, root, "", "duplicati", "run", job)
	}
	if out, code := run("Homelab Photos"); code != 0 || !strings.Contains(out, "Homelab Photos backed up") || strings.Join(ran, " ") != "run" {
		t.Errorf("a run (exit %d, %v):\n%s", code, ran, out)
	}
	if out, code := run("Somebody else"); code == 0 || len(ran) > 0 || !strings.Contains(out, "no backup job called") {
		t.Errorf("a job it doesn't have (exit %d, %v):\n%s", code, ran, out)
	}
	path := duplicati.CheckPath(root)
	damaged := duplicati.Checks{Jobs: map[string]duplicati.Check{"Homelab Photos": {When: time.Now(), Problem: "Hash mismatch"}}}
	if err := damaged.Save(path); err != nil {
		t.Fatal(err)
	}
	verify = `"Status":"Failed","ErrorMessage":"Hash mismatch on file"`
	if out, code := run("Homelab Photos"); code == 0 || strings.Join(ran, " ") != "run verify" || !strings.Contains(out, "failed their check again") {
		t.Errorf("files still damaged (exit %d, %v):\n%s", code, ran, out)
	}
	verify = `"Status":"Completed"`
	if out, code := run("homelab photos"); code != 0 || duplicati.LoadChecks(path).Jobs["Homelab Photos"].Problem != "" {
		t.Errorf("files well again (exit %d):\n%s", code, out)
	}
	end = `"Status":"Failed","ErrorMessage":"The folder does not exist"`
	if out, code := run("Homelab Photos"); code == 0 || !strings.Contains(out, "The backup folder isn't there") || strings.Contains(out, "duplicati-pw") {
		t.Errorf("a failed run (exit %d):\n%s", code, out)
	}
}

// TestDuplicatiRunSeveral: one command runs several backups in turn, so a page that is closed stops none of them; one
// that fails keeps no other from running, and is the error.
func TestDuplicatiRunSeveral(t *testing.T) {
	var ran []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := filepath.Base(filepath.Dir(r.URL.Path))
		switch {
		case r.URL.Path == "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case r.URL.Path == "/api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"1","Name":"Homelab AppData","Metadata":{}}},{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{}}},{"Backup":{"ID":"3","Name":"Mine, and yours","Metadata":{}}}]`))
		case strings.HasSuffix(r.URL.Path, "/run"):
			ran = append(ran, id)
			fmt.Fprintf(w, `{"ID":1%s}`, id)
		case r.URL.Path == "/api/v1/task/11":
			w.Write([]byte(`{"Status":"Failed","ErrorMessage":"No space left on device"}`))
		case strings.HasPrefix(r.URL.Path, "/api/v1/task/"):
			w.Write([]byte(`{"Status":"Completed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	root, _ := clitest.RepoCopy(t)
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	env.Set("DUPLICATI_PORT", port)
	env.Set("DUPLICATI_PASSWORD", "duplicati-pw")
	if err := env.Save(); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab AppData, Homelab Photos")
	if code == 0 || strings.Join(ran, " ") != "1 2" || !strings.Contains(out, "Homelab AppData: The backup folder is full") || !strings.Contains(out, "Homelab Photos backed up") {
		t.Errorf("exit %d, ran %v:\n%s", code, ran, out)
	}
	// One it doesn't have stops it before any starts.
	ran = nil
	if out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos, Nobody's"); code == 0 || len(ran) > 0 || !strings.Contains(out, `"Nobody's"`) {
		t.Errorf("exit %d, ran %v:\n%s", code, ran, out)
	}
	// A job's own name may have a comma.
	if out, code := homelabCmd(t, root, "", "duplicati", "run", "Mine, and yours"); code != 0 || strings.Join(ran, " ") != "3" {
		t.Errorf("exit %d, ran %v:\n%s", code, ran, out)
	}
}

// TestDuplicatiRunFetchesWhatTheCloudDriveKeeps: a backup whose files the cloud drive keeps online only has its indexes
// and lists read here first, never its volumes, and a volume the run names is read before one more try.
func TestDuplicatiRunFetchesWhatTheCloudDriveKeeps(t *testing.T) {
	const volume = "duplicati-b1.dblock.zip.aes"
	runs, fails := 0, 1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{"LastBackupFinished":"20261009T050212Z"}}}]`))
		case "POST /api/v1/backup/2/run":
			runs++
			w.Write([]byte(`{"Status":"OK","ID":12}`))
		case "GET /api/v1/task/12":
			if runs <= fails {
				w.Write([]byte(`{"ID":12,"Status":"Failed","ErrorMessage":"Input/output error : '/destination/photos/` + volume + `'"}`))
				return
			}
			w.Write([]byte(`{"ID":12,"Status":"Completed"}`))
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	root, _ := clitest.RepoCopy(t)
	dest := t.TempDir()
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	env.Set("DUPLICATI_PORT", port)
	env.Set("DUPLICATI_PASSWORD", "duplicati-pw")
	env.Set("BACKUP_DESTINATION", dest)
	if err := env.Save(); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dest, "photos")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"duplicati-i1.dindex.zip.aes", "duplicati-1.dlist.zip.aes", volume, "duplicati-b2.dblock.zip.aes"} {
		if err := os.WriteFile(filepath.Join(folder, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	asked := map[string]bool{}
	was := backupcmd.DatalessFile
	t.Cleanup(func() { backupcmd.DatalessFile = was })
	backupcmd.DatalessFile = func(f fs.FileInfo) bool { asked[f.Name()] = true; return true }

	out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos")
	if code != 0 || runs != 2 || !strings.Contains(out, "backed up") || !strings.Contains(out, "Homelab Photos: fetching 0%") || !strings.Contains(out, "Homelab Photos: fetching 30%") {
		t.Errorf("a file it couldn't read is fetched, and the backup run again (exit %d, %d runs):\n%s", code, runs, out)
	}
	if !asked["duplicati-i1.dindex.zip.aes"] || !asked["duplicati-1.dlist.zip.aes"] || !asked[volume] {
		t.Errorf("not fetched: %v", asked)
	}
	if asked["duplicati-b2.dblock.zip.aes"] {
		t.Error("a volume nothing asked for was fetched: all of them would fill the disk")
	}

	// It keeps failing: one more try, no more, and in a few words.
	runs, fails = 0, 99
	if out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos"); code == 0 || runs != 2 || !strings.Contains(out, "Couldn't read a backup file") {
		t.Errorf("still failing (exit %d, %d runs):\n%s", code, runs, out)
	}
	// Everything is here already: nothing to fetch, so no second try.
	runs = 0
	backupcmd.DatalessFile = func(fs.FileInfo) bool { return false }
	if _, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos"); code == 0 || runs != 1 {
		t.Errorf("nothing to fetch (exit %d, %d runs)", code, runs)
	}
}

// TestDuplicatiRunFreesAStuckOne: a Duplicati that still stands where the last run gave up on it is started again before
// the next one, and any other is left alone.
func TestDuplicatiRunFreesAStuckOne(t *testing.T) {
	moved, progress := 0, `{"BackupID":"1","Phase":"Starting_Operation"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{}}}]`))
		case "GET /api/v1/serverstate":
			w.Write([]byte(`{"ProgramState":"Running","ActiveTask":{"Item1":2,"Item2":"1"}}`))
		case "GET /api/v1/progressstate":
			w.Write([]byte(progress))
		case "POST /api/v1/backup/2/run":
			w.Write([]byte(`{"ID":12}`))
		case "GET /api/v1/task/12":
			w.Write([]byte(`{"Status":"Completed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	root, _ := clitest.RepoCopy(t, "DUPLICATI_PORT="+port, "DUPLICATI_PASSWORD=duplicati-pw")
	calls := clitest.FakeDocker(t, nil)
	note := filepath.Join(root, "data", "backup-stuck")
	if err := os.MkdirAll(filepath.Dir(note), 0o755); err != nil {
		t.Fatal(err)
	}
	stood := fmt.Sprintf("%x", sha256.Sum256([]byte("2 "+progress)))
	for _, c := range []struct {
		name, note string
		again      bool
	}{{"still standing there", stood, true}, {"moved on since", "somewhere else", false}, {"never stuck", "", false}} {
		if c.note != "" {
			if err := os.WriteFile(note, []byte(c.note), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos")
		if code != 0 || strings.Contains(out, "starting Duplicati again") != c.again || !strings.Contains(out, "Homelab Photos backed up") {
			t.Errorf("%s (exit %d):\n%s", c.name, code, out)
		}
		restarts := strings.Count(clitest.ReadCalls(t, calls), "--force-recreate duplicati")
		if want := moved + map[bool]int{true: 1}[c.again]; restarts != want {
			t.Errorf("%s: started again %d times, want %d", c.name, restarts, want)
		}
		moved = restarts
		if _, err := os.Stat(note); err == nil {
			t.Errorf("%s: the note stayed", c.name)
		}
	}
}

// TestDuplicatiRunLooksAtTheFolderFirst: a backup folder that didn't answer kept a backup at "Checking" for half an
// hour (the owner, Dec 26). Now Duplicati is started again for it once, and one that still doesn't answer is said at once,
// with no backup begun.
func TestDuplicatiRunLooksAtTheFolderFirst(t *testing.T) {
	runs := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{}}}]`))
		case "GET /api/v1/serverstate":
			w.Write([]byte(`{"ProgramState":"Running"}`))
		case "POST /api/v1/backup/2/run":
			runs++
			w.Write([]byte(`{"ID":12}`))
		case "GET /api/v1/task/12":
			w.Write([]byte(`{"Status":"Completed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	for _, c := range []struct {
		name, folder   string
		running        bool
		code, runs, up int
	}{
		{"it answers", "", true, 0, 1, 0},
		{"it answers once Duplicati is started again", "restart", true, 0, 1, 1},
		{"it never does", "dead", true, 1, 0, 1},
		{"no Duplicati container to ask", "dead", false, 0, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			dest := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dest, "photos"), 0o755); err != nil {
				t.Fatal(err)
			}
			root, _ := clitest.RepoCopy(t, "DUPLICATI_PORT="+port, "DUPLICATI_PASSWORD=duplicati-pw", "BACKUP_DESTINATION="+filepath.ToSlash(dest))
			calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_system-duplicati-1", Image: "lscr.io/linuxserver/duplicati:latest", Running: c.running, Project: "homelab_system", Service: "duplicati"}})
			t.Setenv("FAKE_BACKUP_FOLDER", c.folder)
			runs = 0
			out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos")
			if (code != 0) != (c.code != 0) || runs != c.runs {
				t.Errorf("exit %d, %d runs:\n%s", code, runs, out)
			}
			if up := strings.Count(clitest.ReadCalls(t, calls), "--force-recreate duplicati"); up != c.up {
				t.Errorf("Duplicati was started again %d times, want %d", up, c.up)
			}
			if c.code != 0 && !strings.Contains(out, "Docker can't use the backup folder. Open ") {
				t.Errorf("it doesn't say why, and what to do:\n%s", out)
			}
			if c.code != 0 && strings.Contains(out, "on the Mac") != (runtime.GOOS == "darwin") {
				t.Errorf("it names the wrong computer:\n%s", out)
			}
		})
	}
}

// TestDuplicatiOpensNoOldFileInACloudFolder: a cloud drive's app keeps old files online only, and every backup failed as
// Duplicati opened one (the owner, Dec 26). In such a folder it opens none; on a plain drive it checks samples as before.
func TestDuplicatiOpensNoOldFileInACloudFolder(t *testing.T) {
	set := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{}}}]`))
		case "PATCH /api/v1/serversettings":
			b, _ := io.ReadAll(r.Body)
			set += string(b)
		case "POST /api/v1/backup/2/run":
			if set == "" {
				set = "run first"
			}
			w.Write([]byte(`{"ID":12}`))
		case "GET /api/v1/task/12":
			w.Write([]byte(`{"Status":"Completed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	oneDrive := "OneDrive"
	if runtime.GOOS == "darwin" {
		oneDrive = "Library/CloudStorage/OneDrive-Personal" // where a Mac keeps every cloud drive's folder
	}
	for folder, cloud := range map[string]bool{oneDrive: true, "a drive": false} {
		dest := filepath.Join(home, folder, "Homelab Backups")
		if err := os.MkdirAll(dest, 0o755); err != nil {
			t.Fatal(err)
		}
		root, _ := clitest.RepoCopy(t, "DUPLICATI_PORT="+port, "DUPLICATI_PASSWORD=duplicati-pw", "BACKUP_DESTINATION="+filepath.ToSlash(dest))
		clitest.FakeDocker(t, nil)
		set = ""
		if out, code := homelabCmd(t, root, "", "duplicati", "run", "Homelab Photos"); code != 0 {
			t.Errorf("%s: exit %d:\n%s", folder, code, out)
		}
		if got := strings.Contains(set, `"--backup-test-samples":"0"`) && strings.Contains(set, `"--threshold":"100"`); got != cloud {
			t.Errorf("%s: Duplicati was told %q before its backup", folder, set)
		}
	}
}

// TestAutoRestoreTest runs restore-test --auto against a fake Duplicati
// that restores like the real one: the requested files, under the restore
// folder, below the paths' common prefix.
func TestAutoRestoreTest(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	appdata := filepath.Join(root, "data", "appdata")
	old := time.Now().Add(-72 * time.Hour)
	for _, f := range []string{"vikunja/db/vikunja.db", "mealie/data/settings.json", "karakeep/data/db.db", "duplicati/Duplicati-server.sqlite"} {
		p := filepath.Join(appdata, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("contents of "+f), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, old, old)
	}
	staging := filepath.Join(root, "recovery-staging", "restore-test")
	corrupt := false
	var requested []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"3","Name":"Homelab AppData","Metadata":{"LastBackupFinished":"20261010T053012Z"}}}]`))
		case "/api/v1/backup/3/restore":
			var req struct {
				Paths       []string `json:"paths"`
				RestorePath string   `json:"restore_path"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			requested = req.Paths
			if req.RestorePath != "/staging/restore-test" {
				t.Errorf("restore path %q", req.RestorePath)
			}
			prefix := "/source/appdata/" // the common prefix of files from several apps
			for i, p := range req.Paths {
				rel := strings.TrimPrefix(p, prefix)
				data, _ := os.ReadFile(filepath.Join(appdata, filepath.FromSlash(rel)))
				if corrupt && i == 0 {
					data = append(data, '!')
				}
				dst := filepath.Join(staging, filepath.FromSlash(rel))
				_ = os.MkdirAll(filepath.Dir(dst), 0o755)
				_ = os.WriteFile(dst, data, 0o644)
				_ = os.Chtimes(dst, old, old)
			}
			w.Write([]byte(`{"Status":"OK","ID":9}`))
		case "/api/v1/task/9":
			w.Write([]byte(`{"Status":"Completed","ID":9}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	f, _ := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString("DUPLICATI_PORT=" + port + "\nDUPLICATI_PASSWORD=pw\n")
	f.Close()

	out := &bytes.Buffer{}
	h, err := newHomelab(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.BackupCmd().RestoreTest(context.Background(), []string{"--auto"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(requested) != 3 {
		t.Fatalf("requested %v: want the three apps' files, not Duplicati's own", requested)
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Error("a passing restore should be removed")
	}
	if l := backup.LoadRestoreLog(h.BackupCmd().RestoreLogPath()); l.LastTest.IsZero() || !strings.Contains(l.LastSummary, "3 files checked, all the same as now") {
		t.Errorf("not recorded: %+v\n%s", l, out)
	}

	corrupt = true
	if err := h.BackupCmd().RestoreTest(context.Background(), []string{"--auto"}); err == nil || !strings.Contains(err.Error(), "1 different") {
		t.Fatalf("a damaged file should fail the test: %v", err)
	}
	if _, err := os.Stat(staging); err != nil {
		t.Error("a failed restore should stay for a look")
	}
	// Both drills are on record, timed and from the job; the failure does
	// not count as the last test.
	l := backup.LoadRestoreLog(h.BackupCmd().RestoreLogPath())
	if len(l.History) != 2 || !l.History[0].Passed || l.History[0].Seconds < 1 || l.History[0].Job != "Homelab AppData" {
		t.Errorf("history: %+v", l.History)
	}
	if f, failed := l.LastFailed(); !failed || !strings.Contains(f.Summary, "1 different") || !strings.Contains(l.LastSummary, "3 files checked, all the same as now") {
		t.Errorf("failure: %+v, last summary %q", f, l.LastSummary)
	}
}

func TestDuplicatiSetup(t *testing.T) {
	home := t.TempDir() // no Jellyfin library here
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	dest := t.TempDir()
	calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_system-duplicati-1", Image: "lscr.io/linuxserver/duplicati:latest", Running: true, Project: "homelab_system", Service: "duplicati"}})
	recreated := func() bool {
		data, _ := os.ReadFile(calls)
		return strings.Contains(string(data), "--force-recreate duplicati")
	}
	var created []map[string]any
	var ran, repaired []string
	// The AppData folder already holds a backup, as on a rebuilt machine.
	_ = os.MkdirAll(filepath.Join(dest, "appdata"), 0o755)
	_ = os.WriteFile(filepath.Join(dest, "appdata", "duplicati-20261001T053012Z.dlist.zip.aes"), []byte("x"), 0o644)
	var options map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"1","Name":"Homelab Secrets","Metadata":{}}}]`))
		case "POST /api/v1/filesystem":
			// What Duplicati sees at /destination: the host folder, when mounted.
			var nodes []map[string]string
			if entries, _ := os.ReadDir(dest); recreated() {
				for _, e := range entries {
					nodes = append(nodes, map[string]string{"text": e.Name()})
				}
			}
			_ = json.NewEncoder(w).Encode(nodes)
		case "POST /api/v1/backups":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			created = append(created, body)
			fmt.Fprintf(w, `{"ID":"%d"}`, len(created)+1)
		case "PATCH /api/v1/serversettings":
			_ = json.NewDecoder(r.Body).Decode(&options)
		default:
			if strings.HasSuffix(r.URL.Path, "/run") {
				ran = append(ran, r.URL.Path)
				w.Write([]byte(`{"Status":"OK","ID":3}`))
				return
			}
			if strings.HasSuffix(r.URL.Path, "/repair") {
				repaired = append(repaired, r.URL.Path)
				w.Write([]byte(`{"Status":"OK","ID":4}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	root, _ := clitest.RepoCopy(t, "BACKUP_DESTINATION="+dest, "DUPLICATI_PORT="+port, "DUPLICATI_PASSWORD=pw", "NTFY_PUBLISH_AUTH=QmVhcmVyIHRrX2FiYw")
	out := &bytes.Buffer{}
	h, err := newHomelab(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}

	// The mount is stale until Duplicati is recreated: the setup recreates
	// it, and then Duplicati sees the folders.
	if err := h.BackupCmd().DuplicatiSetup(context.Background(), []string{"--apply"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var names []string
	for _, c := range created {
		b := c["Backup"].(map[string]any)
		names = append(names, b["Name"].(string))
		if !strings.HasPrefix(b["TargetURL"].(string), "file:///destination/") {
			t.Errorf("target %v", b["TargetURL"])
		}
	}
	if strings.Join(names, ",") != "Homelab Databases,Homelab AppData,Homelab Stack Data,Homelab Infrastructure" {
		t.Fatalf("created %v: Secrets exists, photos, Jellyfin and books are empty\n%s", names, out)
	}
	if len(ran) != 3 || len(repaired) != 1 || repaired[0] != "/api/v1/backup/3/repair" {
		t.Errorf("first runs %v, repairs %v: the AppData job (ID 3) should be repaired, not run", ran, repaired)
	}
	if !strings.Contains(clitest.ReadCalls(t, calls), "up --detach --force-recreate duplicati") || !strings.Contains(out.String(), "Duplicati sees the backup folder") {
		t.Errorf("Duplicati was not recreated for the new folder:\n%s\n%s", clitest.ReadCalls(t, calls), out)
	}
	if options["--send-http-url"] != "http://ntfy:80/duplicati-alerts?auth=QmVhcmVyIHRrX2FiYw" || options["--send-http-level"] != "Warning,Error,Fatal" {
		t.Errorf("alerts: %v", options)
	}
	env := h.EnvMap()
	for _, k := range []string{"DUPLICATI_SECRETS_PASSPHRASE", "DUPLICATI_PASSPHRASE"} {
		if v := env[k]; len(v) < 32 || v == "__REPLACE_ME__" {
			t.Errorf("%s not generated: %q", k, v)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "appdata")); err != nil {
		t.Error("the job folders should be made in BACKUP_DESTINATION")
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging", "volumes")); err != nil {
		t.Error("the staging folders should exist for the first run")
	}
	if strings.Contains(out.String(), env["DUPLICATI_PASSPHRASE"]) {
		t.Error("a passphrase was printed")
	}
}

func TestDuplicatiDestination(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "duplicati", "destination", "--apply"); code == 0 || !strings.Contains(out, "no Proton Drive folder") {
		t.Fatalf("without Proton Drive: exit %d\n%s", code, out)
	}
	drive := filepath.Join(home, "Library", "CloudStorage", "ProtonDrive-you@proton.me-folder")
	_ = os.MkdirAll(drive, 0o755)
	if out, code := homelabCmd(t, root, "", "duplicati", "destination", "--apply"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	want := filepath.Join(drive, "Homelab Backups")
	if st, err := os.Stat(want); err != nil || !st.IsDir() {
		t.Fatal("the folder was not made")
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "Homelab Backups") {
		t.Fatalf("BACKUP_DESTINATION not saved:\n%s", env)
	}
	other := t.TempDir()
	if out, code := homelabCmd(t, root, "", "duplicati", "destination", other, "--apply"); code != 0 {
		t.Fatalf("named folder: exit %d\n%s", code, out)
	}
	// Read back as the homelab reads it: a Windows path is saved quoted,
	// its backslashes escaped, as Compose reads it.
	saved, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := saved.Get("BACKUP_DESTINATION"); got != other {
		t.Fatalf("named folder not saved: BACKUP_DESTINATION=%q, want %q", got, other)
	}
}

// A backup job added to the homelab after Setup made the others (Homelab
// Files, N76) is made by the nightly backup on a homelab that has the rest,
// without a first run (it is large, so it waits for its schedule); a
// homelab whose jobs Setup hasn't made yet gets none.
func TestTheNightAddsANewBackupJob(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dest := t.TempDir()
	have := `[]`
	var created []string
	var ran int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "GET /api/v1/backups":
			w.Write([]byte(have))
		case "POST /api/v1/filesystem":
			var nodes []map[string]string
			entries, _ := os.ReadDir(dest)
			for _, e := range entries {
				nodes = append(nodes, map[string]string{"text": e.Name()})
			}
			_ = json.NewEncoder(w).Encode(nodes)
		case "POST /api/v1/backups":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			created = append(created, body["Backup"].(map[string]any)["Name"].(string))
			fmt.Fprintf(w, `{"ID":"%d"}`, len(created)+10)
		case "PATCH /api/v1/serversettings":
		default:
			if strings.HasSuffix(r.URL.Path, "/run") {
				ran++
				w.Write([]byte(`{"Status":"OK","ID":3}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	root, _ := clitest.RepoCopy(t, "BACKUP_DESTINATION="+dest, "DUPLICATI_PORT="+port, "DUPLICATI_PASSWORD=pw",
		"DUPLICATI_PASSPHRASE=0123456789abcdef0123456789abcdef", "DUPLICATI_SECRETS_PASSPHRASE=fedcba9876543210fedcba9876543210")
	if err := os.MkdirAll(filepath.Join(root, "data", "sync", "Documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "sync", "Documents", "notes.txt"), []byte("a synced file"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, j := range duplicati.HomelabJobs {
		_ = os.MkdirAll(filepath.Join(dest, j.Folder), 0o755) // what Duplicati sees at /destination
	}
	out := &bytes.Buffer{}
	h, err := newHomelab(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}

	h.BackupCmd().AddMissingBackupJobs(context.Background())
	if len(created) != 0 {
		t.Fatalf("jobs made before Setup made any: %v\n%s", created, out)
	}

	var jobs []string
	for i, j := range duplicati.HomelabJobs {
		if j.Name != "Homelab Files" {
			jobs = append(jobs, fmt.Sprintf(`{"Backup":{"ID":"%d","Name":%q,"Metadata":{}}}`, i+1, j.Name))
		}
	}
	have = "[" + strings.Join(jobs, ",") + "]"
	h.BackupCmd().AddMissingBackupJobs(context.Background())
	if strings.Join(created, ",") != "Homelab Files" || ran != 0 {
		t.Fatalf("made %v, %d run(s) started; want Homelab Files, waiting for its schedule\n%s", created, ran, out)
	}
}
