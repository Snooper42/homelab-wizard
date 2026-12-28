package wiring

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	grabBest = `release {"downloadClientId":5,"guid":"g2","indexerId":4}`
	grabNext = `release {"downloadClientId":5,"guid":"g1","indexerId":4}`
)

func hash(n string) string { return strings.Repeat(n, 40) }

// One release TorBox won't take doesn't keep a film away: it's tried twice,
// then another is sent, and only as that one went through is the first set aside.
func TestBestTakesAnotherForOneRefused(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.episodes, h.refuse, h.refused = `{}`, 500, map[string]bool{"g2": true}
	if _, err := h.round(t, b, now, "1", "2"); err == nil || slices.Contains(h.told, grabNext) || len(b.Bad) != 0 {
		t.Fatalf("once may be bad luck: %q %v", h.told, b.Bad)
	}
	r, err := h.round(t, b, now.Add(time.Minute), "1", "2")
	if err != nil || !slices.Equal(grabs(h.told), []string{grabBest, grabNext}) || len(r.Sent) != 1 || r.Sent[0].Hash != hash("1") {
		t.Fatalf("%q %+v, %v", h.told, r, err)
	}
	if b.Bad[hash("2")].IsZero() || len(b.Refused) != 0 || b.Titles["film-7"].Turned != 0 {
		t.Errorf("%+v", b)
	}
}

// With everything refused nothing is blamed, it rests between tries, no
// title waits for hours, and once Decypharr is back the best one is sent.
func TestBestSitsOutAnOutage(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.episodes, h.refuse = `{}`, 502
	f := LoadFiled("nowhere")
	for end := at.Add(12 * time.Hour); at.Before(end); at = at.Add(time.Minute) {
		_, _ = h.round(t, b, at, "1", "2")
		if len(b.Bad) != 0 || len(b.Sent) >= bestAnHour {
			t.Fatalf("bad %v, sent %d", b.Bad, len(b.Sent))
		}
	}
	if next := b.Titles["film-7"].Next.Sub(at); next > 30*time.Minute {
		t.Fatalf("looked for again in %v", next)
	}
	if n := b.NotArriving(f, at); n != 1 {
		t.Errorf("%d not arriving", n)
	}
	h.refuse = 0
	at = at.Add(30 * time.Minute)
	if _, err := h.round(t, b, at, "1", "2"); err != nil || !slices.Equal(grabs(h.told), []string{grabBest}) || b.NotArriving(f, at) != 0 {
		t.Fatalf("back: %q, %v", h.told, err)
	}
}

// Several refused in a row: nothing more is sent for a few minutes.
func TestBestRestsWhenNothingIsTaken(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	b.Refused[hash("8")], b.Refused[hash("9")] = now, now
	h.refuse = 500
	if _, err := h.round(t, b, now, "1", "2", "3"); err == nil {
		t.Fatal("no error")
	}
	if r, err := h.round(t, b, now.Add(4*time.Minute), "3"); err != nil || len(h.told) != 0 || r.Later != 2 {
		t.Fatalf("no rest: %q %+v", h.told, r)
	}
	if _, _ = h.round(t, b, now.Add(restAfter), "3"); len(h.told) == 0 {
		t.Error("never again")
	}
}

// A search while a site rests says little: the title is looked for again
// within the hour, and the library leaves the site to requests.
func TestBestWaitsOutASearchSite(t *testing.T) {
	now := time.Now()
	for health, want := range map[string]time.Duration{`[{"source":"IndexerStatusCheck"}]`: limitedWait, `[{"source":"IndexerLongTermStatusCheck"}]`: 24 * time.Hour} {
		h, b := newBestHomelab(t), on()
		h.films, h.health = `[]`, health
		b.Titles["season-3-2"] = BestTry{Looks: 6}
		if _, err := h.round(t, b, now); err != nil || b.Titles["season-3-2"].Next.Sub(now) != want {
			t.Errorf("%s: %v, %v", health, b.Titles["season-3-2"].Next.Sub(now), err)
		}
		h.episodes, h.films = `{}`, webFilm
		if r, _ := h.round(t, b, now, "2"); (r.Bettered == 1) != (want != limitedWait) {
			t.Errorf("%s: the library: %+v", health, r)
		}
		h.w.Gone, h.w.GoneAt = []string{"/movies/Film/Film.strm"}, now.Add(-time.Minute)
		b.Looked = map[string]Look{}
		if r, _ := h.round(t, b, now, "2"); r.Bettered != 1 {
			t.Errorf("%s: a link that no longer plays waited: %+v", health, r)
		}
	}
}

