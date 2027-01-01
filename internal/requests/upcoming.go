package requests

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Upcoming is what airs or comes out in the next two weeks and isn't here, by Sonarr's and Radarr's own calendars,
// whoever asked for it. A show's episodes of one day are one.
type Upcoming struct {
	Kind   string `json:"kind"`
	ID     int    `json:"id"` // Radarr's or Sonarr's number
	Title  string `json:"title"`
	Poster string `json:"poster,omitempty"` // for Poster
	// Day is 2027-01-05, and Time 20:00 for an episode: both by the homelab's clock.
	Day  string `json:"day"`
	Time string `json:"time,omitempty"`
	// Season, its first Episode that day and how many there are.
	Season   int `json:"season,omitempty"`
	Episode  int `json:"episode,omitempty"`
	Episodes int `json:"episodes,omitempty"`
}

const (
	upcomingDays  = 14
	upcomingEvery = time.Hour       // a page in view has them read again
	upcomingAgain = 5 * time.Minute // after one that couldn't be read
	upcomingMost  = 300
)

// calendar is what one of the two apps said last. It stands while that app rests or doesn't answer: it is never woken
// for this.
type calendar struct {
	At    time.Time `json:"at,omitzero"`
	Tried time.Time `json:"tried,omitzero"`
	Rows  []airing  `json:"rows,omitempty"`
}

func (c calendar) due(now time.Time) bool {
	gap := now.Sub(c.Tried)
	return gap < 0 || gap >= upcomingAgain && (c.Tried.After(c.At) || gap >= upcomingEvery)
}

// airing is an episode at its minute, or a film on its day.
type airing struct {
	ID      int       `json:"id"`
	TMDB    int       `json:"tmdb,omitempty"`
	Title   string    `json:"title"`
	Poster  string    `json:"poster,omitempty"`
	At      time.Time `json:"at,omitzero"`
	Day     string    `json:"day,omitempty"`
	Season  int       `json:"season,omitempty"`
	Episode int       `json:"episode,omitempty"`
}

// calendars is data/upcoming.json, by app.
type calendars map[string]calendar

func upcomingPath(root string) string { return filepath.Join(root, "data", "upcoming.json") }

func loadCalendars(root string) calendars {
	c := calendars{}
	b, _ := lockedfile.Read(upcomingPath(root))
	if json.Unmarshal(b, &c) != nil || c == nil {
		return calendars{}
	}
	return c
}

// followUpcoming reads the calendars that are due, beside the page and never before it: the page's next look, seconds
// on, has them.
func followUpcoming(root string, now time.Time) {
	c := loadCalendars(root)
	if !c["sonarr"].due(now) && !c["radarr"].due(now) {
		return
	}
	r := readingOf(root)
	r.mu.Lock()
	busy := r.upcoming
	r.upcoming = true
	r.mu.Unlock()
	if busy {
		return
	}
	handing.Go(func() {
		defer func() { r.mu.Lock(); r.upcoming = false; r.mu.Unlock() }()
		ctx, cancel := context.WithTimeout(context.Background(), readFor)
		defer cancel()
		a := findApps(ctx, root)
		one := func(id string, at app, missing bool, read func(context.Context, app, time.Time) ([]airing, error)) {
			cal := c[id]
			if !cal.due(now) {
				return
			}
			cal.Tried = now
			if missing {
				cal = calendar{At: now, Tried: now}
			} else if at.ready() {
				if rows, err := read(ctx, at, now); err == nil {
					cal = calendar{At: now, Tried: now, Rows: rows[:min(len(rows), upcomingMost)]}
				}
			}
			c[id] = cal
		}
		one("sonarr", a.sonarr, a.noSonarr, episodesAhead)
		one("radarr", a.radarr, a.noRadarr, filmsAhead)
		if b, err := json.Marshal(c); err == nil {
			_ = lockedfile.Update(upcomingPath(root), 0o600, func([]byte) ([]byte, bool) { return append(b, '\n'), true })
		}
	})
}

// ahead is an app's calendar, from a day back (a film's day has no hour) to a day past the last one shown.
func ahead(now time.Time) string {
	q := url.Values{"unmonitored": {"false"}, "start": {now.UTC().AddDate(0, 0, -1).Format(time.RFC3339)}, "end": {now.UTC().AddDate(0, 0, upcomingDays+1).Format(time.RFC3339)}}
	return "/api/v3/calendar?" + q.Encode()
}

