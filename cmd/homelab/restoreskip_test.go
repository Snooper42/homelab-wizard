package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// restoreFake is a Duplicati that has run Homelab AppData and Homelab
// Stack Data, and restores what it is asked for from appdata.
func restoreFake(t *testing.T, root string, restored *[]string) string {
	t.Helper()
	appdata := filepath.Join(root, "data", "appdata")
	staging := filepath.Join(root, "recovery-staging", "restore-test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case r.URL.Path == "/api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"3","Name":"Homelab AppData","Metadata":{"LastBackupFinished":"20261010T053012Z"}}},` +
				`{"Backup":{"ID":"4","Name":"Homelab Stack Data","Metadata":{"LastBackupFinished":"20261010T053012Z"}}}]`))
		case strings.HasSuffix(r.URL.Path, "/restore"):
			var req struct {
				Paths []string `json:"paths"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			*restored = append(*restored, r.URL.Path)
			for _, p := range req.Paths {
				rel := strings.TrimPrefix(p, "/source/appdata/")
				data, _ := os.ReadFile(filepath.Join(appdata, filepath.FromSlash(rel)))
				dst := filepath.Join(staging, filepath.FromSlash(rel))
				_ = os.MkdirAll(filepath.Dir(dst), 0o755)
				_ = os.WriteFile(dst, data, 0o644)
			}
			w.Write([]byte(`{"Status":"OK","ID":9}`))
		case r.URL.Path == "/api/v1/task/9":
			w.Write([]byte(`{"Status":"Completed","ID":9}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	return port
}

func settle(t *testing.T, dir string, files ...string) {
	t.Helper()
	old := time.Now().Add(-72 * time.Hour)
	for _, f := range files {
		p := filepath.Join(dir, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("contents of "+f), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, old, old)
	}
}

// A job with too few settled files gives its turn to the next job, and the
// test passes there; when no job has enough, the test is not ready, which is
// not a failure: nothing joins the drills, and the Backups card keeps saying
// the last real result (the owner, Dec 20: Passed above a failed log).
func TestRestoreTestSkipsAJobNotReadyYet(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.RemoveAll(filepath.Join(root, "appdata"))
	_ = os.MkdirAll(filepath.Join(root, "appdata"), 0o755)
	var restored []string
	port := restoreFake(t, root, &restored)
	f, _ := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString("DUPLICATI_PORT=" + port + "\nDUPLICATI_PASSWORD=pw\n")
	f.Close()
	out := &bytes.Buffer{}
	h, err := newHomelab(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	logPath := h.backupCmd().RestoreLogPath()
	// AppData was tested yesterday: Stack Data (never tested) is first in line.
	l := backup.RestoreLog{}
	l.Record(backup.RestoreRun{When: time.Now().Add(-24 * time.Hour), Passed: true, Summary: "ok", Job: "Homelab AppData"})
	if err := l.Save(logPath); err != nil {
		t.Fatal(err)
	}

	// Nothing settled anywhere: not ready, no error, no drill, no failure.
	if err := h.backupCmd().RestoreTest(context.Background(), []string{"--auto"}); err != nil {
		t.Fatalf("not ready is not a failure: %v\n%s", err, out)
	}
	got := backup.LoadRestoreLog(logPath)
	if len(got.History) != 1 || got.LastSkipped.IsZero() || !strings.Contains(got.SkipReason, "Homelab Stack Data, Homelab AppData") {
		t.Errorf("want one drill and a skip naming both jobs: %+v", got)
	}
	if _, failed := got.LastFailed(); failed {
		t.Error("a skip must never read as a failed test")
	}
	if len(restored) != 0 {
		t.Errorf("nothing should be restored: %v", restored)
	}
	if !strings.Contains(out.String(), "Not ready yet") {
		t.Errorf("should say not ready:\n%s", out)
	}

	// AppData has settled files: Stack Data still has too few, so AppData is tested.
	settle(t, filepath.Join(root, "data", "appdata"), "vikunja/db/vikunja.db", "mealie/data/settings.json")
	out.Reset()
	if err := h.backupCmd().RestoreTest(context.Background(), []string{"--auto"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got = backup.LoadRestoreLog(logPath)
	if n := len(got.History); n != 2 || !got.History[1].Passed || got.History[1].Job != "Homelab AppData" {
		t.Errorf("AppData should be tested and pass: %+v", got.History)
	}
	if len(restored) != 1 || restored[0] != "/api/v1/backup/3/restore" {
		t.Errorf("only AppData's backup should be restored from: %v", restored)
	}

	// --job naming a job that isn't ready: not ready, not failed.
	out.Reset()
	if err := h.backupCmd().RestoreTest(context.Background(), []string{"--auto", "--job", "Homelab Stack Data"}); err != nil {
		t.Fatalf("--job not ready is not a failure: %v", err)
	}
	if got = backup.LoadRestoreLog(logPath); len(got.History) != 2 {
		t.Errorf("a skip joined the drills: %+v", got.History)
	}
}

// A test that stops before it can record itself (Duplicati unreachable) is
// on record as failed, so the card says Failed beside the log, never Passed.
func TestRestoreTestThatStopsIsRecordedFailed(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	f, _ := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString("DUPLICATI_PORT=1\nDUPLICATI_PASSWORD=pw\n") // nothing listens on port 1
	f.Close()
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	logPath := h.backupCmd().RestoreLogPath()
	l := backup.RestoreLog{}
	l.Record(backup.RestoreRun{When: time.Now().Add(-time.Hour), Passed: true, Summary: "ok", Job: "Homelab AppData"})
	_ = l.Save(logPath)
	if err := h.backupCmd().RestoreTest(context.Background(), []string{"--auto"}); err == nil {
		t.Fatal("Duplicati unreachable should fail")
	}
	got := backup.LoadRestoreLog(logPath)
	r, failed := got.LastFailed()
	if !failed || !strings.HasPrefix(r.Summary, "The test stopped: ") || len(got.History) != 2 {
		t.Errorf("want the stop on record as the newest, failed: %+v", got.History)
	}
	if !got.LastTest.Equal(l.LastTest) {
		t.Error("the last pass should stay the last pass")
	}
}
