package requests

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// app is one asked: where it answers, and its key.
type app struct{ url, key string }

func (a app) ready() bool { return a.url != "" && a.key != "" }

// apps are the three this page works through, and why Seerr can't be asked when it can't.
type apps struct {
	seerr, radarr, sonarr app
	trouble               string
	// Not in this homelab at all; one that is only stopped is neither.
	noRadarr, noSonarr bool
}

// findApps asks Docker. A test sets its own.
var findApps = func(ctx context.Context, root string) (a apps) {
	a.trouble = SeerrSilent
	c, err := core.Catalog(root)
	if err != nil {
		return
	}
	_, containers, err := core.Containers(ctx)
	if err != nil {
		return
	}
	home, _ := os.UserHomeDir()
	a = Apps(wiring.New(c, containers, core.Env(root), home).Apps)
	known := detect.Analyze(c, containers)
	missing := func(id string) bool { _, there := known.State(id); return there == nil }
	if a.trouble == SeerrStopped && missing("seerr") {
		a.trouble = SeerrMissing
	}
	a.noRadarr, a.noSonarr = missing("radarr"), missing("sonarr")
	return
}

// Apps are this page's, of those running.
func Apps(running map[string]wiring.App) (a apps) {
	if r, ok := running["radarr"]; ok {
		a.radarr = app{r.URL, downloads.Key(r.ConfigDir)}
	}
	if s, ok := running["sonarr"]; ok {
		a.sonarr = app{s.URL, downloads.Key(s.ConfigDir)}
	}
	s, ok := running["seerr"]
	if !ok {
		a.trouble = SeerrStopped
		return
	}
	if a.seerr = (app{s.URL, downloads.SeerrKey(s.ConfigDir)}); !a.seerr.ready() {
		a.trouble = SeerrSetup
	}
	return
}

// most is the most an answer may weigh: hundreds of requests are under 1 MB, a big Radarr's films several.
const most = 64 << 20

type status int

func (s status) Error() string { return fmt.Sprintf("answered %d", int(s)) }

// ask sends one call and reads its answer into out (nil: not read).
func (a app) ask(ctx context.Context, method, path string, body, out any) (int, error) {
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
		return resp.StatusCode, status(resp.StatusCode)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, most)).Decode(out)
}

// seerrRequest is one as Seerr lists it.
type seerrRequest struct {
	ID      int       `json:"id"`
	Type    string    `json:"type"`
	Status  int       `json:"status"`
	Is4K    bool      `json:"is4k"`
	Created time.Time `json:"createdAt"`
	Updated time.Time `json:"updatedAt"`
	Seasons []struct {
		Number int `json:"seasonNumber"`
	} `json:"seasons"`
	Media struct {
		TMDB     int       `json:"tmdbId"`
		Status   int       `json:"status"`
		Arr      int       `json:"externalServiceId"`
		Added    time.Time `json:"mediaAddedAt"`
		Download []struct {
			Size float64 `json:"size"`
			Left float64 `json:"sizeLeft"`
		} `json:"downloadStatus"`
	} `json:"media"`
}

var kinds = map[string]string{"movie": Film, "tv": Show}

// readSeen is every request Seerr has, one for each title, the newest first.
func readSeen(ctx context.Context, seerr app) ([]seen, error) {
	const page = 200
	var out []seen
	at := map[string]int{}
	for skip := 0; skip < 20*page; skip += page {
		var got struct {
			Results []seerrRequest `json:"results"`
		}
		if _, err := seerr.ask(ctx, http.MethodGet, fmt.Sprintf("/api/v1/request?take=%d&skip=%d&sort=added", page, skip), nil, &got); err != nil {
			return nil, err
		}
		for _, r := range got.Results {
			kind := kinds[r.Type]
			if kind == "" || r.Media.TMDB == 0 || r.Is4K {
				continue
			}
			key := Title{Kind: kind, ID: r.Media.TMDB}.key()
			i, ok := at[key]
			if !ok {
				s := seen{Kind: kind, ID: r.Media.TMDB, Status: r.Status, Media: r.Media.Status, Arr: r.Media.Arr, Asked: r.Created, Coming: len(r.Media.Download) > 0}
				if s.Media == mediaHere || s.Status == reqDone {
					if s.Done = r.Media.Added; s.Done.Before(r.Created) {
						s.Done = r.Updated
					}
				}
				var size, left float64
				for _, d := range r.Media.Download {
					size, left = size+d.Size, left+d.Left
				}
				if size > 0 && left >= 0 && left <= size {
					s.Percent = int(100 * (size - left) / size)
				}
				i = len(out)
				at[key], out = i, append(out, s)
			}
			s := &out[i]
			s.Numbers = append(s.Numbers, r.ID)
			if s.Status == reqDone && r.Status != reqDone && r.Status != reqDeclined {
				s.Status = r.Status // an older one still waits
			}
			for _, n := range r.Seasons {
				if !slices.Contains(s.Seasons, n.Number) {
					s.Seasons = append(s.Seasons, n.Number)
				}
			}
		}
		if len(got.Results) < page {
			break
		}
	}
	for i := range out {
		slices.Sort(out[i].Seasons)
	}
	return out, nil
}