func episodesAhead(ctx context.Context, sonarr app, now time.Time) ([]airing, error) {
	var got []struct {
		Show      int       `json:"seriesId"`
		Season    int       `json:"seasonNumber"`
		Number    int       `json:"episodeNumber"`
		Aired     time.Time `json:"airDateUtc"`
		HasFile   bool      `json:"hasFile"`
		Monitored bool      `json:"monitored"`
		Series    struct {
			Title string `json:"title"`
		} `json:"series"`
	}
	if _, err := sonarr.ask(ctx, http.MethodGet, ahead(now)+"&includeSeries=true", nil, &got); err != nil {
		return nil, err
	}
	var out []airing
	for _, e := range got {
		if e.HasFile || !e.Monitored || !e.Aired.After(now) || e.Series.Title == "" {
			continue
		}
		out = append(out, airing{ID: e.Show, Title: e.Series.Title, At: e.Aired.UTC(), Season: e.Season, Episode: e.Number})
	}
	slices.SortStableFunc(out, func(a, b airing) int { return a.At.Compare(b.At) })
	return out, nil
}

// filmsAhead are films by the day they can first be had at home, digital or disc; one that could be had before is
// looked for already. A cinema's day is none.
func filmsAhead(ctx context.Context, radarr app, now time.Time) ([]airing, error) {
	var got []struct {
		arrTitle
		Digital   time.Time `json:"digitalRelease"`
		Physical  time.Time `json:"physicalRelease"`
		HasFile   bool      `json:"hasFile"`
		Monitored bool      `json:"monitored"`
	}
	if _, err := radarr.ask(ctx, http.MethodGet, ahead(now), nil, &got); err != nil {
		return nil, err
	}
	var out []airing
	for _, m := range got {
		first := m.Digital
		if first.IsZero() || !m.Physical.IsZero() && m.Physical.Before(first) {
			first = m.Physical
		}
		if m.HasFile || !m.Monitored || first.IsZero() || m.Title == "" {
			continue
		}
		// TMDB's dates are days, written as midnight UTC: by any other clock they would be the day before.
		out = append(out, airing{ID: m.ID, TMDB: m.TMDB, Title: m.Title, Poster: m.poster(), Day: first.UTC().Format(time.DateOnly)})
	}
	slices.SortStableFunc(out, func(a, b airing) int { return strings.Compare(a.Day, b.Day) })
	return out, nil
}

// clock is the household's time zone.
func clock(root string) *time.Location {
	if tz := core.Env(root)["TZ"]; tz != "" {
		if at, err := time.LoadLocation(tz); err == nil {
			return at
		}
	}
	return time.Local
}

// upcoming is what those say is still to come, by day, with each film once on the page: not one that has a row there.
func upcoming(c calendars, k kept, rows []Row, now time.Time, home *time.Location) []Upcoming {
	now = now.In(home)
	from, to := now.Format(time.DateOnly), now.AddDate(0, 0, upcomingDays-1).Format(time.DateOnly)
	asked := map[int]bool{}
	for _, r := range rows {
		if r.Kind == Film {
			asked[r.ID] = true
		}
	}
	art := map[int]string{}
	for _, s := range k.Seen {
		if s.Kind == Show && s.Arr != 0 {
			art[s.Arr] = cmp.Or(k.Titles[s.key()].Poster, k.Items[s.key()].Poster)
		}
	}
	var out []Upcoming
	at := map[string]int{}
	for _, e := range c["sonarr"].Rows {
		when := e.At.In(home)
		day := when.Format(time.DateOnly)
		if !e.At.After(now) || day > to {
			continue
		}
		key := fmt.Sprintf("%d-%d-%s", e.ID, e.Season, day)
		if i, ok := at[key]; ok {
			out[i].Episodes++
			out[i].Episode = min(out[i].Episode, e.Episode)
			continue
		}
		at[key] = len(out)
		out = append(out, Upcoming{Kind: Show, ID: e.ID, Title: e.Title, Poster: art[e.ID], Day: day, Time: when.Format("15:04"), Season: e.Season, Episode: e.Episode, Episodes: 1})
	}
	for _, m := range c["radarr"].Rows {
		if m.Day >= from && m.Day <= to && !asked[m.TMDB] {
			out = append(out, Upcoming{Kind: Film, ID: m.ID, Title: m.Title, Poster: m.Poster, Day: m.Day})
		}
	}
	slices.SortStableFunc(out, func(a, b Upcoming) int {
		return cmp.Or(strings.Compare(a.Day, b.Day), strings.Compare(a.Time, b.Time), strings.Compare(a.Title, b.Title))
	})
	return out
}
