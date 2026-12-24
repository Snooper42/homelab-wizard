// Complete the set: the films missing from a series some of which are here. Radarr knows each series and which of its
// films have a file; Seerr takes the request, the way one made on its own page goes. Nothing is downloaded from here.

package library

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// TidySets are the series with a film missing, those nearest to complete first.
type TidySets struct {
	Sets []TidySet `json:"sets"`
	// Requests: Seerr is here to take one.
	Requests bool `json:"requests,omitempty"`
}

// TidySet is one series: how many of its films that are out are here, and the ones that aren't.
type TidySet struct {
	Name    string        `json:"name"`
	Have    int           `json:"have"`
	Of      int           `json:"of"`
	Missing []TidySetFilm `json:"missing"`
}

// TidySetFilm is a missing film, by its number at TMDB.
type TidySetFilm struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
	// Asked: it was requested, or Radarr is looking for it.
	Asked bool `json:"asked,omitempty"`
	// State is where one asked for stands: "again" (Seerr couldn't hand it over; it is tried again by itself), "coming"
	// (being downloaded), "none" (looked for, not found yet). Empty: asked for just now, or Radarr rests.
	State string `json:"state,omitempty"`
}

// setsMost is the most Radarr's or Seerr's answer may weigh: a big library's list of films is several MB.
const setsMost = 64 << 20

// setApp is an app asked for this: where it answers, and its key.
type setApp struct{ url, key string }

// setApps are Radarr and Seerr while they run and are set up. A test sets its own.
var setApps = func(ctx context.Context, root string) (radarr, seerr setApp) {
	c, err := core.Catalog(root)
	if err != nil {
		return
	}
	_, containers, err := core.Containers(ctx)
	if err != nil {
		return
	}
	home, _ := os.UserHomeDir()
	apps := wiring.New(c, containers, core.Env(root), home).Apps
	if a, ok := apps["radarr"]; ok {
		radarr = setApp{a.URL, downloads.Key(a.ConfigDir)}
	}
	if a, ok := apps["seerr"]; ok {
		seerr = setApp{a.URL, downloads.SeerrKey(a.ConfigDir)}
	}
	return
}

func (a setApp) ready() bool { return a.url != "" && a.key != "" }

// ask sends one call and reads its answer into out (nil: not read). The status is given back with any error.
func (a setApp) ask(ctx context.Context, method, path string, body, out any) (int, error) {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.url, "/")+path, send)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Api-Key", a.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, fmt.Errorf("answered %d", resp.StatusCode)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, setsMost)).Decode(out)
}

// keptSeries is Radarr's side of it, kept in data/film-sets.json: Radarr rests while nothing is on its way.
type keptSeries struct {
	At     time.Time    `json:"at"`
	Films  []radarrFilm `json:"films"`
	Series []filmSeries `json:"series"`
}

type radarrFilm struct {
	ID        int       `json:"tmdbId"`
	Number    int       `json:"id"` // Radarr's own
	HasFile   bool      `json:"hasFile"`
	Monitored bool      `json:"monitored"`
	Added     time.Time `json:"added"`
}

type filmSeries struct {
	Title  string `json:"title"`
	Movies []struct {
		ID       int    `json:"tmdbId"`
		Title    string `json:"title"`
		Year     int    `json:"year"`
		Status   string `json:"status"`
		Excluded bool   `json:"isExcluded"`
	} `json:"movies"`
}

// notFoundAfter is how long a film asked for is simply "Requested": a look takes minutes.
const notFoundAfter = time.Hour

// comingFilms are the films in Radarr's queue, by its own numbers; none while it rests or can't say.
func comingFilms(ctx context.Context, radarr setApp) map[int]bool {
	out := map[int]bool{}
	if !radarr.ready() {
		return out
	}
	var page struct {
		Records []struct {
			Movie int `json:"movieId"`
		} `json:"records"`
	}
	if _, err := radarr.ask(ctx, http.MethodGet, "/api/v3/queue?pageSize=200", nil, &page); err == nil {
		for _, r := range page.Records {
			out[r.Movie] = true
		}
	}
	return out
}

func setsPath(root string) string { return filepath.Join(root, "data", "film-sets.json") }

func loadSeries(root string) (keptSeries, bool) {
	var k keptSeries
	b, err := os.ReadFile(setsPath(root))
	return k, err == nil && json.Unmarshal(b, &k) == nil
}

// readSeries asks Radarr, and keeps the answer.
func readSeries(ctx context.Context, root string, radarr setApp) (keptSeries, error) {
	k := keptSeries{At: time.Now().UTC()}
	if _, err := radarr.ask(ctx, http.MethodGet, "/api/v3/movie", nil, &k.Films); err != nil {
		return k, fmt.Errorf("Radarr didn't answer: %w", err)
	}
	if _, err := radarr.ask(ctx, http.MethodGet, "/api/v3/collection", nil, &k.Series); err != nil {
		return k, fmt.Errorf("Radarr didn't answer: %w", err)
	}
	b, err := json.Marshal(k)
	if err != nil {
		return k, err
	}
	if os.MkdirAll(filepath.Dir(setsPath(root)), 0o755) == nil {
		_ = lockedfile.Write(setsPath(root), b, 0o644) // not kept: read again next time
	}
	return k, nil
}