// look is a home's last reading: a page in view asks every few seconds, and Seerr is asked at most every seenFor.
type reading struct {
	mu      sync.Mutex
	at      time.Time
	trouble string
	ever    bool          // one has ended
	done    chan struct{} // one is under way, until it's closed
	// sought is what Radarr and Sonarr were asked for already; naming is whether Seerr is being asked for the rest.
	sought   map[string]bool
	naming   bool
	filled   time.Time // Fill, last
	upcoming bool      // the calendars are being read
	staled   int       // how often stale was called: one that began before leaves the next to be read afresh
}

const seenFor = 10 * time.Second

var (
	readingsMu sync.Mutex
	readings   = map[string]*reading{}
)

func readingOf(root string) *reading {
	readingsMu.Lock()
	defer readingsMu.Unlock()
	if readings[root] == nil {
		readings[root] = &reading{}
	}
	return readings[root]
}

// stale has the next Read ask Seerr again, also when a reading that began before is still under way.
func stale(root string) {
	r := readingOf(root)
	r.mu.Lock()
	r.at = time.Time{}
	r.staled++
	r.mu.Unlock()
}

// patience is how long a page waits for what Seerr says now, before it shows what is kept. A test sets its own.
var patience = 700 * time.Millisecond

// refresh has what Seerr says now kept, by itself: an app that hangs never holds up a page. It waits for it a moment,
// and not at all when Seerr didn't answer last time. The next reading, a few seconds on, has what came later. Only
// the first ever, with nothing kept to show, is waited for: "Nothing requested yet" could be wrong.
// One without the names of what it shows first waits a little longer.
func refresh(ctx context.Context, root string, nothing, nameless bool) (trouble string) {
	r := readingOf(root)
	r.mu.Lock()
	if r.done == nil && time.Since(r.at) >= seenFor {
		done, staled := make(chan struct{}), r.staled
		r.done = done
		handing.Go(func() {
			trouble, seerr := askSeerr(root)
			r.mu.Lock()
			r.trouble, r.ever, r.done = trouble, true, nil
			if r.staled == staled {
				r.at = time.Now()
			}
			r.mu.Unlock()
			close(done)
			if trouble == "" {
				nameRest(root, seerr)
			}
		})
	}
	done, wait := r.done, patience
	switch {
	case !r.ever && nothing:
		wait = readFor + time.Second
	case r.trouble == SeerrSilent:
		wait = 0
	case nameless:
		wait *= 4
	}
	r.mu.Unlock()
	if done != nil && wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
		case <-ctx.Done():
		}
	}
	return troubleOf(root)
}

// troubleOf is why Seerr couldn't be asked last time.
func troubleOf(root string) string {
	r := readingOf(root)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.trouble
}

// readFor is how long Seerr has to answer.
const readFor = 20 * time.Second

func askSeerr(root string) (trouble string, seerr app) {
	ctx, cancel := context.WithTimeout(context.Background(), readFor)
	defer cancel()
	a := findApps(ctx, root)
	if a.trouble != "" {
		return a.trouble, a.seerr
	}
	if keep(ctx, root, a) != nil {
		return SeerrSilent, a.seerr
	}
	_ = fromSeerr(ctx, root, a.seerr, 2*askInOne) // what the page opens with; nameRest goes on
	return "", a.seerr
}

