package mediacmd

// What's asked for in Seerr gets to Radarr and Sonarr, whatever else goes on (the owner, Dec 24: "I hit request here
// like over an hour ago and the movies never popped up"). Three ways a request was lost:
//
//   - Seerr hands a request over at once, and never again: with Radarr resting it is marked failed
//     (MediaRequestSubscriber.ts), which nothing read. Now they are woken, and it is handed over again.
//   - They were woken from Library's own minute, which waits for its jobs: a long one kept them resting for hours.
//     This runs beside it, and with Library turned off too.
//   - One not found on the first look was looked for again only on the 12-hour wake. Now every lookAgainEvery while they
//     are up, and at night when they rest (nightLook).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/requests"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	// requestsSince: an older failed request is left as it is; the household has moved on, or asked again.
	requestsSince = 30 * 24 * time.Hour
	// lookAgainEvery is how often what was asked for and isn't here is searched for again.
	lookAgainEvery = 6 * time.Hour
)

// handAgain is how long after each try a failed request is handed over again; the last one repeats.
var handAgain = []time.Duration{0, 10 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour}

// requestApps is the app Seerr hands each kind of request to.
var requestApps = map[string]string{"movie": "radarr", "tv": "sonarr"}

// requestRecord is kept in data/requests.json.
type requestRecord struct {
	Tried    map[string]requestTry `json:"tried,omitempty"` // by the request's number
	Games    map[string]requestTry `json:"games,omitempty"` // the same for SeerrNG's games (requests_games.go)
	Searched time.Time             `json:"searched"`        // zero with nothing on the way

	Audiobooks audiobookRecord `json:"audiobooks"` // ReadMeABook's (requests_audiobooks.go)
	// MusicNext is when DroppedNeedle is next told to try again (requests_music.go).
	MusicNext time.Time `json:"music_next,omitzero"`
	// Whole is why films and TV don't come as whole files now (requests_whole.go); empty when they may.
	Whole string `json:"whole,omitempty"`
	// Books is when each book ChaptarrNG was told to stop looking for had been taken (requests_books.go).
	Books map[int]time.Time `json:"books,omitempty"`
	// BooksRead is when ChaptarrNG's history was last read in full, and all of it seen to.
	BooksRead time.Time `json:"books_read,omitzero"`
}

type requestTry struct {
	Count int       `json:"count"`
	At    time.Time `json:"at"`
}

func requestsPath(root string) string { return filepath.Join(root, "data", "requests.json") }

func loadRequests(root string) requestRecord {
	var r requestRecord
	if b, err := os.ReadFile(requestsPath(root)); err == nil {
		_ = json.Unmarshal(b, &r)
	}
	if r.Tried == nil {
		r.Tried = map[string]requestTry{}
	}
	return r
}

