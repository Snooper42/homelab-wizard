package wiring

import (
	"slices"
	"testing"
	"time"
)

// rest takes Radarr and Sonarr away, as when they rest, and gives back what wakes them.
func (b *bestHomelab) rest() (wake func()) {
	up := b.w.Apps
	b.w.Apps = map[string]App{"decypharr": up["decypharr"]}
	return func() { b.w.Apps = up }
}

// The owner's Mac, Dec 2026: every rest forgot what had been looked for, and how often. It is kept, and a wake goes on
// from there; what came meanwhile is still let go.
func TestBestKeepsItsLooksWhileTheAppsRest(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.films = `[{"id":7,"title":"Film","monitored":true,"hasFile":false,"isAvailable":true},{"id":10,"title":"Later","monitored":true,"isAvailable":false}]`
	h.tv = `[]`
	for end := at.Add(2 * time.Hour); at.Before(end); at = at.Add(time.Minute) {
		if _, err := h.round(t, b, at); err != nil {
			t.Fatal(err)
		}
	}
	film, season := b.Titles["film-7"], b.Titles["season-3-2"]
	if film.Looks <= failedLooks || season.Looks <= failedLooks {
		t.Fatalf("two hours of looking: %+v", b.Titles)
	}
	wake := h.rest()
	for range 60 {
		at = at.Add(time.Minute)
		if _, err := h.round(t, b, at); err != nil || len(h.told) != 0 {
			t.Fatalf("asked %q while they rest, %v", h.told, err)
		}
	}
	// Written and read again, as each round does.
	p := BestPath(t.TempDir())
	if err := SaveBest(p, *b); err != nil {
		t.Fatal(err)
	}
	kept := LoadBest(p)
	b = &kept
	if b.Titles["film-7"].Looks != film.Looks || !b.Titles["film-7"].Next.Equal(film.Next) || b.Titles["season-3-2"].Looks != season.Looks {
		t.Fatalf("forgotten while they rested: %+v", b.Titles)
	}
	if len(b.Unreleased) != 1 || b.Unreleased[0].Name != "Later" {
		t.Errorf("what isn't out yet: %+v", b.Unreleased)
	}
	wake()
	if r, err := h.round(t, b, at); err != nil || r.Looked != 0 || r.Wanted != 2 {
		t.Fatalf("a wake began again from the first look: %+v, %v", r, err)
	}
	h.films = `[]`
	if _, err := h.round(t, b, at.Add(time.Minute)); err != nil || len(b.Titles) != 1 || len(b.Unreleased) != 0 {
		t.Fatalf("one that came is still kept: %+v %+v, %v", b.Titles, b.Unreleased, err)
	}
	// An app that is gone for good leaves nothing behind.
	h.rest()
	if _, _ = h.round(t, b, at.Add(keepUnread+time.Hour)); len(b.Titles) != 0 {
		t.Errorf("kept for good: %+v", b.Titles)
	}
}

// Radarr and Sonarr stay up while a look can still find something, and one title nobody has doesn't keep them up.
func TestBestSeeksOnlyWhatCanStillCome(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.films = `[]`
	began := at
	for end := at.Add(24 * time.Hour); at.Before(end) && (at.Equal(began) || b.Seeks(at)); at = at.Add(time.Minute) {
		if _, err := h.round(t, b, at); err != nil { // found, and TorBox has none
			t.Fatal(err)
		}
	}
	if up := at.Sub(began); up < 20*time.Minute || up > 2*time.Hour {
		t.Fatalf("one nobody has kept them up %v", up)
	}
	// Its look of the night counts till it is done, then no more.
	at = b.Titles["season-3-2"].Next
	b.seek([]wanted{{app: "sonarr", key: "season-3-2"}}, map[string]int{}, at)
	if !b.Seeks(at) {
		t.Error("a look that is due doesn't count")
	}
	if r, err := h.round(t, b, at); err != nil || r.Looked != 1 || b.Seeks(at) {
		t.Errorf("after it: %+v, seeks %v, %v", r, b.Seeks(at), err)
	}
	// A new request does, and with the rounds stopped it runs out by itself.
	h.films = `[{"id":7,"monitored":true,"hasFile":false,"isAvailable":true}]`
	if _, err := h.round(t, b, at.Add(time.Minute), "2"); err != nil || !b.Seeks(at.Add(2*time.Minute)) {
		t.Errorf("a copy on its way doesn't count: %+v, %v", b.Titles, err)
	}
	if b.Seeks(at.Add(time.Hour)) {
		t.Error("it never runs out")
	}
	b.On = false
	if b.Seeks(at.Add(2 * time.Minute)) {
		t.Error("turned off, it still counts")
	}
}