// letGo is how long one Seerr took may be missing from its list before it counts as removed there.
const letGo = 10 * time.Minute

// keep reads Seerr's list into data/asked.json, with the names Radarr and Sonarr have.
func keep(ctx context.Context, root string, a apps) error {
	list, err := readSeen(ctx, a.seerr)
	if err != nil {
		return err
	}
	best := wiring.LoadBest(wiring.BestPath(root))
	names := fromArr(ctx, root, a, load(root), list)
	now := time.Now().UTC()
	return update(root, func(k *kept) {
		if !same(k.Seen, list) {
			k.Seen, k.SeenAt = list, now
		}
		for key, t := range names {
			if k.Titles[key].Title != "" {
				continue // Seerr named it meanwhile
			}
			if k.Titles[key] = t; t.Poster == "" {
				k.Part[key] = true
			}
		}
		there := map[string]bool{}
		for _, s := range list {
			there[s.key()] = true
		}
		for _, s := range list { // one asked for on this page came with its name
			if it, ok := k.Items[s.key()]; ok && k.Titles[s.key()].Title == "" {
				k.Titles[s.key()] = it.Title
			}
		}
		gone := func(key string) bool { return !there[key] }
		maps.DeleteFunc(k.Titles, func(key string, _ Title) bool { return gone(key) })
		maps.DeleteFunc(k.Part, func(key string, _ bool) bool { return gone(key) })
		maps.DeleteFunc(k.Nameless, func(key string, _ nameless) bool { return gone(key) })
		for key, it := range k.Items {
			switch {
			case !it.Gone.IsZero():
				if it.Dropped && it.Quiet && !there[key] && !sentFor(best, it, now) {
					delete(k.Items, key) // done with
				}
			case it.Err != "":
				if now.Sub(it.At) > 24*time.Hour {
					delete(k.Items, key) // said long enough
				}
			case !it.Sent.IsZero() && !there[key] && now.Sub(it.Sent) > letGo:
				delete(k.Items, key) // removed in Seerr itself
			}
		}
	})
}

func same(a, b []seen) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func title(kind string, id int, name, out, poster string) Title {
	year, _ := strconv.Atoi(out[:min(4, len(out))])
	if !posterName.MatchString(poster) {
		poster = ""
	}
	return Title{Kind: kind, ID: id, Title: name, Year: year, Poster: poster}
}

// Hit is a film or a show found. State is empty for one that can be requested.
type Hit struct {
	Title
	// State: "here", "part" (some seasons are), "blocked" (in Seerr), or where its request stands.
	State string `json:"state,omitempty"`
}

// Found is what a search found.
type Found struct {
	Hits []Hit `json:"hits"`
	// Trouble is why nothing could be looked up (Seerr…).
	Trouble string `json:"trouble,omitempty"`
}

// hitsMost is how many a search shows. Nothing of a search is kept.
const hitsMost = 12