// A release Sonarr knows no show for is sent with what it is.
func TestBestSendsWhatSonarrCantPlace(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films = `[]`
	h.episodes = `{"totalRecords":1,"records":[{"id":21,"seriesId":3,"seasonNumber":1,"series":{"title":"Harry Potter (2026)"}}]}`
	h.known = `[{"id":21,"seasonNumber":1,"episodeNumber":1,"airDateUtc":"2026-12-25T00:00:00Z"}]`
	h.tv = `[` + strings.Replace(bestRelease("4", "WEBDL-2160p", 2160, `"seriesTitle":"Harry Potter","seasonNumber":1,"episodeNumbers":[1],"publishDate":"2026-12-25T02:00:00Z","languages":[{"id":1,"name":"English"}]`), `"rejections":[`, `"rejections":["Unknown Series",`, 1) + `]`
	r, err := h.round(t, b, now, "4")
	want := `release {"downloadClientId":5,"episodeIds":[21],"guid":"g4","indexerId":4,"languages":[{"id":1,"name":"English"}],"quality":{"quality":{"name":"WEBDL-2160p","resolution":2160}},"seriesId":3,"shouldOverride":true}`
	if err != nil || len(r.Sent) != 1 || !slices.Contains(h.told, want) {
		t.Fatalf("%q, %v", h.told, err)
	}
	if s := b.Swaps[hash("4")]; s.ID != 3 || !slices.Equal(s.IDs, []int{21}) {
		t.Errorf("%+v", s)
	}
}

// Two seasons that only a run of the whole show fills: it's sent once, for
// both, and sent again only when nothing of it was filed.
func TestBestSendsAPackOnceForTwoSeasons(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films = `[]`
	h.episodes = `{"totalRecords":2,"records":[{"id":11,"seriesId":3,"seasonNumber":1,"series":{"title":"Show"}},{"id":71,"seriesId":3,"seasonNumber":7,"series":{"title":"Show"}}]}`
	h.known = `[{"id":11,"seasonNumber":1,"episodeNumber":1},{"id":41,"seasonNumber":4,"episodeNumber":1},{"id":71,"seasonNumber":7,"episodeNumber":1}]`
	h.tv = `[` + strings.NewReplacer(`"rejections":[`, `"rejections":["Multi-season releases are not supported","Wrong season",`, `"title":"r4"`, `"title":"Show.S01-S09.1080p.WEB-DL"`).
		Replace(bestRelease("4", "WEBDL-1080p", 1080, `"mappedSeriesId":3,"seasonNumber":1,"mappedEpisodeInfo":[{"id":11}]`)) + `]`
	r, err := h.round(t, b, now, "4")
	sent := grabs(h.told)
	if err != nil || len(sent) != 1 || !strings.Contains(sent[0], `"downloadClientId":5`) || !strings.Contains(sent[0], `"shouldOverride":true`) || len(r.Sent) != 2 || len(b.Sent) != 1 {
		t.Fatalf("%q %+v, %v", h.told, r, err)
	}
	ids := slices.Sorted(slices.Values(b.Swaps[hash("4")].IDs))
	if !slices.Equal(ids, []int{11, 71}) {
		t.Errorf("it is for %v", ids)
	}
	if _, err := h.round(t, b, now.Add(bestFiling+time.Second), "4"); err != nil || len(grabs(h.told)) > 1 {
		t.Errorf("%q, %v", h.told, err)
	}
}

// What is just out goes before the rest of the library and is looked at
// again within hours; two weeks on it's once a month, as the rest.
func TestLibraryLooksSoonAtWhatIsJustOut(t *testing.T) {
	h, now := newBestHomelab(t), time.Now()
	h.films, h.episodes = webFilm, `{}`
	h.shows = fmt.Sprintf(`[{"id":3,"title":"Show","path":"/tv/Show","previousAiring":%q}]`, now.Add(-24*time.Hour).UTC().Format(time.RFC3339))
	file := func(id int) string {
		return fmt.Sprintf(`{"id":%d,"path":"/tv/Show/%d.strm","quality":{"quality":{"name":"HDTV-1080p","resolution":1080}}}`, id, id)
	}
	h.files = "[" + file(1) + "," + file(2) + "]"
	h.known = fmt.Sprintf(`[{"id":21,"episodeFileId":1,"seasonNumber":2,"episodeNumber":1,"airDateUtc":%q},{"id":22,"episodeFileId":2,"seasonNumber":2,"episodeNumber":2,"airDateUtc":%q}]`,
		now.Add(-90*24*time.Hour).UTC().Format(time.RFC3339), now.Add(-24*time.Hour).UTC().Format(time.RFC3339))
	b := on()
	looked := func(at time.Time) string {
		if r, err := h.round(t, b, at); err != nil || r.Bettered == 0 {
			return fmt.Sprint(err)
		}
		return h.told[0]
	}
	const show, film = "search seriesId=3&seasonNumber=2", "search movieId=7"
	if got := looked(now); got != show || b.Looked["new-season-3-2"].At.IsZero() {
		t.Fatalf("first: %s", got)
	}
	if got := looked(now.Add(time.Minute)); got != film {
		t.Fatalf("then: %s", got)
	}
	if got := looked(now.Add(2 * time.Minute)); got != show || b.Looked["season-3-2"].At.IsZero() {
		t.Fatalf("the season's older episode: %s", got)
	}
	if got := looked(now.Add(time.Hour)); got != "<nil>" {
		t.Fatalf("again too soon: %s", got)
	}
	if got := looked(now.Add(freshEvery + time.Minute)); got != show {
		t.Fatalf("hours later: %s", got)
	}
	// The same for a film, by when it can be streamed or bought.
	h.films = strings.Replace(webFilm, `"id":7,`, fmt.Sprintf(`"id":7,"digitalRelease":%q,`, now.Add(-24*time.Hour).UTC().Format(time.RFC3339)), 1)
	h.shows, b = `[]`, on()
	for _, c := range []struct {
		after time.Duration
		want  string
	}{{0, film}, {time.Hour, "<nil>"}, {freshEvery, film}, {14 * 24 * time.Hour, "<nil>"}} {
		if got := looked(now.Add(c.after)); got != c.want {
			t.Fatalf("a film after %v: %s", c.after, got)
		}
	}
}