// Nothing can be sent, or nothing sent gets through: staying up helps nobody.
func TestBestDoesNotSeekInVain(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.noClient = true
	if _, err := h.round(t, b, now); err != nil || b.Seeks(now) {
		t.Errorf("with no Decypharr in Sonarr and Radarr: %v", err)
	}
	for name, c := range map[string]struct {
		try  BestTry
		want bool
	}{
		"sent hours ago":              {BestTry{Looks: 3, Sent: []string{"x"}, Since: now.Add(-sentFor)}, false},
		"more to try, for hours":      {BestTry{Looks: 9, More: true, Since: now.Add(-sentFor)}, false},
		"never looked for":            {BestTry{}, true},
		"sent, late":                  {BestTry{Looks: 9, Sent: []string{"x"}, Never: 1, Next: now.Add(time.Minute)}, true},
		"sent over and over":          {BestTry{Looks: 9, Sent: []string{"x"}, Never: neverMax}, false},
		"refused each time":           {BestTry{Looks: 5, Turned: neverMax, Why: WhyRefused}, false},
		"refused, with another":       {BestTry{Looks: 9, Turned: neverMax, More: true, Why: WhyRefused}, true},
		"TorBox away, the look due":   {BestTry{Looks: 5, Why: WhyNoAnswer}, false},
		"a site resting, and due":     {BestTry{Looks: 5, Why: WhyResting}, false},
		"on no site, not due for now": {BestTry{Looks: 7, Why: WhyNone, Next: now.Add(time.Hour)}, false},
	} {
		if got := c.try.hopeful(now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// At rest nothing arrives, and that says nothing of Decypharr or TorBox.
func TestNotArrivingIsSilentWhileTheAppsRest(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.episodes = `{}`
	if _, err := h.round(t, b, at, "2"); err != nil {
		t.Fatal(err)
	}
	film := b.Titles["film-7"]
	film.Never = neverMax
	b.Titles["film-7"] = film
	f := LoadFiled("nowhere")
	if b.NotArriving(f, at) != 1 {
		t.Fatal("not said while they are up")
	}
	h.rest()
	at = at.Add(time.Hour)
	if _, _ = h.round(t, b, at); len(b.Titles) != 1 || b.NotArriving(f, at) != 0 {
		t.Errorf("said while they rest: %+v", b.Titles)
	}
}

// The owner's Mac, Dec 2026: 12 copies TorBox had, and only the best three were ever tried. Each is, in its turn.
func TestBestGetsPastTheRefusedCopies(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.films = `[]`
	h.refuse, h.refused = 500, map[string]bool{}
	h.tv = "["
	var ready []string
	for i, n := range []string{"1", "2", "3", "4", "5", "6"} {
		if i > 0 {
			h.tv += ","
		}
		h.tv += bestRelease(n, []string{"Remux-2160p", "Bluray-2160p", "WEBDL-2160p", "Bluray-1080p", "WEBDL-1080p", "WEBDL-720p"}[i], []int{2160, 2160, 2160, 1080, 1080, 720}[i], `"mappedEpisodeInfo":[{"id":21},{"id":22},{"id":23}]`)
		ready = append(ready, n)
		h.refused["g"+n] = n != "6"
	}
	h.tv += "]"
	h.w.Filed = &Filed{Done: map[string]time.Time{"OTHER": at}, Tries: map[string]FileTry{}} // others come
	var tried []string
	for end := at.Add(2 * time.Hour); at.Before(end) && len(b.Titles["season-3-2"].Sent) == 0; at = at.Add(time.Minute) {
		_, _ = h.round(t, b, at, ready...)
		tried = append(tried, grabs(h.told)...)
		if !b.Seeks(at) {
			t.Fatalf("they may rest with copies left to try: %q", tried)
		}
	}
	if s := b.Titles["season-3-2"]; !slices.Equal(s.Sent, []string{hash("6")}) || s.More {
		t.Fatalf("tried %q: %+v", tried, s)
	}
}

func TestWaitUntil(t *testing.T) {
	b, now := on(), time.Now()
	night := now.Add(5 * time.Hour)
	b.Titles["film-1"] = BestTry{Next: now}
	b.Titles["film-2"] = BestTry{Next: night.Add(time.Hour)}
	b.Titles["film-3"] = BestTry{Next: now, Sent: []string{"x"}}
	b.WaitUntil(night)
	if !b.Titles["film-1"].Next.Equal(night) || !b.Titles["film-2"].Next.Equal(night.Add(time.Hour)) || !b.Titles["film-3"].Next.Equal(now) {
		t.Errorf("%+v", b.Titles)
	}
}

// A copy that is on its way for good, each round finding it sent and never filed, lets the apps rest all the same.
func TestBestStuckCopyDoesNotSeekForGood(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.films = `[]`
	h.tv = "[" + bestRelease("1", "Remux-2160p", 2160, `"mappedEpisodeInfo":[{"id":21},{"id":22},{"id":23}]`) + "]"
	h.w.Filed = &Filed{Done: map[string]time.Time{}, Tries: map[string]FileTry{}}
	began, up := at, 0
	for ; at.Sub(began) < 20*time.Hour; at = at.Add(time.Minute) {
		delete(b.Bad, hash("1")) // no other rule stops it
		if s := b.Titles["season-3-2"]; s.Never > 0 {
			s.Never = 0
			b.Titles["season-3-2"] = s
		}
		if _, err := h.round(t, b, at, "1"); err != nil {
			t.Fatal(err)
		}
		if b.Seeks(at) {
			up++
		}
	}
	if d := time.Duration(up) * time.Minute; d < 2*time.Hour || d > sentFor+time.Minute {
		t.Errorf("kept them up %v", d)
	}
}

// A season with an episode nobody has, looked for once a day: one that airs is looked for at once, and keeps them up.
func TestBestSeeksWhatJustAired(t *testing.T) {
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.films, h.tv = `[]`, `[]`
	for end := at.Add(9 * time.Hour); at.Before(end); at = at.Add(time.Minute) {
		if _, err := h.round(t, b, at); err != nil {
			t.Fatal(err)
		}
	}
	if b.Seeks(at) || b.Titles["season-3-2"].Next.Sub(at) < time.Hour {
		t.Fatalf("not down to once in a while: %+v", b.Titles)
	}
	wake := h.rest()
	_, _ = h.round(t, b, at)
	wake()
	h.episodes = `{"totalRecords":2,"records":[{"id":21,"seriesId":3,"seasonNumber":2},{"id":24,"seriesId":3,"seasonNumber":2}]}`
	if r, err := h.round(t, b, at.Add(time.Minute)); err != nil || r.Looked != 1 || !b.Seeks(at.Add(time.Minute)) {
		t.Fatalf("the new episode: %+v %+v, %v", r, b.Titles, err)
	}
	// One fewer missing is no news.
	looks := b.Titles["season-3-2"].Looks
	h.episodes = `{"totalRecords":1,"records":[{"id":21,"seriesId":3,"seasonNumber":2}]}`
	if _, err := h.round(t, b, at.Add(time.Minute)); err != nil || b.Titles["season-3-2"].Looks != looks {
		t.Errorf("began again: %+v, %v", b.Titles, err)
	}
}
