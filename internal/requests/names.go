package requests

// Seerr's list has numbers and no names. Radarr and Sonarr name everything they have in one answer; what is left Seerr
// is asked for one by one, several at once, what the page shows first before the rest.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	askAtOnce = 6  // asked of Seerr at the same time
	askInOne  = 12 // and kept together, so that the page fills as they come
	// fewNames are asked for one by one, also of those Radarr or Sonarr has: its whole list weighs megabytes.
	fewNames = 6
	nameFor  = 10 * time.Second // Seerr has for one
	restFor  = 5 * time.Minute  // and for all that are left
)

// nameless is one Seerr had no name for: how often, and when it is asked again.
type nameless struct {
	Tries int       `json:"tries"`
	Next  time.Time `json:"next"`
}

// namesAgain is after each time it had none; from the last on the page calls it unknown. TMDB may only be away.
var namesAgain = []time.Duration{time.Minute, 5 * time.Minute, time.Hour}

func (n nameless) unknown() bool { return n.Tries >= len(namesAgain) }

// unnamed is what of the page has no name yet, or no picture that was asked for, as it is shown: first what is on the
// screen as it opens. What isn't shown any more is never asked for.
func unnamed(k kept, best wiring.Best, now time.Time) []Title {
	type at struct {
		t     Title
		later bool
		named bool
	}
	var out []at
	seen := map[string]bool{}
	add := func(t Title, later bool) {
		_, mine := k.Items[t.key()]
		has := k.Titles[t.key()].Title != ""
		if mine || seen[t.key()] || has && !k.Part[t.key()] || now.Before(k.Nameless[t.key()].Next) {
			return
		}
		seen[t.key()] = true
		out = append(out, at{Title{Kind: t.Kind, ID: t.ID}, later, has})
	}
	rs := rows(k, best, now)
	part := func(first int, by func(a, b Row) int, states ...string) {
		of := slices.DeleteFunc(slices.Clone(rs), func(r Row) bool { return !slices.Contains(states, r.State) })
		if by != nil {
			slices.SortStableFunc(of, by)
		}
		for i, r := range of {
			add(r.Title, i >= first)
		}
	}
	soonest := func(a, b time.Time) int {
		if a.IsZero() != b.IsZero() {
			if a.IsZero() {
				return 1
			}
			return -1
		}
		return a.Compare(b)
	}
	part(6, nil, Coming)
	part(3, nil, Arrived)
	part(6, func(a, b Row) int { return soonest(a.Next, b.Next) }, Sending, Approval, Again, Looking, Refused, Nothing)
	part(6, func(a, b Row) int { return soonest(a.Out, b.Out) }, Soon)
	lacks := map[int]bool{}
	for _, m := range missing(k, best, nil, rs) {
		lacks[m.ID] = true
	}
	for _, s := range k.Seen {
		if s.Kind == Show && lacks[s.Arr] {
			add(Title{Kind: s.Kind, ID: s.ID}, true) // for its picture: its name Sonarr's own list has
		}
	}
	rank := func(a at) int {
		switch {
		case !a.later && !a.named:
			return 0
		case !a.later:
			return 1
		case !a.named:
			return 2
		}
		return 3
	}
	slices.SortStableFunc(out, func(a, b at) int { return cmp.Compare(rank(a), rank(b)) })
	ts := make([]Title, len(out))
	for i := range out {
		ts[i] = out[i].t
	}
	return ts
}

// arrTitle is a film at Radarr, or a show at Sonarr.
type arrTitle struct {
	ID     int    `json:"id"`
	TMDB   int    `json:"tmdbId"`
	Title  string `json:"title"`
	Year   int    `json:"year"`
	Images []struct {
		Kind string `json:"coverType"`
		At   string `json:"remoteUrl"`
	} `json:"images"`
}

// poster is its picture's name at TMDB; "" for one from elsewhere (Sonarr's are TheTVDB's).
func (t arrTitle) poster() string {
	for _, i := range t.Images {
		if u, err := url.Parse(i.At); err == nil && i.Kind == "poster" && u.Hostname() == "image.tmdb.org" {
			if name := u.Path[strings.LastIndex(u.Path, "/")+1:]; posterName.MatchString("/" + name) {
				return "/" + name
			}
		}
	}
	return ""
}

// each reads a list one at a time: Radarr's whole one is never held.
func (a app) each(ctx context.Context, path string, one func(arrTitle)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.url, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", a.key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return status(resp.StatusCode)
	}
	d := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, most))
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return errors.New("not a list")
	}
	for d.More() {
		var t arrTitle
		if err := d.Decode(&t); err != nil {
			return err
		}
		one(t)
	}
	return nil
}

