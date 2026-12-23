package links

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeDecypharr answers /api/torrents (paged, or one state's total) and
// records POST /api/arr/reacquire, as Decypharr v2.7 does, with the Bearer
// token.
type fakeDecypharr struct {
	mu        sync.Mutex
	entries   []map[string]any
	states    map[string]int
	reacquire []map[string]string
}

func (f *fakeDecypharr) serve(t *testing.T, token string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api/torrents":
			if s := r.URL.Query().Get("state"); s != "" {
				json.NewEncoder(w).Encode(map[string]any{"torrents": []any{}, "total": f.states[s]})
				return
			}
			var page, limit int
			fmt.Sscan(r.URL.Query().Get("page"), &page)
			fmt.Sscan(r.URL.Query().Get("limit"), &limit)
			from, to := min((page-1)*limit, len(f.entries)), min(page*limit, len(f.entries))
			json.NewEncoder(w).Encode(map[string]any{"torrents": f.entries[from:to], "total": len(f.entries)})
		case "/api/arr/reacquire":
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			f.reacquire = append(f.reacquire, body)
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`{"id":"job"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// fakeTorBox serves /api/torrents/mylist, a page of up to 1000 from offset,
// as TorBox does; gone are hashes it lists with no files, and missing are
// those it doesn't list.
func fakeTorBox(t *testing.T, key string, n int, gone, missing map[int]bool) (url string, asked *int) {
	t.Helper()
	asked = new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key || r.URL.Path != "/api/torrents/mylist" || r.URL.Query().Get("bypass_cache") != "true" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		*asked++
		var offset int
		fmt.Sscan(r.URL.Query().Get("offset"), &offset)
		data := []map[string]any{}
		for i := offset; i < n && len(data) < 1000; i++ {
			if missing[i] {
				continue
			}
			data = append(data, map[string]any{"hash": fmt.Sprintf("hash%03d", i), "download_present": !gone[i]})
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	}))
	t.Cleanup(srv.Close)
	return srv.URL, asked
}

func TestReportKept(t *testing.T) {
	path := CheckPath(t.TempDir())
	if LoadReport(path) != nil {
		t.Fatal("a report before any check")
	}
	at := time.Date(2026, 12, 13, 5, 2, 0, 0, time.UTC)
	if err := SaveReport(path, Report{CheckedAt: at, Links: 9, Playing: 8, Broken: 1, Refetched: 1}); err != nil {
		t.Fatal(err)
	}
	if r := LoadReport(path); r == nil || !r.CheckedAt.Equal(at) || r.Playing != 8 || r.Refetched != 1 {
		t.Fatalf("%+v", r)
	}
	if filepath.Base(path) != "links-check.json" {
		t.Fatal(path)
	}
}

func TestReadAddsWhatTorBoxIsGetting(t *testing.T) {
	dx := &fakeDecypharr{states: map[string]int{"downloading": 4, "error": 1}}
	url := dx.serve(t, "tok")
	at := time.Date(2026, 12, 13, 5, 2, 0, 0, time.UTC)
	next := time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC)
	st := Read(context.Background(), nil, url, "tok", &Report{CheckedAt: at, Playing: 1104, Broken: 3, Refetched: 3}, true, next)
	if !st.Reached || st.Playing != 1104 || st.Broken != 3 || st.Refetching != 3 || st.Fetching != 4 || st.Failed != 1 || !st.CheckedAt.Equal(at) || !st.NextCheck.Equal(next) {
		t.Fatalf("%+v", st)
	}
	if st.Words != "1 failed" || !st.Warn {
		t.Fatalf("words %q %v", st.Words, st.Warn)
	}
	for _, tc := range []struct{ url, token, problem, words string }{
		{url, "", ErrNoToken.Error(), "No sign-in token"},
		{url, "wrong", "Decypharr turned down the sign-in token in Sign-in details", "Not answering"},
		{"http://127.0.0.1:1", "tok", "Decypharr isn't answering", "Not answering"},
	} {
		st := Read(context.Background(), &http.Client{Timeout: time.Second}, tc.url, tc.token, nil, true, time.Time{})
		if st.Reached || st.Problem != tc.problem || st.Words != tc.words || !st.Warn || st.NextCheck != nil {
			t.Errorf("token %q at %s: %+v", tc.token, tc.url, st)
		}
	}
}

func TestWords(t *testing.T) {
	at := time.Now()
	for _, tc := range []struct {
		st    Status
		words string
		warn  bool
	}{
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10}, "Playing", false},
		{Status{Reached: true, CheckOn: true}, "Not checked yet", false},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at}, "No links yet", false},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10, Broken: 1}, "1 broken", true},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10, Broken: 2, Refetching: 2}, "2 fetching again", false},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10, Broken: 20, Held: "20 at once"}, "Check held", true},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10, Failed: 2}, "2 failed", true},
		{Status{Reached: true, CheckOn: false, Playing: 10}, "Not checked", true},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10, Fetching: 1}, "1 on its way", false},
		{Status{Reached: true, CheckOn: true, CheckedAt: &at, Playing: 10, Fetching: 3}, "3 on their way", false},
	} {
		if w, warn := Words(tc.st); w != tc.words || warn != tc.warn {
			t.Errorf("%+v: %q %v, want %q %v", tc.st, w, warn, tc.words, tc.warn)
		}
	}
}

// Sunday at 05:00 in the computer's time zone; due once a week.
func TestWeeklyAtSundayFive(t *testing.T) {
	loc := time.FixedZone("EST", -5*3600)
	sat := time.Date(2026, 12, 19, 22, 0, 0, 0, loc)
	sun5 := time.Date(2026, 12, 20, 5, 0, 0, 0, loc)
	if n := NextCheck(sat, false); !n.Equal(sun5) {
		t.Fatalf("next after Saturday night: %v", n)
	}
	if n := NextCheck(sun5, false); !n.Equal(sun5.AddDate(0, 0, 7)) {
		t.Fatalf("next at Sunday 05:00: %v", n)
	}
	if Due(sat, time.Time{}.Add(time.Hour), false) != true {
		t.Fatal("never checked, yet not due")
	}
	if Due(sat, sat.Add(-time.Hour), false) {
		t.Fatal("due again before Sunday")
	}
	if !Due(sun5.Add(time.Minute), sat, false) {
		t.Fatal("not due on Sunday after 05:00")
	}
	if Due(sun5.Add(2*time.Hour), sun5.Add(time.Minute), false) {
		t.Fatal("due twice on one Sunday")
	}
}

// Every day at 05:00 where what is gone is renewed.
func TestDailyAtFive(t *testing.T) {
	loc := time.FixedZone("EST", -5*3600)
	wed5 := time.Date(2026, 12, 23, 5, 0, 0, 0, loc)
	if n := NextCheck(wed5.Add(-time.Hour), true); !n.Equal(wed5) {
		t.Fatalf("next before 05:00: %v", n)
	}
	if n := NextCheck(wed5, true); !n.Equal(wed5.AddDate(0, 0, 1)) {
		t.Fatalf("next at 05:00: %v", n)
	}
	for _, c := range []struct {
		now, last time.Time
		want      bool
	}{
		{wed5.Add(time.Minute), wed5.Add(-24 * time.Hour), true},
		{wed5.Add(-time.Minute), wed5.Add(-20 * time.Hour), false},
		{wed5.Add(3 * time.Hour), wed5.Add(time.Minute), false},
	} {
		if got := Due(c.now, c.last, true); got != c.want {
			t.Errorf("at %v, last %v: due %v", c.now, c.last, got)
		}
	}
}