// KeepSets reads Radarr's series while it is up, once an hour, for the pages opened while it rests.
func KeepSets(ctx context.Context, root string, apps map[string]wiring.App) error {
	a, ok := apps["radarr"]
	radarr := setApp{a.URL, downloads.Key(a.ConfigDir)}
	if !ok || !radarr.ready() {
		return nil
	}
	if k, ok := loadSeries(root); ok && time.Since(k.At) < time.Hour {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := readSeries(ctx, root, radarr)
	return err
}

// Sets are the series now, or as Radarr last said them while it rests. Never a Radarr, or nothing missing: none.
func Sets(ctx context.Context, root string) (TidySets, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	radarr, seerr := setApps(ctx, root)
	return setsFrom(ctx, root, radarr, seerr)
}

func setsFrom(ctx context.Context, root string, radarr, seerr setApp) (TidySets, error) {
	out := TidySets{Sets: []TidySet{}, Requests: seerr.ready()}
	var k keptSeries
	if radarr.ready() {
		var err error
		if k, err = readSeries(ctx, root, radarr); err != nil {
			return out, err
		}
	} else {
		k, _ = loadSeries(root)
	}
	here, asked, state, since := map[int]bool{}, map[int]bool{}, map[int]string{}, map[int]time.Time{}
	coming := comingFilms(ctx, radarr)
	for _, f := range k.Films {
		here[f.ID] = f.HasFile
		asked[f.ID] = f.Monitored
		since[f.ID] = f.Added
		if coming[f.Number] {
			state[f.ID] = "coming"
		}
	}
	if len(k.Series) > 0 && seerr.ready() {
		// Asked for in Seerr and not in Radarr yet. Unread: Radarr still says most of them.
		var page struct {
			Results []struct {
				Type    string    `json:"type"`
				Status  int       `json:"status"`
				Created time.Time `json:"createdAt"`
				Media   struct {
					ID int `json:"tmdbId"`
				} `json:"media"`
			} `json:"results"`
		}
		if _, err := seerr.ask(ctx, http.MethodGet, "/api/v1/request?take=100&sort=added", nil, &page); err == nil {
			const pending, approved, failed = 1, 2, 4
			for _, r := range page.Results {
				if r.Type != "movie" || r.Status != pending && r.Status != approved && r.Status != failed {
					continue
				}
				asked[r.Media.ID] = true
				if r.Created.After(since[r.Media.ID]) {
					since[r.Media.ID] = r.Created
				}
				if r.Status == failed && state[r.Media.ID] == "" {
					state[r.Media.ID] = "again"
				}
			}
		}
	}
	for _, s := range k.Series {
		set := TidySet{Name: strings.TrimSuffix(s.Title, " Collection"), Missing: []TidySetFilm{}}
		for _, m := range s.Movies {
			switch {
			case here[m.ID]:
				set.Have++
			// Not out yet, or told to Radarr never to add: not missing.
			case m.Status != "released" || m.Excluded || m.ID == 0:
				continue
			default:
				f := TidySetFilm{ID: m.ID, Title: m.Title, Year: m.Year, Asked: asked[m.ID], State: state[m.ID]}
				if at := since[m.ID]; f.Asked && f.State == "" && radarr.ready() && !at.IsZero() && time.Since(at) > notFoundAfter {
					f.State = "none"
				}
				set.Missing = append(set.Missing, f)
			}
			set.Of++
		}
		if set.Have == 0 || len(set.Missing) == 0 {
			continue
		}
		slices.SortStableFunc(set.Missing, func(a, b TidySetFilm) int { return cmp.Compare(a.Year, b.Year) })
		out.Sets = append(out.Sets, set)
	}
	slices.SortStableFunc(out.Sets, func(a, b TidySet) int {
		return cmp.Or(cmp.Compare(len(a.Missing), len(b.Missing)), cmp.Compare(b.Have, a.Have), cmp.Compare(a.Name, b.Name))
	})
	return out, nil
}

// Request asks Seerr for a film missing from a set, by its number at TMDB: one that Sets lists, nothing else.
func Request(ctx context.Context, root string, id int) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	radarr, seerr := setApps(ctx, root)
	if !seerr.ready() {
		return errors.New("Seerr isn't running, or isn't set up yet")
	}
	got, err := setsFrom(ctx, root, radarr, seerr)
	if err != nil {
		return err
	}
	for _, s := range got.Sets {
		for _, f := range s.Missing {
			if f.ID != id {
				continue
			}
			if f.Asked {
				return nil
			}
			status, err := seerr.ask(ctx, http.MethodPost, "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": id}, nil)
			if err != nil && status != http.StatusConflict { // 409: someone asked for it meanwhile
				return fmt.Errorf("Seerr didn't take the request: %w", err)
			}
			return nil
		}
	}
	return errors.New("That film isn't missing any more")
}
