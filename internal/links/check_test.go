package links

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// library is n links, one release each ("hash000", "hash001"…), as
// fakeTorBox lists them; a season pack is several links of one release.
func library(n int) []LinkFile {
	var out []LinkFile
	for i := 0; i < n; i++ {
		out = append(out, LinkFile{Path: fmt.Sprintf("/tv/Show %03d/S01E01.strm", i), Hash: fmt.Sprintf("hash%03d", i)})
	}
	return out
}

type refetchLog struct{ files []LinkFile }

func (l *refetchLog) refetch(_ context.Context, files []LinkFile) (int, error) {
	l.files = append(l.files, files...)
	return len(files), nil
}

// The library's links are checked against TorBox's list, read fresh each
// check: a link whose release TorBox no longer has, or no longer lists, is
// fetched again through the apps, every link of that release.
func TestCheckFetchesAgainWhatTorBoxDropped(t *testing.T) {
	lib := library(250)
	lib = append(lib, LinkFile{Path: "/tv/Show 007/S01E02.strm", Hash: "hash007"}) // a pack: two links, one release
	tb, asked := fakeTorBox(t, "tbkey", 250, map[int]bool{7: true}, map[int]bool{42: true})
	log := &refetchLog{}
	c := Checker{Library: lib, TorBox: tb, TorBoxKey: "tbkey", Refetch: log.refetch}
	r, err := c.Check(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Links != 251 || r.Playing != 248 || r.Broken != 3 || r.Refetched != 3 || r.Held != "" {
		t.Fatalf("%+v", r)
	}
	var paths []string
	for _, f := range log.files {
		paths = append(paths, f.Path)
	}
	if strings.Join(paths, "|") != "/tv/Show 007/S01E01.strm|/tv/Show 007/S01E02.strm|/tv/Show 042/S01E01.strm" {
		t.Fatalf("fetched again: %v", paths)
	}
	first := *asked
	if _, err := c.Check(context.Background(), true); err != nil || first == 0 || *asked != 2*first {
		t.Fatalf("TorBox's list asked %d times by the first check, %d by both (%v): each check must read it afresh", first, *asked, err)
	}
}

// The guard: TorBox listing nothing, or more gone at once than an outage
// would explain, fetches none again, whatever Max is; a preview fetches
// none either.
func TestCheckHoldsBackWhenTorBoxLooksInTrouble(t *testing.T) {
	thirteen := map[int]bool{}
	for i := 1; i <= 13; i++ {
		thirteen[i] = true
	}
	for _, tc := range []struct {
		name   string
		n      int
		gone   map[int]bool
		apply  bool
		max    int
		broken int
		held   string
	}{
		{"an empty list", 0, nil, true, 0, 120, "TorBox listed nothing"},
		{"too many at once", 120, thirteen, true, 0, 13, "13 at once: TorBox may be in trouble"},
		{"too many at once, --max 1000", 120, thirteen, true, 1000, 13, "13 at once: TorBox may be in trouble"},
		{"an empty list, --max 1000", 0, nil, true, 1000, 120, "TorBox listed nothing"},
		{"a preview", 120, map[int]bool{1: true}, false, 0, 1, ""},
	} {
		tb, _ := fakeTorBox(t, "tbkey", tc.n, tc.gone, nil)
		log := &refetchLog{}
		r, err := Checker{Library: library(120), TorBox: tb, TorBoxKey: "tbkey", Refetch: log.refetch, Max: tc.max}.Check(context.Background(), tc.apply)
		if err != nil || r.Broken != tc.broken || r.Held != tc.held || r.Refetched != 0 || len(log.files) != 0 {
			t.Errorf("%s: %+v, %v, fetched again %v", tc.name, r, err, log.files)
		}
	}
	if g := Guard(40); g != 5 {
		t.Errorf("Guard(40) = %d, want at least 5", g)
	}
}

// Never more than Max releases in one check; --max raises it for one run.
func TestCheckFetchesAFewAtATime(t *testing.T) {
	gone := map[int]bool{}
	for i := 0; i < 12; i++ {
		gone[i*3] = true
	}
	for _, tc := range []struct{ max, want int }{{0, Max}, {30, 12}} {
		tb, _ := fakeTorBox(t, "tbkey", 200, gone, nil)
		log := &refetchLog{}
		r, err := Checker{Library: library(200), TorBox: tb, TorBoxKey: "tbkey", Refetch: log.refetch, Max: tc.max}.Check(context.Background(), true)
		if err != nil || r.Broken != 12 || r.Refetched != tc.want || len(log.files) != tc.want {
			t.Fatalf("max %d: %+v, %v, %d asked", tc.max, r, err, len(log.files))
		}
	}
}

// Without TorBox's key, or with one refused, or TorBox not answering, the
// check says so in words, and never with the key in it.
func TestCheckSaysWhatStopsIt(t *testing.T) {
	tb, _ := fakeTorBox(t, "tbkey", 3, nil, nil)
	for _, tc := range []struct {
		c    Checker
		want string
	}{
		{Checker{Library: library(3), TorBox: tb}, "no TorBox key in Sign-in details"},
		{Checker{Library: library(3), TorBox: tb, TorBoxKey: "secret-wrong"}, "TorBox turned down its key in Sign-in details"},
		{Checker{Library: library(3), TorBox: "http://127.0.0.1:1", TorBoxKey: "tbkey", HTTP: &http.Client{Timeout: time.Second}}, "TorBox isn't answering"},
	} {
		_, err := tc.c.Check(context.Background(), true)
		if err == nil || err.Error() != tc.want || strings.Contains(err.Error(), "secret-wrong") {
			t.Errorf("%v, want %q", err, tc.want)
		}
	}
}

// The library's links, as the throwaway container prints them: each
// Decypharr link's release, from its /stream/ address; another .strm, a
// file macOS left (._), or a blank line is passed over.
func TestParseLibrary(t *testing.T) {
	h1, h2 := strings.Repeat("ab", 20), strings.Repeat("CD", 20)
	out := "/tv/Show/S01E01.strm\thttps://decypharr.example.net/stream/" + h1 + "/f1/S01E01.mkv?s=sig\n" +
		"/tv/Show/S01E02.strm\thttps://decypharr.example.net/stream/" + h1 + "/f2/S01E02.mkv?s=sig\n" +
		"/movies/Film/Film.strm\thttp://localhost:8283/stream/" + h2 + "/f9/Film%20one.mkv?s=sig\n" +
		"/movies/Other/Other.strm\thttp://example.com/live.m3u8\n" +
		"/tv/Show/._S01E01.strm\thttps://decypharr.example.net/stream/" + h1 + "/f1/x?s=sig\n" +
		"\n"
	got := ParseLibrary([]byte(out))
	if len(got) != 3 || got[0] != (LinkFile{"/tv/Show/S01E01.strm", h1, "S01E01.mkv"}) || got[1].Hash != h1 || got[2] != (LinkFile{"/movies/Film/Film.strm", strings.ToLower(h2), "Film one.mkv"}) {
		t.Fatalf("%+v", got)
	}
}

// With homelab links best on, every link gone is named for it to renew, and
// nothing is deleted, however many.
func TestCheckLeavesTheGoneToRenew(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") != "0" {
			w.Write([]byte(`{"success":true,"data":[]}`))
			return
		}
		w.Write([]byte(`{"success":true,"data":[{"hash":"aa","download_present":true}]}`))
	}))
	defer srv.Close()
	library := []LinkFile{{Path: "/tv/kept.strm", Hash: "aa"}}
	for _, n := range strings.Split("q w e r t y u i o p", " ") {
		library = append(library, LinkFile{Path: "/tv/" + n + ".strm", Hash: n})
	}
	c := Checker{Library: library, TorBox: srv.URL, TorBoxKey: "k", Renew: true, Refetch: func(context.Context, []LinkFile) (int, error) {
		t.Error("a link was deleted")
		return 0, nil
	}}
	r, err := c.Check(context.Background(), true)
	if err != nil || r.Held != "" || len(r.Gone) != 10 || r.Gone[0] != "/tv/e.strm" {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestRenewingUntilAllCouldBeSent(t *testing.T) {
	at := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	var none *Report
	if none.Renewing(at) || (&Report{CheckedAt: at, Broken: 3}).Renewing(at) {
		t.Fatal("renewing with nothing left to renew")
	}
	few, many := &Report{CheckedAt: at, Gone: make([]string, 30)}, &Report{CheckedAt: at, Gone: make([]string, 1481)}
	if !few.Renewing(at.Add(119*time.Minute)) || few.Renewing(at.Add(2*time.Hour)) {
		t.Fatal("30 links take an hour, and one more")
	}
	if !many.Renewing(at.Add(22*time.Hour)) || many.Renewing(at.Add(23*time.Hour)) {
		t.Fatal("a library's worth takes until the next day's check, no longer")
	}
	at = time.Now()
	st := Read(context.Background(), nil, "http://127.0.0.1:0", "", &Report{CheckedAt: at, Links: 5, Playing: 2, Broken: 3, Gone: []string{"a", "b", "c"}}, true, time.Time{})
	if st.Refetching != 3 {
		t.Fatalf("being renewed, yet %d are said to be", st.Refetching)
	}
}
