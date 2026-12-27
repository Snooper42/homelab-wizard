package media

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeShelf is Audiobookshelf 2.38's podcast API as read from a running copy (Dec 3, 2026), and its own check's rules,
// proven there: it looks only for episodes dated after the newest it holds, takes at most 3 a check, and turns
// auto-download off after 24 failed checks in a row. Episodes come newest first, as the feed lists them.
type fakeShelf struct {
	t                       *testing.T
	home, url               string
	now                     time.Time
	feed, held, queue       []map[string]any
	broken                  map[string]bool
	down, auto, lost, empty bool // lost: the podcast itself answers 500
	keep                    int
	added                   time.Time
	asked                   [][]string
	patched                 []string
	said                    []Event
}

func newFakeShelf(t *testing.T) *fakeShelf {
	t.Helper()
	now := time.Now()
	f := &fakeShelf{t: t, home: t.TempDir(), now: now, auto: true, added: now.Add(-30 * 24 * time.Hour), broken: map[string]bool{}}
	t.Setenv("HOME", f.home)
	t.Setenv("USERPROFILE", f.home)
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	t.Cleanup(func() { podNow = time.Now })
	return f
}

// ep adds an episode to the feed, out ago; undated for a negative one.
func (f *fakeShelf) ep(n int, ago time.Duration) map[string]any {
	e := map[string]any{"title": fmt.Sprintf("Episode %d", n), "guid": fmt.Sprintf("g%d", n),
		"enclosure": map[string]any{"url": fmt.Sprintf("http://feed/%d.mp3?a=1&b=2", n), "type": "audio/mpeg"}, "publishedAt": nil}
	if ago >= 0 {
		e["publishedAt"] = f.now.Add(-ago).UnixMilli()
	}
	f.feed = append([]map[string]any{e}, f.feed...)
	return e
}

func date(e map[string]any) int64 { v, _ := e["publishedAt"].(int64); return v }

// check is Audiobookshelf's own hourly check.
func (f *fakeShelf) check() {
	var newest int64
	for _, e := range f.held {
		newest = max(newest, date(e))
	}
	var fresh []map[string]any
	for _, e := range f.feed {
		if date(e) > newest && !f.has(e) && len(fresh) < 3 {
			fresh = append(fresh, e)
		}
	}
	f.got(fresh...)
}

func (f *fakeShelf) has(e map[string]any) bool {
	return slices.ContainsFunc(f.held, func(h map[string]any) bool { return h["guid"] == e["guid"] })
}

func (f *fakeShelf) got(eps ...map[string]any) {
	for _, e := range eps {
		if !f.broken[e["guid"].(string)] && !f.has(e) {
			f.held = append(f.held, e)
		}
	}
}

