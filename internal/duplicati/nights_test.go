package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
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

// Every page of every folder is read, and a listing that fails is never an empty night.
func TestHeldReadsEveryPageOfEveryFolder(t *testing.T) {
	was := heldPage
	heldPage = 2
	t.Cleanup(func() { heldPage = was })
	const at = "2026-12-30T03:45:00-05:00"
	holds := map[string][]string{"/s/memos/": {"/s/memos/a", "/s/memos/b", "/s/memos/deep/"}, "/s/memos/deep/": {"/s/memos/deep/c"}}
	fails := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backups":
			w.Write([]byte(`[{"Backup":{"ID":"7","Name":"Homelab AppData","Metadata":{}}}]`))
		case "/api/v1/backup/7/filesets":
			w.Write([]byte(`[{"Version":0,"Time":"` + at + `"}]`))
		case "/api/v2/backup/list-folder":
			var in struct {
				BackupId, Time string
				Paths          []string
				Page, PageSize int
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in.BackupId != "7" || in.Time != at || len(in.Paths) != 1 {
				t.Errorf("asked for %+v", in)
			}
			if fails {
				w.Write([]byte(`{"Success":false,"Error":"No filesets found"}`))
				return
			}
			all := holds[in.Paths[0]]
			pages := (len(all) + in.PageSize - 1) / in.PageSize
			if in.Page > 0 {
				pages = 0 // as 2.4.1.1 says for all but the first
			}
			data := []map[string]any{}
			for _, p := range all[min(in.Page*in.PageSize, len(all)):min((in.Page+1)*in.PageSize, len(all))] {
				dir := p[len(p)-1] == '/'
				size := 3
				if dir {
					size = -1
				}
				data = append(data, map[string]any{"Path": p, "Size": size, "IsDirectory": dir})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Success": true, "PageInfo": map[string]int{"Pages": pages}, "Data": data})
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
	when, _ := time.Parse(time.RFC3339, at)
	got, err := c.Held(ctx, "Homelab AppData", when, "/s/memos/")
	want := []Held{{Path: "/s/memos/a", Size: 3}, {Path: "/s/memos/b", Size: 3}, {Path: "/s/memos/deep/", Dir: true}, {Path: "/s/memos/deep/c", Size: 3}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v, %v", got, err)
	}
	if got, err := c.Held(ctx, "Homelab AppData", when, "/s/none/"); err != nil || len(got) != 0 {
		t.Errorf("no such folder: %v, %v", got, err)
	}
	if _, err := c.Held(ctx, "Homelab AppData", when.Add(time.Hour), "/s/memos/"); !errors.Is(err, ErrNightGone) {
		t.Errorf("a night it doesn't have: %v", err)
	}
	fails = true
	if _, err := c.Held(ctx, "Homelab AppData", when, "/s/memos/"); err == nil {
		t.Error("a listing that failed should be an error")
	}
}
