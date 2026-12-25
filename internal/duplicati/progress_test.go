package duplicati

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// What Duplicati 2.4.1.1 really answered during a backup: OverallProgress is
// 0 all along, and the bytes read are what moves.
func TestFollow(t *testing.T) {
	var f follow
	now := time.Date(2026, 12, 24, 16, 22, 0, 0, time.UTC)
	at := func(phase string, done, total int64) string {
		return fmt.Sprintf(`{"BackupID":"1","TaskID":2,"Phase":%q,"OverallProgress":0,"ProcessedFileSize":%d,"TotalFileSize":%d}`, phase, done, total)
	}
	for _, c := range []struct {
		raw   string
		after time.Duration
		want  string
	}{
		// Before a backup begins, its own script or the folder's list.
		{at("Starting_Operation", 0, 0), 0, "checking"},
		{at("Backup_PreBackupVerify", 0, 0), 0, ""},
		{at("Backup_PreBackupVerify", 0, 0), 4 * time.Minute, ""},
		// Nothing moved for five minutes: that is said, once.
		{at("Backup_PreBackupVerify", 0, 0), 5 * time.Minute, Waiting},
		{at("Backup_PreBackupVerify", 0, 0), 6 * time.Minute, ""},
		// Another job's progress is not this one's.
		{`{"BackupID":"7","Phase":"Backup_ProcessingFiles","ProcessedFileSize":9,"TotalFileSize":10}`, 6 * time.Minute, ""},
		{at("Backup_ProcessingFiles", 0, 0), 7 * time.Minute, "backing up"},
		{at("Backup_ProcessingFiles", 180, 720), 7 * time.Minute, "25%"},
		{at("Backup_ProcessingFiles", 182, 720), 7 * time.Minute, ""},
		{at("Backup_ProcessingFiles", 720, 720), 8 * time.Minute, "95%"},
		{at("Backup_WaitForUpload", 720, 720), 8 * time.Minute, "finishing"},
		{at("Verify_Running", 720, 720), 8 * time.Minute, ""},
		{"not json", 9 * time.Minute, ""},
	} {
		if got := f.next([]byte(c.raw), "1", now.Add(c.after)); got != c.want {
			t.Errorf("%s after %s: %q, want %q", c.raw, c.after, got, c.want)
		}
	}
}

// Duplicati's token runs out after 15 minutes. A backup that takes longer is
// followed to its end with a new one, and its progress with it; before, it
// was said to have failed.
func TestALongBackupOutlastsItsSignIn(t *testing.T) {
	was := pollEvery
	pollEvery = time.Millisecond
	t.Cleanup(func() { pollEvery = was })
	signIns, polls := 0, 0
	var mu sync.Mutex // its progress is asked for beside its end
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/v1/auth/login" {
			signIns++
			fmt.Fprintf(w, `{"AccessToken":"tok%d"}`, signIns)
			return
		}
		if polls > 5 && r.Header.Get("Authorization") == "Bearer tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/backup/1/run":
			w.Write([]byte(`{"ID":2}`))
		case "/api/v1/progressstate":
			fmt.Fprint(w, `{"BackupID":"1","Phase":"Backup_ProcessingFiles","ProcessedFileSize":50,"TotalFileSize":100}`)
		case "/api/v1/task/2":
			if polls++; polls > 50 {
				w.Write([]byte(`{"Status":"Completed"}`))
				return
			}
			w.Write([]byte(`{"Status":"Running"}`))
		}
	}))
	defer srv.Close()
	c, err := Login(context.Background(), srv.URL, "pw")
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	failed, ended, err := c.RunNow(context.Background(), "1", time.Minute, func(string) string { return "" }, func(s string) { said = append(said, s) })
	if failed != "" || !ended || err != nil {
		t.Errorf("a long backup: failed %q, ended %v, %v", failed, ended, err)
	}
	if signIns != 2 {
		t.Errorf("%d sign-ins, want 2", signIns)
	}
	if !slices.Equal(said, []string{"50%"}) {
		t.Errorf("said %q", said)
	}
}

// A password it no longer takes is said once, not tried over and over.
func TestAChangedPasswordIsRefused(t *testing.T) {
	signIns := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			if signIns++; signIns == 1 {
				w.Write([]byte(`{"AccessToken":"tok"}`))
				return
			}
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c, err := Login(context.Background(), srv.URL, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Jobs(context.Background(), time.Now()); err == nil || signIns != 2 {
		t.Errorf("err %v after %d sign-ins", err, signIns)
	}
}

// What Duplicati 2.4.1.1 really does with a backup whose folder stopped
// answering: it runs on for good, the next one waits behind it, and its
// progress is the other's. Nothing was said of it before, for hours.
func TestABackupBehindAStuckOne(t *testing.T) {
	was, wasUp := pollEvery, giveUpAfter
	pollEvery, giveUpAfter = time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { pollEvery, giveUpAfter = was, wasUp })
	var mu sync.Mutex
	state, moving, polls := "Running", false, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backup/2/run":
			w.Write([]byte(`{"ID":3}`))
		case "/api/v1/progressstate":
			if state == "Paused" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if moving {
				polls++
			}
			fmt.Fprintf(w, `{"BackupID":"1","TaskID":2,"Phase":"Starting_Operation","ProcessedFileSize":%d}`, polls)
		case "/api/v1/serverstate":
			if state == "Paused" {
				polls++
				w.Write([]byte(`{"ProgramState":"Paused","ActiveTask":null}`))
				return
			}
			w.Write([]byte(`{"ProgramState":"Running","ActiveTask":{"Item1":2,"Item2":"1"}}`))
		case "/api/v1/task/3":
			if polls > 200 {
				w.Write([]byte(`{"Status":"Completed"}`))
				return
			}
			w.Write([]byte(`{"Status":"Waiting"}`))
		}
	}))
	defer srv.Close()
	c, err := Login(context.Background(), srv.URL, "pw")
	if err != nil {
		t.Fatal(err)
	}
	name := func(id string) string { return map[string]string{"1": "Homelab Files"}[id] }
	run := func() (said []string, ended bool, err error) {
		_, ended, err = c.RunNow(context.Background(), "2", time.Minute, name, func(s string) { said = append(said, s) })
		return said, ended, err
	}
	still := c.Still(context.Background())
	if said, ended, err := run(); !errors.Is(err, ErrStuck) || ended || !slices.Equal(said, []string{"waiting for Homelab Files"}) {
		t.Errorf("behind one that stands still: said %q, ended %v, %v", said, ended, err)
	}
	if still == "" || still != c.Still(context.Background()) {
		t.Errorf("it stands where it stood: %q", still)
	}
	// The one before moves: however long that takes, it is waited for.
	set := func(s string, m bool) { mu.Lock(); state, moving, polls = s, m, 0; mu.Unlock() }
	set("Running", true)
	if said, ended, err := run(); err != nil || !ended || !slices.Equal(said, []string{"waiting for Homelab Files"}) {
		t.Errorf("behind one that moves: said %q, ended %v, %v", said, ended, err)
	}
	// Paused is on purpose, not stuck.
	set("Paused", false)
	if said, ended, err := run(); err != nil || !ended || !slices.Equal(said, []string{Paused}) {
		t.Errorf("paused: said %q, ended %v, %v", said, ended, err)
	}
}