func (f *fakeShelf) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if got := r.Header.Get("Authorization"); got != "Bearer abs-key" {
		f.t.Errorf("%s %s with %q", r.Method, r.URL, got)
	}
	body, _ := io.ReadAll(r.Body)
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch r.Method + " " + r.URL.Path {
	case "GET /api/libraries":
		answer(map[string]any{"libraries": []any{map[string]any{"id": "L", "mediaType": "podcast"}, map[string]any{"id": "B", "mediaType": "book"}}})
	case "GET /api/libraries/L/items":
		if f.empty {
			answer(map[string]any{"results": []any{}})
			return
		}
		answer(map[string]any{"results": []any{map[string]any{"id": "P"}}})
	case "GET /api/items/P":
		if f.lost {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		answer(map[string]any{"id": "P", "addedAt": f.added.UnixMilli(), "media": map[string]any{"metadata": map[string]any{"title": "Daily",
			"feedUrl": "http://feed/rss"}, "autoDownloadEpisodes": f.auto, "maxEpisodesToKeep": f.keep, "episodes": append([]map[string]any{}, f.held...)}})
	case "POST /api/podcasts/feed":
		if f.down {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		answer(map[string]any{"podcast": map[string]any{"episodes": append([]map[string]any{}, f.feed...)}})
	case "GET /api/podcasts/P/downloads":
		q := []any{}
		for _, e := range f.queue {
			q = append(q, map[string]any{"url": e["enclosure"].(map[string]any)["url"], "guid": e["guid"]})
		}
		answer(map[string]any{"downloads": q})
	case "POST /api/podcasts/P/download-episodes":
		var eps []map[string]any
		if err := json.Unmarshal(body, &eps); err != nil {
			f.t.Errorf("asked with %s: %v", body, err)
		}
		var titles []string
		for _, e := range eps {
			titles = append(titles, e["title"].(string))
			for _, whole := range f.feed { // each goes back as the feed gave it
				if whole["guid"] == e["guid"] {
					if !reflect.DeepEqual(whole["enclosure"], e["enclosure"]) {
						f.t.Errorf("sent back changed: %v, not %v", e, whole)
					}
					f.got(whole)
				}
			}
		}
		f.asked = append(f.asked, titles)
		_, _ = io.WriteString(w, "OK")
	case "PATCH /api/items/P/media":
		f.patched = append(f.patched, string(body))
		f.auto = true
		answer(map[string]any{})
	default:
		f.t.Errorf("not Audiobookshelf's: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeShelf) run(action string, later time.Duration) (Run, error) {
	f.t.Helper()
	podNow = func() time.Time { return f.now.Add(later) }
	f.said = nil
	return Execute(context.Background(), Job{Root: f.t.TempDir(), Kind: "podcasts", Action: action, Env: map[string]string{"AUDIOBOOKSHELF_API_KEY": "abs-key"},
		Settings: map[string]any{"servers": map[string]any{"audiobookshelf": map[string]any{"url": f.url}}},
		Out:      func(ev Event, _ string) { f.said = append(f.said, ev) }})
}

// tend is one run, later after the first; what it came to as JSON says it.
func (f *fakeShelf) tend(later time.Duration) map[string]any {
	f.t.Helper()
	run, err := f.run("tend", later)
	if err != nil || !run.OK {
		f.t.Fatalf("tend: %+v %v", run, err)
	}
	return run.Result
}

func (f *fakeShelf) titles() string {
	var out []string
	for _, e := range f.held {
		out = append(out, strings.TrimPrefix(e["title"].(string), "Episode "))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (f *fakeShelf) want(what, got, want string) {
	f.t.Helper()
	if got != want {
		f.t.Errorf("%s: %s, not %s", what, got, want)
	}
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

const day = 24 * time.Hour

func TestPodcastsABurstOfMoreThanThreeAllComes(t *testing.T) {
	f := newFakeShelf(t)
	f.ep(1, 2*time.Hour)
	f.check()
	f.tend(0)
	for n := 2; n < 7; n++ {
		f.ep(n, time.Hour-time.Duration(n)*time.Second)
	}
	f.check() // Audiobookshelf takes the newest three, and never the other two
	f.check()
	f.want("Audiobookshelf alone", f.titles(), "1 4 5 6")
	r := f.tend(time.Minute)
	f.want("fetched", asJSON(r["fetched"]), `[{"episodes":["Episode 3","Episode 2"],"title":"Daily"}]`)
	f.want("held", f.titles(), "1 2 3 4 5 6")
}

func TestPodcastsBackDatedUndatedAndFailedEpisodesCome(t *testing.T) {
	f := newFakeShelf(t)
	f.ep(1, 2*time.Hour)
	f.check()
	f.tend(0)
	f.broken["g2"] = true
	f.ep(2, 3000*time.Second)
	f.ep(3, 2000*time.Second)
	f.check()             // 2 fails, 3 lands
	f.ep(4, 6*time.Hour)  // dated before the newest held
	f.ep(5, -time.Second) // no date
	delete(f.broken, "g2")
	f.check()
	f.want("Audiobookshelf alone never gets 2, 4 or 5", f.titles(), "1 3")
	f.tend(time.Minute)
	f.want("held", f.titles(), "1 2 3 4 5")
}

func TestPodcastsAFailedDownloadIsAskedAgainLaterThenSaid(t *testing.T) {
	f := newFakeShelf(t)
	f.ep(1, 2*time.Hour)
	f.check()
	f.tend(0)
	f.broken["g2"] = true
	f.ep(2, time.Minute)
	f.tend(time.Minute)
	f.tend(2 * time.Minute) // asked a minute ago: not again yet
	f.want("asked", asJSON(f.asked), `[["Episode 2"]]`)
	f.tend(3700 * time.Second)
	f.tend(7400 * time.Second)
	f.want("asked", fmt.Sprint(len(f.asked)), "3")
	r := f.tend(11100 * time.Second) // three tries: said, and asked again once a day
	f.want("behind", asJSON(r["behind"]), `[{"title":"Daily","why":"1 episode won't download"}]`)
	f.want("asked", fmt.Sprint(len(f.asked)), "3")
	delete(f.broken, "g2")
	f.tend(11100*time.Second + day)
	f.want("held", f.titles(), "1 2")
	f.want("behind", asJSON(f.tend(11200*time.Second + day)["behind"]), "[]")
}

func TestPodcastsWhatWasRemovedOrCameBeforeIsntBroughtBack(t *testing.T) {
	f := newFakeShelf(t)
	f.ep(1, 40*day) // before the podcast was added
	f.ep(2, 20*day) // before Library's first look, past its two weeks
	f.ep(3, 3*day)  // a gap in the two weeks before: filled
	f.got(f.ep(4, time.Hour))
	f.tend(0)
	f.want("held", f.titles(), "3 4")
	f.held = slices.DeleteFunc(f.held, func(e map[string]any) bool { return e["guid"] == "g4" }) // someone removed it in Audiobookshelf
	f.want("fetched", asJSON(f.tend(time.Hour)["fetched"]), "[]")
	f.want("held", f.titles(), "3")

	// Audiobookshelf failing for one look doesn't make Library forget it.
	f.lost = true
	f.tend(2 * time.Hour)
	if len(f.said) == 0 || f.said[0].Type != "warn" || !strings.HasPrefix(f.said[0].Text, "Couldn't look at a podcast") {
		t.Errorf("said: %+v", f.said)
	}
	f.lost = false
	f.want("fetched after a failed look", asJSON(f.tend(3 * time.Hour)["fetched"]), "[]")
	f.want("held", f.titles(), "3")
}

func TestPodcastsTheNewestOnlyWhereItKeepsAFew(t *testing.T) {
	f := newFakeShelf(t)
	f.keep = 2
	for n := 1; n < 5; n++ {
		f.ep(n, day-time.Duration(n)*time.Second)
	}
	f.tend(0)
	f.want("held", f.titles(), "3 4")
}

func TestPodcastsAskForTenAtATime(t *testing.T) {
	f := newFakeShelf(t)
	for n := 10; n < 22; n++ {
		f.ep(n, day-time.Duration(n)*time.Second)
	}
	f.tend(0)
	f.want("held", fmt.Sprint(len(f.held)), "10")
	f.tend(time.Minute)
	f.want("held", fmt.Sprint(len(f.held)), "12")
}

func TestPodcastsQueuedIsntAskedTwice(t *testing.T) {
	f := newFakeShelf(t)
	f.tend(0)
	f.queue = []map[string]any{f.ep(1, time.Minute)}
	f.want("fetched", asJSON(f.tend(time.Minute)["fetched"]), "[]")
}

func TestPodcastsAutoDownloadTurnedOffByAFailingFeedGoesBackOn(t *testing.T) {
	f := newFakeShelf(t)
	f.tend(0)
	f.down = true
	f.want("behind", asJSON(f.tend(30 * time.Minute)["behind"]), "[]") // not said for a short while
	f.auto = false                                                     // Audiobookshelf, after 24 failed checks
	r := f.tend(7 * time.Hour)
	f.want("patched", asJSON(f.patched), `["{\"autoDownloadEpisodes\":true}"]`)
	f.want("put back", asJSON(r["put_back"]), `["Daily"]`)
	f.want("behind", asJSON(r["behind"]), `[{"title":"Daily","why":"Feed not answering"}]`)
	f.down = false
	f.want("behind", asJSON(f.tend(8 * time.Hour)["behind"]), "[]")
}

func TestPodcastsTurnedOffWithTheFeedAnsweringIsLeftOff(t *testing.T) {
	f := newFakeShelf(t)
	f.tend(0)
	f.auto = false // the person did
	f.tend(30 * time.Minute)
	f.tend(time.Hour)
	f.want("patched", fmt.Sprint(len(f.patched)), "0")
}

func TestPodcastsStatusChangesNothing(t *testing.T) {
	f := newFakeShelf(t)
	f.ep(1, time.Minute)
	run, err := f.run("status", 0)
	if err != nil || asJSON(run.Result["fetched"]) != `[{"episodes":["Episode 1"],"title":"Daily"}]` {
		t.Errorf("status: %+v %v", run, err)
	}
	if len(f.asked)+len(f.patched) != 0 {
		t.Errorf("asked %v, changed %v", f.asked, f.patched)
	}
	if _, err := os.Stat(PodcastsPath(f.home)); !os.IsNotExist(err) {
		t.Errorf("status kept a record: %v", err)
	}
}

func TestPodcastsWithoutAudiobookshelfSaysSo(t *testing.T) {
	t.Setenv("AUDIOBOOKSHELF_API_KEY", "")
	run, err := Execute(context.Background(), Job{Root: t.TempDir(), Kind: "podcasts", Action: "tend"})
	if err != nil || !run.OK || run.Result["skipped"] != true {
		t.Errorf("%+v %v", run, err)
	}
}

// The record Library kept before (one its Python wrote) is read as it is: nothing removed comes back, and no try is lost.
func TestPodcastsRecordFromBeforeIsKept(t *testing.T) {
	f := newFakeShelf(t)
	f.ep(1, 2*day)
	f.ep(2, day)
	was := fmt.Sprintf(`{"podcasts": {"P": {"title": "Daily", "first": %d.25, "had": ["g1", "http://feed/1.mp3"], "auto": true, "undated": [],
 "tries": {"g2": {"n": 3, "at": %d.5}}}, "GONE": {"title": "Old", "first": 1.5, "had": []}}, "at": 1.5}`, f.now.Add(-5*day).Unix(), f.now.Add(-time.Hour).Unix())
	if err := os.MkdirAll(filepath.Dir(PodcastsPath(f.home)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(PodcastsPath(f.home), []byte(was), 0o600); err != nil {
		t.Fatal(err)
	}
	f.want("behind", asJSON(f.tend(0)["behind"]), `[{"title":"Daily","why":"1 episode won't download"}]`)
	f.want("asked", fmt.Sprint(len(f.asked)), "0")
	kept, _ := os.ReadFile(PodcastsPath(f.home))
	if strings.Contains(string(kept), "GONE") || !strings.Contains(string(kept), `"g1"`) {
		t.Errorf("kept: %s", kept)
	}
	f.empty = true
	f.tend(time.Minute)
	if len(f.said) == 0 || f.said[0].Text != "0 podcasts, all keeping up." {
		t.Errorf("said: %+v", f.said)
	}
}

func TestPodcastsADamagedRecordIsKeptBesideAFreshOne(t *testing.T) {
	f := newFakeShelf(t)
	path := PodcastsPath(f.home)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(`{"podcasts": {`), 0o600)
	f.tend(0)
	if len(f.said) == 0 || f.said[0].Type != "warn" || !strings.Contains(f.said[0].Text, "was damaged") {
		t.Errorf("said: %+v", f.said)
	}
	if old, err := os.ReadFile(strings.TrimSuffix(path, ".json") + ".damaged.json"); err != nil || string(old) != `{"podcasts": {` {
		t.Errorf("beside it: %q %v", old, err)
	}
	var rec podRecord
	if data, err := os.ReadFile(path); err != nil || json.Unmarshal(data, &rec) != nil || rec.Podcasts["P"] == nil {
		t.Errorf("the fresh one: %+v %v", rec, err)
	}
}

// Audiobookshelf stopped: said, with the run marked as failed. Its key is in nothing said.
func TestPodcastsAudiobookshelfNotAnswering(t *testing.T) {
	f := newFakeShelf(t)
	f.url = "http://127.0.0.1:1"
	run, err := f.run("tend", 0)
	if err == nil || run.OK || run.Exit != 1 || !strings.Contains(run.Why, "Audiobookshelf isn't answering at http://127.0.0.1:1") {
		t.Errorf("%+v %v", run, err)
	}
	if strings.Contains(asJSON(f.said)+err.Error(), "abs-key") {
		t.Errorf("the key was said: %v %v", f.said, err)
	}
}

// Stopped part-way, it says so and leaves its record as it was.
func TestPodcastsStopped(t *testing.T) {
	f := newFakeShelf(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run, err := Execute(ctx, Job{Root: t.TempDir(), Kind: "podcasts", Action: "tend", Env: map[string]string{"AUDIOBOOKSHELF_API_KEY": "abs-key"},
		Settings: map[string]any{"servers": map[string]any{"audiobookshelf": map[string]any{"url": f.url}}}})
	if err == nil || run.OK || run.Exit != 130 || !strings.Contains(err.Error(), "stopped") {
		t.Errorf("%+v %v", run, err)
	}
	if _, err := os.Stat(PodcastsPath(f.home)); !os.IsNotExist(err) {
		t.Errorf("a stopped run kept a record: %v", err)
	}
}

// A redirect to anywhere else is refused, so Audiobookshelf's key never leaves it.
func TestPodcastsKeyStaysHome(t *testing.T) {
	asked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) }))
	defer srv.Close()
	if _, err := newPodShelf(srv.URL, "abs-key").podcasts(context.Background()); err == nil || strings.Contains(err.Error(), "abs-key") {
		t.Errorf("followed: %v", err)
	}
	if asked {
		t.Error("the other host was asked")
	}
}