// Look now makes what's missing due at once, once, and leaves what's coming.
func TestLookAgain(t *testing.T) {
	p, later := BestPath(t.TempDir()), time.Now().Add(time.Hour)
	b := on()
	b.Titles["a"], b.Titles["b"] = BestTry{Looks: 7, Next: later}, BestTry{Looks: 1, Next: later, Sent: []string{"x"}}
	if b.TakeAgain(p); !b.Titles["a"].Next.Equal(later) {
		t.Fatal("unasked")
	}
	if err := AskAgain(p); err != nil || !Asked(p) {
		t.Fatal(err)
	}
	b.TakeAgain(p)
	if a := b.Titles["a"]; a.Looks != 0 || !a.Next.IsZero() || !b.Titles["b"].Next.Equal(later) || Asked(p) {
		t.Errorf("%+v", b.Titles)
	}
}

// The library's better copy refused two days running gives way to the next.
func TestLibraryTakesAnotherForOneRefused(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films, h.episodes = strings.NewReplacer("WEBDL-1080p", "HDTV-720p", "1080", "720").Replace(webFilm), `{}`
	h.refuse, h.refused = 500, map[string]bool{"g2": true}
	if r, err := h.round(t, b, now, "1", "2"); err == nil || len(r.Sent) != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
	if r, err := h.round(t, b, now.Add(dayApart+time.Minute), "1", "2"); err != nil || len(r.Sent) != 1 || r.Sent[0].Hash != hash("1") {
		t.Fatalf("a day later: %+v %q, %v", r, h.told, err)
	}
}

// What's asked for and not out yet is said, the soonest first, and never looked for.
func TestBestSaysWhatIsNotOutYet(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now().UTC().Truncate(time.Second)
	in := func(days int) string { return now.Add(time.Duration(days) * 24 * time.Hour).Format(time.RFC3339) }
	h.films = fmt.Sprintf(`[{"id":1,"title":"No date","monitored":true},{"id":2,"title":"Film","monitored":true,"digitalRelease":%q,"physicalRelease":%q},{"id":3,"title":"Not asked for"}]`, in(9), in(40))
	h.shows = fmt.Sprintf(`[{"id":3,"title":"New","monitored":true,"nextAiring":%q},{"id":4,"title":"Running","monitored":true,"previousAiring":%q,"nextAiring":%q}]`, in(3), in(-3), in(4))
	h.episodes = `{}`
	if r, err := h.round(t, b, now); err != nil || r.Wanted != 0 || len(h.told) != 0 {
		t.Fatalf("%+v %q, %v", r, h.told, err)
	}
	got := b.Status(true).Status.Unreleased
	if len(got) != 3 || got[0].Name != "New" || got[0].App != "sonarr" || got[1].Name != "Film" || !got[1].Out.Equal(now.Add(9*24*time.Hour)) || got[2].Name != "No date" || !got[2].Out.IsZero() {
		t.Errorf("%+v", got)
	}
}

// A title still missing says what keeps it, and one on its way nothing.
func TestBestSaysWhy(t *testing.T) {
	now := time.Now()
	for want, c := range map[string]struct {
		set   func(*bestHomelab)
		ready []string
	}{
		WhyNone:     {func(h *bestHomelab) { h.tv = `[]` }, nil},
		WhyNotReady: {func(h *bestHomelab) { h.health = `[{"source":"IndexerStatusCheck"}]` }, nil},
		WhyResting:  {func(h *bestHomelab) { h.tv, h.health = `[]`, `[{"source":"IndexerStatusCheck"}]` }, nil},
		"":          {func(*bestHomelab) {}, []string{"3"}},
		WhyRefused:  {func(h *bestHomelab) { h.refuse = 502 }, []string{"3"}},
	} {
		h, b := newBestHomelab(t), on()
		h.films = `[]`
		h.episodes = `{"totalRecords":1,"records":[{"id":21,"seriesId":3,"seasonNumber":2,"series":{"title":"Show"}}]}`
		c.set(h)
		if _, err := h.round(t, b, now, c.ready...); (err != nil) != (want == WhyRefused) {
			t.Fatal(err)
		}
		if got := b.Status(true).Status.Waiting; len(got) != 1 || got[0].Why != want || got[0].Coming != (want == "") {
			t.Errorf("want %q: %+v", want, got)
		}
	}
}
