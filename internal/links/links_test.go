package links

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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

func release(i int, files ...string) map[string]any {
	fs := map[string]any{}
	for _, f := range files {
		fs[f] = map[string]any{"id": "f-" + f, "name": f}
	}
	return map[string]any{"info_hash": fmt.Sprintf("HASH%03d", i), "name": fmt.Sprintf("Release %03d", i), "protocol": "torrent", "is_complete": true, "files": fs}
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

func releases(n int) []map[string]any {
	out := []map[string]any{}
	for i := 0; i < n; i++ {
		out = append(out, release(i, "E01.mkv"))
	}
	return out
}

// TorBox's list is read fresh each check, and matched by hash whatever its
// case; a release it no longer has, or no longer lists, is fetched again
// through Decypharr, every file of it.
func TestCheckFetchesAgainWhatTorBoxDropped(t *testing.T) {
	dx := &fakeDecypharr{entries: releases(250)}
	dx.entries[7] = release(7, "S01E01.mkv", "S01E02.mkv")
	dx.entries = append(dx.entries, map[string]any{"info_hash": "BUSY", "name": "Still getting", "protocol": "torrent", "is_complete": false})
	tb, asked := fakeTorBox(t, "tbkey", 250, map[int]bool{7: true}, map[int]bool{42: true})
	c := Checker{Decypharr: dx.serve(t, "dtok"), Token: "dtok", TorBox: tb, TorBoxKey: "tbkey"}
	r, err := c.Check(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Links != 250 || r.Playing != 248 || r.Broken != 2 || r.Refetched != 2 || r.Held != "" {
		t.Fatalf("%+v", r)
	}
	if len(dx.reacquire) != 3 || dx.reacquire[0]["entryId"] != "HASH007" || dx.reacquire[0]["fileId"] != "f-S01E01.mkv" || dx.reacquire[1]["fileId"] != "f-S01E02.mkv" ||
		dx.reacquire[2]["entryId"] != "HASH042" || dx.reacquire[0]["cause"] != "repair" {
		t.Fatalf("fetched again: %v", dx.reacquire)
	}
	first := *asked
	if _, err := c.Check(context.Background(), true); err != nil || first == 0 || *asked != 2*first {
		t.Fatalf("TorBox's list asked %d times by the first check, %d by both (%v): each check must read it afresh", first, *asked, err)
	}
}

// The guard: TorBox listing nothing, or more gone at once than an outage
// would explain, fetches none again; a preview fetches none either.
func TestCheckHoldsBackWhenTorBoxLooksInTrouble(t *testing.T) {
	for _, tc := range []struct {
		name   string
		n      int
		gone   map[int]bool
		apply  bool
		broken int
		held   string
	}{
		{"an empty list", 0, nil, true, 120, "TorBox listed nothing"},
		{"too many at once", 120, map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 9: true, 10: true, 11: true, 12: true, 13: true}, true, 13, "13 at once: TorBox may be in trouble"},
		{"a preview", 120, map[int]bool{1: true}, false, 1, ""},
	} {
		dx := &fakeDecypharr{entries: releases(120)}
		tb, _ := fakeTorBox(t, "tbkey", tc.n, tc.gone, nil)
		r, err := Checker{Decypharr: dx.serve(t, "dtok"), Token: "dtok", TorBox: tb, TorBoxKey: "tbkey"}.Check(context.Background(), tc.apply)
		if err != nil || r.Broken != tc.broken || r.Held != tc.held || r.Refetched != 0 || len(dx.reacquire) != 0 {
			t.Errorf("%s: %+v, %v, fetched again %v", tc.name, r, err, dx.reacquire)
		}
	}
	if g := Guard(40); g != 5 {
		t.Errorf("Guard(40) = %d, want at least 5", g)
	}
}

// Never more than Max releases in one check.
func TestCheckFetchesAFewAtATime(t *testing.T) {
	dx := &fakeDecypharr{entries: releases(200)}
	gone := map[int]bool{}
	for i := 0; i < 12; i++ {
		gone[i*3] = true
	}
	tb, _ := fakeTorBox(t, "tbkey", 200, gone, nil)
	r, err := Checker{Decypharr: dx.serve(t, "dtok"), Token: "dtok", TorBox: tb, TorBoxKey: "tbkey"}.Check(context.Background(), true)
	if err != nil || r.Broken != 12 || r.Refetched != Max || len(dx.reacquire) != Max {
		t.Fatalf("%+v, %v, %d asked", r, err, len(dx.reacquire))
	}
}

// Without a key, or with one refused, the check says so in words, and
// never with the key in it.
func TestCheckSaysWhatStopsIt(t *testing.T) {
	dx := &fakeDecypharr{entries: releases(3)}
	dxURL := dx.serve(t, "dtok")
	tb, _ := fakeTorBox(t, "tbkey", 3, nil, nil)
	for _, tc := range []struct {
		c    Checker
		want string
	}{
		{Checker{Decypharr: dxURL, TorBox: tb, TorBoxKey: "tbkey"}, ErrNoToken.Error()},
		{Checker{Decypharr: dxURL, Token: "dtok", TorBox: tb}, "no TorBox key in Sign-in details"},
		{Checker{Decypharr: dxURL, Token: "dtok", TorBox: tb, TorBoxKey: "secret-wrong"}, "TorBox turned down its key in Sign-in details"},
		{Checker{Decypharr: "http://127.0.0.1:1", Token: "dtok", TorBox: tb, TorBoxKey: "tbkey", HTTP: &http.Client{Timeout: time.Second}}, "Decypharr isn't answering"},
	} {
		_, err := tc.c.Check(context.Background(), true)
		if err == nil || err.Error() != tc.want || strings.Contains(err.Error(), "secret-wrong") {
			t.Errorf("%v, want %q", err, tc.want)
		}
	}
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
	if n := NextCheck(sat); !n.Equal(sun5) {
		t.Fatalf("next after Saturday night: %v", n)
	}
	if n := NextCheck(sun5); !n.Equal(sun5.AddDate(0, 0, 7)) {
		t.Fatalf("next at Sunday 05:00: %v", n)
	}
	if Due(sat, time.Time{}.Add(time.Hour)) != true {
		t.Fatal("never checked, yet not due")
	}
	if Due(sat, sat.Add(-time.Hour)) {
		t.Fatal("due again before Sunday")
	}
	if !Due(sun5.Add(time.Minute), sat) {
		t.Fatal("not due on Sunday after 05:00")
	}
	if Due(sun5.Add(2*time.Hour), sun5.Add(time.Minute)) {
		t.Fatal("due twice on one Sunday")
	}
}

// A higher Max (homelab links check --max) fetches more again in one run,
// and the guard still holds whatever Max is.
func TestCheckMaxRaisesTheRunNotTheGuard(t *testing.T) {
	dx := &fakeDecypharr{entries: releases(200)}
	gone := map[int]bool{}
	for i := 0; i < 12; i++ {
		gone[i*3] = true
	}
	tb, _ := fakeTorBox(t, "tbkey", 200, gone, nil)
	r, err := Checker{Decypharr: dx.serve(t, "dtok"), Token: "dtok", TorBox: tb, TorBoxKey: "tbkey", Max: 30}.Check(context.Background(), true)
	if err != nil || r.Refetched != 12 || len(dx.reacquire) != 12 || r.Held != "" {
		t.Fatalf("--max 30, 12 gone of 200: %+v, %v, %d asked", r, err, len(dx.reacquire))
	}

	dx = &fakeDecypharr{entries: releases(120)}
	gone = map[int]bool{}
	for i := 0; i < 13; i++ {
		gone[i] = true
	}
	tb, _ = fakeTorBox(t, "tbkey", 120, gone, nil)
	r, err = Checker{Decypharr: dx.serve(t, "dtok"), Token: "dtok", TorBox: tb, TorBoxKey: "tbkey", Max: 1000}.Check(context.Background(), true)
	if err != nil || r.Held == "" || r.Refetched != 0 || len(dx.reacquire) != 0 {
		t.Fatalf("--max 1000, 13 gone of 120 (guard 12): %+v, %v, %d asked", r, err, len(dx.reacquire))
	}
	tb, _ = fakeTorBox(t, "tbkey", 0, nil, nil)
	if r, _ := (Checker{Decypharr: dx.serve(t, "dtok"), Token: "dtok", TorBox: tb, TorBoxKey: "tbkey", Max: 1000}).Check(context.Background(), true); r.Held != "TorBox listed nothing" || len(dx.reacquire) != 0 {
		t.Fatalf("--max 1000, an empty list: %+v, %d asked", r, len(dx.reacquire))
	}
}
