package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Duplicati answers a time it has no version for with another version, and
// says it completed: only a night it lists is asked for, in its own words.
func TestRestoreNightTakesOnlyANightThatIsThere(t *testing.T) {
	pollEvery = time.Millisecond
	const both = `[{"Version":0,"Time":"2026-12-31T03:45:00-05:00"},{"Version":1,"Time":"2026-12-30T03:45:00-05:00"}]`
	sets, asked := both, []string{}
	cleanUp := false // the night goes while it is restored
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"7","Name":"Homelab AppData","Metadata":{}}}]`))
		case "/api/v1/backup/7/filesets":
			w.Write([]byte(sets))
		case "/api/v1/backup/7/restore":
			var got struct{ Time string }
			_ = json.NewDecoder(r.Body).Decode(&got)
			asked = append(asked, got.Time)
			if cleanUp {
				sets = `[{"Version":0,"Time":"2026-12-31T03:45:00-05:00"}]`
			}
			w.Write([]byte(`{"Status":"OK","ID":42}`))
		case "/api/v1/task/42":
			w.Write([]byte(`{"Status":"Completed","ID":42}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c, err := Login(ctx, srv.URL, "pw")
	if err != nil {
		t.Fatal(err)
	}
	newest, before := time.Date(2026, 12, 31, 8, 45, 0, 0, time.UTC), time.Date(2026, 12, 30, 8, 45, 0, 0, time.UTC)
	nights, err := c.Nights(ctx, "homelab appdata")
	if err != nil || len(nights) != 2 || !nights[0].Equal(newest) || !nights[1].Equal(before) {
		t.Fatalf("nights %v, %v", nights, err)
	}
	back := func(at time.Time) error {
		return c.RestoreNight(ctx, "Homelab AppData", at, []string{"/source/appdata/memos/*"}, "/staging/night", time.Minute)
	}
	if err := back(before); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "2026-12-30T03:45:00-05:00" {
		t.Errorf("asked for %q", asked)
	}
	for _, at := range []time.Time{before.Add(-24 * time.Hour), before.Add(time.Second), {}} {
		if err := back(at); !errors.Is(err, ErrNightGone) {
			t.Errorf("%v: %v", at, err)
		}
	}
	if len(asked) != 1 {
		t.Errorf("asked for a night it doesn't have: %q", asked)
	}
	cleanUp = true
	if err := back(before); !errors.Is(err, ErrNightGone) {
		t.Errorf("one cleaned up meanwhile: %v", err)
	}
	if _, err := c.Nights(ctx, "Homelab Photos"); err == nil {
		t.Error("a missing job should be an error")
	}
}