// Find looks a name up through Seerr.
func Find(ctx context.Context, root, query string) (Found, error) {
	query = strings.TrimSpace(query)
	out := Found{Hits: []Hit{}}
	if query == "" {
		return out, nil
	}
	if len(query) > 200 {
		return out, errors.New("That name is too long")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	a := findApps(ctx, root)
	if a.trouble != "" {
		out.Trouble = a.trouble
		return out, nil
	}
	var got struct {
		Results []result `json:"results"`
	}
	// Seerr reads a "+" as itself.
	if _, err := a.seerr.ask(ctx, http.MethodGet, "/api/v1/search?page=1&query="+url.PathEscape(query), nil, &got); err != nil {
		return out, errors.New("The search didn't answer")
	}
	out.Hits = hits(root, got.Results, hitsMost)
	return out, nil
}

// result is a film or a show as Seerr finds it.
type result struct {
	ID     int    `json:"id"`
	Type   string `json:"mediaType"`
	Title  string `json:"title"`
	Name   string `json:"name"`
	Out    string `json:"releaseDate"`
	Air    string `json:"firstAirDate"`
	Poster string `json:"posterPath"`
	Adult  bool   `json:"adult"`
	Genres []int  `json:"genreIds"`
	Media  *struct {
		Status int `json:"status"`
	} `json:"mediaInfo"`
}

// hits is the first so many of them, each with where it stands here.
func hits(root string, results []result, most int) []Hit {
	out := []Hit{}
	k := load(root)
	states := map[string]string{}
	for _, r := range rows(k, wiring.LoadBest(wiring.BestPath(root)), time.Now()) {
		states[r.key()] = r.State
	}
	for _, r := range results {
		kind := kinds[r.Type]
		if kind == "" || r.Adult || len(out) == most {
			continue
		}
		h := Hit{Title: title(kind, r.ID, cmp.Or(r.Title, r.Name), cmp.Or(r.Out, r.Air), r.Poster)}
		media := 0
		if r.Media != nil {
			media = r.Media.Status
		}
		st, asked := states[h.key()]
		switch {
		case media == mediaHere:
			h.State = "here"
		case asked && st != Arrived && st != Refused && st != Nothing:
			h.State = st
		case media == mediaPart:
			h.State = "part"
		case media == 6:
			h.State = "blocked"
		case asked && st == Arrived:
			h.State = "here"
		}
		if h.Title.Title != "" {
			shown(h.Poster)
			out = append(out, h)
		}
	}
	return out
}

// posterName is a picture's name at TMDB, as Seerr gives it: nothing else is ever fetched.
var posterName = regexp.MustCompile(`^/[A-Za-z0-9]{1,80}\.(jpg|png)$`)

// posterFrom is where the small pictures come from: the Mac asks, never the phone. Seerr can hand them on itself only
// with its image caching turned on, which it isn't as installed. A test sets its own.
var posterFrom = "https://image.tmdb.org/t/p/w154"

const (
	posterMost  = 256 << 10
	postersKept = 600 // some 6 MB
)

var posterClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// lately are the pictures' names the last searches gave out: with those kept, the only ones fetched.
var (
	latelyMu sync.Mutex
	lately   []string
)

func shown(name string) {
	latelyMu.Lock()
	defer latelyMu.Unlock()
	if name != "" && !slices.Contains(lately, name) {
		lately = append(lately, name)
		lately = lately[max(0, len(lately)-2*listMost):]
	}
}

// ours is whether a picture's name is of something on the page, or just found.
func ours(root, name string) bool {
	latelyMu.Lock()
	found := slices.Contains(lately, name)
	latelyMu.Unlock()
	if found {
		return true
	}
	k := load(root)
	for _, t := range k.Titles {
		if t.Poster == name {
			return true
		}
	}
	for _, it := range k.Items {
		if it.Poster == name {
			return true
		}
	}
	return false
}

// Poster is a small picture as a data: address, kept in data/posters; "" with none.
func Poster(ctx context.Context, root, name string) string {
	if !posterName.MatchString(name) {
		return ""
	}
	dir := filepath.Join(root, "data", "posters")
	file := filepath.Join(dir, name[1:])
	b, err := os.ReadFile(file)
	if err != nil {
		if !ours(root, name) {
			return ""
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, posterFrom+name, nil)
		if err != nil {
			return ""
		}
		resp, err := posterClient.Do(req)
		if err != nil {
			return ""
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return ""
		}
		if b, err = io.ReadAll(io.LimitReader(resp.Body, posterMost+1)); err != nil || len(b) > posterMost {
			return ""
		}
		if picture(b) == "" {
			return ""
		}
		if os.MkdirAll(dir, 0o755) == nil && lockedfile.Write(file, b, 0o600) == nil {
			prune(dir)
		}
	}
	if t := picture(b); t != "" {
		return "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(b)
	}
	return ""
}

func picture(b []byte) string {
	if t := http.DetectContentType(b); t == "image/jpeg" || t == "image/png" {
		return t
	}
	return ""
}

// prune keeps the newest postersKept.
func prune(dir string) {
	files, err := os.ReadDir(dir)
	if err != nil || len(files) <= postersKept {
		return
	}
	type old struct {
		name string
		at   time.Time
	}
	var all []old
	for _, f := range files {
		if fi, err := f.Info(); err == nil && posterName.MatchString("/"+f.Name()) {
			all = append(all, old{f.Name(), fi.ModTime()})
		}
	}
	slices.SortFunc(all, func(a, b old) int { return a.at.Compare(b.at) })
	for _, f := range all[:max(0, len(all)-postersKept)] {
		_ = os.Remove(filepath.Join(dir, f.name))
	}
}
