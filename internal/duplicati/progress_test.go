package duplicati

import (
	"context"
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
		{at("Backup_PreBackupVerify", 0, 0), 0, "checking"},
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
	failed, ended, err := c.RunNow(context.Background(), "1", time.Minute, func(s string) { said = append(said, s) })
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