func (r requestRecord) save(root string) error {
	if err := os.MkdirAll(filepath.Dir(requestsPath(root)), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	return lockedfile.Write(requestsPath(root), append(b, '\n'), 0o600)
}

type seerrAsked struct {
	ID      int       `json:"id"`
	Type    string    `json:"type"`
	Created time.Time `json:"createdAt"`
	Updated time.Time `json:"updatedAt"` // approved, or handed over again
}

// lastAsked is when the last of them was made, approved, or handed over again.
func lastAsked(asked []seerrAsked) time.Time {
	var last time.Time
	for _, r := range asked {
		for _, t := range []time.Time{r.Created, r.Updated} {
			if t.After(last) {
				last = t
			}
		}
	}
	return last
}

// tendRequests is homelab media requests, the agent's every minute.
func (h *Cmd) tendRequests(ctx context.Context, now time.Time) error {
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	seerr, ok := apps["seerr"]
	if !ok {
		return nil
	}
	key := seerrKey(seerr.ConfigDir)
	if key == "" || seerr.URL == "" {
		return nil
	}
	h.feedList(apps, now)
	// What Library's Requests page kept and couldn't hand on itself.
	if requests.Waiting(h.Root) {
		if rest := media.LoadRecord(h.Root); rest.ArrResting && requests.LooksWait(h.Root) {
			h.wakeArr(ctx, func(string) {}, true)
			h.arrWhy(media.UpRequest)
			if now, _, err := h.arrRunning(ctx); err == nil {
				apps = now
			}
		}
		requests.Carry(ctx, h.Root, requests.Apps(apps), now)
	}
	_ = requests.Fill(ctx, h.Root, requests.Apps(apps), now) // Seerr away is said below; the page asks for itself too
	client := &http.Client{Timeout: 20 * time.Second}
	read := func(filter string) ([]seerrAsked, error) {
		var page struct {
			Results []seerrAsked `json:"results"`
		}
		err := arrGet(ctx, client, seerr.URL, "/api/v1/request?take=100&sort=added&filter="+filter, key, &page)
		return page.Results, err
	}
	failed, err := read("failed")
	if err != nil {
		return nil // starting, or not set up yet
	}
	waiting, err := read("processing")
	if err != nil {
		return nil
	}
	h.sayReady(ctx, apps, len(waiting) > 0, now)
	rec := loadRequests(h.Root)
	before, _ := json.Marshal(rec)
	keep := func() error {
		if after, _ := json.Marshal(rec); string(after) == string(before) {
			return nil
		}
		return rec.save(h.Root)
	}
	tried := map[string]requestTry{}
	var due []seerrAsked
	for _, r := range failed {
		if requestApps[r.Type] == "" || now.Sub(r.Created) > requestsSince {
			continue
		}
		id := strconv.Itoa(r.ID)
		t := rec.Tried[id]
		tried[id] = t
		if now.Sub(t.At) >= handAgain[min(t.Count, len(handAgain)-1)] {
			due = append(due, r)
		}
	}
	// One handed over again is no longer failed for a moment: its tries are kept a day, so they stay apart if it fails again.
	for id, t := range rec.Tried {
		if _, ok := tried[id]; !ok && now.Sub(t.At) < 24*time.Hour {
			tried[id] = t
		}
	}
	rec.Tried = tried
	if len(due) == 0 && len(waiting) == 0 {
		rec.Searched = time.Time{}
		return keep()
	}

	resting := media.LoadRecord(h.Root)
	if resting.ArrResting && slices.ContainsFunc(resting.ArrStopped, func(id string) bool { return slices.Contains(arrCore, id) }) {
		if len(due) == 0 && !requestsWake(lastAsked(waiting), resting.ArrRested, now) {
			return keep()
		}
		h.wakeArr(ctx, func(string) {}, true)
		h.arrWhy(media.UpRequest)
		rec.Searched = now
		if apps, _, err = h.arrRunning(ctx); err != nil {
			return keep()
		}
	}
	for _, r := range due {
		a, ok := apps[requestApps[r.Type]]
		if !ok || !arrAnswers(ctx, client, a) {
			continue // stopped by someone, or still starting: not a try
		}
		id := strconv.Itoa(r.ID)
		rec.Tried[id] = requestTry{Count: rec.Tried[id].Count + 1, At: now}
		if err := arrPost(ctx, client, seerr.URL+"/api/v1/request/"+id+"/retry", key, "{}"); err != nil {
			h.UI.Warn("Seerr: request %s couldn't be handed to %s again: %v", id, a.Name, err)
			continue
		}
		h.UI.Info("Seerr: request %s handed to %s again", id, a.Name)
	}
	switch {
	case rec.Searched.IsZero():
		rec.Searched = now // Seerr has it looked for as it hands it over
	case now.Sub(rec.Searched) >= lookAgainEvery && !h.bestLooks(apps):
		rec.Searched = now
		var ids []string
		for kind, id := range requestApps {
			if slices.ContainsFunc(waiting, func(r seerrAsked) bool { return r.Type == kind }) {
				ids = append(ids, id)
			}
		}
		h.arrSearch(ctx, ids)
	}
	return keep()
}

// bestLooks: Library's best versions look for what's asked for themselves, over and over (wiring.BestLinks).
func (h *Cmd) bestLooks(apps map[string]wiring.App) bool {
	_, ok := apps["decypharr"]
	return ok && h.EnvMap()["TORBOX_API_KEY"] != "" && wiring.LoadBest(wiring.BestPath(h.Root)).On
}

// arrAnswers: Radarr or Sonarr is up and takes its key.
func arrAnswers(ctx context.Context, client *http.Client, a wiring.App) bool {
	key := arrKey(a.ConfigDir)
	var status map[string]any
	return key != "" && a.URL != "" && arrGet(ctx, client, a.URL, "/api/v3/system/status", key, &status) == nil
}

func arrPost(ctx context.Context, client *http.Client, url, key, body string) error {
	return arrSend(ctx, client, http.MethodPost, url, key, body)
}

func arrSend(ctx context.Context, client *http.Client, method, url, key, body string) error {
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("answered %d", resp.StatusCode)
	}
	return nil
}