// fromArr names what Radarr and Sonarr have. Each is asked for its list only when more than a few have no name, and
// not again for those it didn't have.
func fromArr(ctx context.Context, root string, a apps, k kept, list []seen) map[string]Title {
	out := map[string]Title{}
	r := readingOf(root)
	for _, of := range []struct {
		app
		kind, path string
	}{{a.radarr, Film, "/api/v3/movie"}, {a.sonarr, Show, "/api/v3/series"}} {
		want := map[int]seen{}
		r.mu.Lock()
		for _, s := range list {
			_, mine := k.Items[s.key()]
			if s.Kind == of.kind && s.Arr != 0 && !mine && k.Titles[s.key()].Title == "" && !r.sought[s.key()] {
				want[s.Arr] = s
			}
		}
		r.mu.Unlock()
		if len(want) <= fewNames || !of.ready() {
			continue
		}
		err := of.each(ctx, of.path, func(t arrTitle) {
			if s, ok := want[t.ID]; ok && t.Title != "" && (t.TMDB == 0 || t.TMDB == s.ID) {
				out[s.key()] = Title{Kind: s.Kind, ID: s.ID, Title: t.Title, Year: t.Year, Poster: t.poster()}
			}
		})
		if err != nil {
			continue // starting, or cut off: what it did say is kept
		}
		r.mu.Lock()
		if r.sought == nil {
			r.sought = map[string]bool{}
		}
		for _, s := range want {
			r.sought[s.key()] = true
		}
		r.mu.Unlock()
	}
	return out
}

// fromSeerr names up to most of what is left, a few together, and keeps each few as they come.
func fromSeerr(ctx context.Context, root string, seerr app, most int) error {
	best := wiring.LoadBest(wiring.BestPath(root))
	todo := unnamed(load(root), best, time.Now())
	for some := range slices.Chunk(todo[:min(most, len(todo))], askInOne) {
		got, errs := make([]Title, len(some)), make([]error, len(some))
		var all sync.WaitGroup
		places := make(chan struct{}, askAtOnce)
		for i, t := range some {
			places <- struct{}{}
			all.Go(func() {
				defer func() { <-places }()
				got[i], errs[i] = nameOf(ctx, seerr, t)
			})
		}
		all.Wait()
		now := time.Now().UTC()
		var away error
		err := update(root, func(k *kept) {
			away = nil
			for i, t := range some {
				key := t.key()
				var no status
				switch {
				case errs[i] == nil:
					k.Titles[key] = got[i]
					delete(k.Part, key)
					delete(k.Nameless, key)
				case errors.As(errs[i], &no):
					if k.Titles[key].Title != "" {
						delete(k.Part, key) // it has a name; a picture isn't worth asking on for
						continue
					}
					n := k.Nameless[key]
					n.Next = now.Add(namesAgain[min(n.Tries, len(namesAgain)-1)])
					n.Tries = min(n.Tries+1, len(namesAgain))
					k.Nameless[key] = n
				default:
					away = errs[i]
				}
			}
		})
		if err = cmp.Or(err, away); err != nil {
			return err // it doesn't answer: the next reading goes on
		}
	}
	return nil
}

// nameOf asks Seerr for one.
func nameOf(ctx context.Context, seerr app, t Title) (Title, error) {
	ctx, cancel := context.WithTimeout(ctx, nameFor)
	defer cancel()
	var d struct {
		Title  string `json:"title"`
		Name   string `json:"name"`
		Out    string `json:"releaseDate"`
		Air    string `json:"firstAirDate"`
		Poster string `json:"posterPath"`
	}
	what := map[string]string{Film: "movie", Show: "tv"}[t.Kind]
	if _, err := seerr.ask(ctx, http.MethodGet, "/api/v1/"+what+"/"+strconv.Itoa(t.ID), nil, &d); err != nil {
		return t, err
	}
	name := cmp.Or(d.Title, d.Name)
	if name == "" {
		return t, status(http.StatusNotFound)
	}
	return title(t.Kind, t.ID, name, cmp.Or(d.Out, d.Air), d.Poster), nil
}

// nameRest goes on with what a reading left, by itself, once at a time.
func nameRest(root string, seerr app) {
	r := readingOf(root)
	r.mu.Lock()
	busy := r.naming
	r.naming = true
	r.mu.Unlock()
	if busy {
		return
	}
	handing.Go(func() {
		defer func() { r.mu.Lock(); r.naming = false; r.mu.Unlock() }()
		ctx, cancel := context.WithTimeout(context.Background(), restFor)
		defer cancel()
		_ = fromSeerr(ctx, root, seerr, 1<<20) // else the next reading goes on
	})
}

// fillEvery is between two fills: the page itself asks every few seconds while it is open.
const fillEvery = 10 * time.Minute

// Fill has Seerr's list and every name on the page kept before the page is opened, for the agent: when it starts, as
// after an update, and every fillEvery. No app is started for it.
func Fill(ctx context.Context, root string, a apps, now time.Time) error {
	r := readingOf(root)
	r.mu.Lock()
	due := a.trouble == "" && (r.filled.IsZero() || now.Sub(r.filled) >= fillEvery || now.Before(r.filled))
	if due {
		r.filled = now
	}
	r.mu.Unlock()
	if !due {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := keep(ctx, root, a); err != nil {
		return fmt.Errorf("Seerr: %w", err)
	}
	return fromSeerr(ctx, root, a.seerr, 1<<20)
}
