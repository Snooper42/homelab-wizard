package mediacmd

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Lidarr's missing albums are asked for a few a day. Films and shows come as links; an album comes whole, and Lidarr's
// own MissingAlbumSearch asks for every one at once, and a drive can fill in a night. So:
//   - at most albumsADay a day (albumsDay), however often the apps wake, less what is still downloading;
//   - only as many as there is room for above IMPORT_MIN_FREE_GB, at albumRoom each, and none where that can't be read;
//   - none Lidarr fetched in the last albumsAgain, unless that download failed: Library files it, which Lidarr may not
//     notice, and one filed a song short or as another edition stays missing there, to be fetched whole every time;
//   - those never asked for first, then the ones asked longest ago, so that each has its turn.
//
// Every album it fetched that day counts, whoever asked. What it took by itself from its search sites' newest had no limit
// (over 50 albums in a day, 32 GB of originals), so that is off (newestOff): a new album is missing, and has its turn here first.
//
// ChaptarrNG's missing books go the same way, with ten a day of their own: its API is Lidarr's with book for album
// (snapetech-org/chaptarrng, Chaptarr.Api.V1: Wanted, Queue, History/since; BookSearchCommand).

// AlbumsKey is the setting for Lidarr's albums a day; 0 has it look for none by itself.
const AlbumsKey = "LIDARR_ALBUMS_A_DAY"

const (
	albumsADay  = 10
	albumsDay   = 22 * time.Hour // a little under a day: the night's wake is never to the second
	albumRoom   = 1 << 30
	albumsAgain = 30 * 24 * time.Hour
	albumPage   = 1000
	albumPages  = 50
)

// albumsWanted is the setting: ten unless it is a whole number of its own.
func albumsWanted(env map[string]string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(env[AlbumsKey])); err == nil && n >= 0 {
		return min(n, 1000)
	}
	return albumsADay
}

// albumsAllowed is how many albums may be asked for now: day is how many a day may have, asked how many were in the last
// one, coming how many are still downloading, and free the least room where music is written.
func albumsAllowed(day, asked, coming int, free, keep uint64) int {
	if free <= keep {
		return 0
	}
	room := int(min((free-keep)/albumRoom, 1000)) // #nosec G115 -- at most 1000
	return max(min(day-asked, room)-coming, 0)
}

// roomOn is the free space on the drive a folder is on. False where that can't be told, or nothing can be written there:
// a drive that is away or read-only.
func roomOn(path string) (uint64, bool) {
	vols := cli.CheckDisks([]diskspace.Location{{Name: "folder", Path: path}})
	if len(vols) == 0 || diskspace.MissingDrive([]string{path}) != "" || diskspace.ReadOnly(path) {
		return 0, false
	}
	return vols[0].Free, true
}

// albumFree is the least free space where an album is written: downloads, then the library. False where either can't be
// read, as a drive that is away can't.
func (h *Cmd) albumFree(env map[string]string) (uint64, bool) {
	var free []uint64
	for _, l := range diskspace.Locations(h.Root, HomeDir(), env) {
		if l.Name != "downloads" && l.Name != "media" {
			continue
		}
		room, ok := roomOn(l.Path)
		if !ok {
			return 0, false
		}
		free = append(free, room)
	}
	if len(free) == 0 {
		return 0, false
	}
	return slices.Min(free), true
}

// fewADay is an app whose missing are asked for a few a day: its command, and what its API calls one of them.
type fewADay struct{ command, ids, id string }

var fewApps = map[string]fewADay{
	"lidarr":     {"AlbumSearch", "albumIds", "albumId"},
	"chaptarrng": {"BookSearch", "bookIds", "bookId"},
}

// numbered is the number under an app's own name for it (albumId, bookId); 0 when it says none.
func numbered(r map[string]json.RawMessage, name string) (n int) {
	_ = json.Unmarshal(r[name], &n)
	return n
}

type lidarrAlbum struct {
	ID          int       `json:"id"`
	Monitored   bool      `json:"monitored"`
	ReleaseDate time.Time `json:"releaseDate"`
}

// heldBack is what the queue says of a release that was found and not sent to a download app (Lidarr's PendingReleaseReason).
var heldBack = []string{"delay", "downloadClientUnavailable", "fallback"}

// missingAlbums are the monitored albums (or books) the app lacks, and queued those in its queue: true while still on the way,
// false once downloaded and waiting to be filed. One the app only holds back isn't on its way: no download app answered, or it
// waits for a better one. Only its RSS sync, which is off, would take that up again, so it stays missing and has its turn.
func missingAlbums(ctx context.Context, client *http.Client, url, key string, app fewADay) (missing []lidarrAlbum, queued map[int]bool, err error) {
	queued = map[int]bool{}
	pages := func(path string, add func(json.RawMessage) error) error {
		for page := 1; page <= albumPages; page++ {
			var out struct {
				TotalRecords int               `json:"totalRecords"`
				Records      []json.RawMessage `json:"records"`
			}
			if err := arrGet(ctx, client, url, fmt.Sprintf("%spage=%d&pageSize=%d", path, page, albumPage), key, &out); err != nil {
				return err
			}
			for _, r := range out.Records {
				if err := add(r); err != nil {
					return err
				}
			}
			if len(out.Records) == 0 || page*albumPage >= out.TotalRecords {
				return nil
			}
		}
		return nil
	}
	if err := pages("/api/v1/queue?", func(r json.RawMessage) error {
		var q map[string]json.RawMessage
		if err := json.Unmarshal(r, &q); err != nil {
			return err
		}
		var status string
		_ = json.Unmarshal(q["status"], &status)
		if slices.ContainsFunc(heldBack, func(s string) bool { return strings.EqualFold(s, status) }) {
			return nil
		}
		id := numbered(q, app.id)
		queued[id] = queued[id] || !strings.EqualFold(status, "completed")
		return nil
	}); err != nil {
		return nil, nil, err
	}
	err = pages("/api/v1/wanted/missing?monitored=true&", func(r json.RawMessage) error {
		var a lidarrAlbum
		if err := json.Unmarshal(r, &a); err != nil {
			return err
		}
		if a.Monitored {
			missing = append(missing, a)
		}
		return nil
	})
	return missing, queued, err
}

// fetchedAlbums are those the app took a download of since, and that didn't fail after; took is when each was last taken.
func fetchedAlbums(ctx context.Context, client *http.Client, url, key string, app fewADay, since time.Time) (fetched map[int]bool, took map[int]time.Time, err error) {
	last := map[string]map[int]time.Time{}
	for _, event := range []string{"grabbed", "downloadFailed"} {
		var events []map[string]json.RawMessage
		if err := arrGet(ctx, client, url, "/api/v1/history/since?date="+since.UTC().Format(time.RFC3339)+"&eventType="+event, key, &events); err != nil {
			return nil, nil, err
		}
		last[event] = map[int]time.Time{}
		for _, e := range events {
			var at time.Time
			if err := json.Unmarshal(e["date"], &at); err != nil {
				return nil, nil, err // unread, it would be fetched again
			}
			if id := numbered(e, app.id); at.After(last[event][id]) {
				last[event][id] = at
			}
		}
	}
	fetched = map[int]bool{}
	for id, at := range last["grabbed"] {
		fetched[id] = at.After(last["downloadFailed"][id])
	}
	return fetched, last["grabbed"], nil
}

// newestOff stops the app taking whatever its search sites have new, every quarter of an hour, as many as there are
// (Settings › Indexers › RSS Sync Interval; 0 is off). Its own answer is changed in that one field.
func newestOff(ctx context.Context, client *http.Client, url, key string) {
	var cfg map[string]any
	if arrGet(ctx, client, url, "/api/v1/config/indexer", key, &cfg) != nil {
		return
	}
	id, ok := cfg["id"].(float64)
	if every, set := cfg["rssSyncInterval"].(float64); !ok || !set || every == 0 {
		return
	}
	cfg["rssSyncInterval"] = 0
	body, _ := json.Marshal(cfg)
	_ = arrSend(ctx, client, http.MethodPut, fmt.Sprintf("%s/api/v1/config/indexer/%d", strings.TrimRight(url, "/"), int(id)), key, string(body))
}

// albumsAwake looks for the day's albums and books, an hour apart, where the apps never rest: nothing wakes them there.
func (h *Cmd) albumsAwake(ctx context.Context, now time.Time) {
	rec := media.LoadRecord(h.Root)
	if now.Sub(rec.AlbumsLooked) < time.Hour {
		return
	}
	rec.AlbumsLooked = now.UTC()
	if rec.Save(h.Root) == nil {
		h.arrSearch(ctx, []string{"lidarr", "chaptarrng"})
	}
}

// searchAlbums has Lidarr, or ChaptarrNG, look for the few missing albums or books whose turn it is.
func (h *Cmd) searchAlbums(ctx context.Context, client *http.Client, a wiring.App, key string, app fewADay) {
	newestOff(ctx, client, a.URL, key)
	env, now := h.EnvMap(), TickNow().UTC()
	day := albumsADay
	if a.ID == "lidarr" {
		day = albumsWanted(env)
	}
	if day == 0 {
		return
	}
	free, ok := h.albumFree(env)
	if !ok {
		return
	}
	missing, queued, err := missingAlbums(ctx, client, a.URL, key, app)
	if err != nil {
		return // starting, or busy: the next wake asks
	}
	fetched, took, err := fetchedAlbums(ctx, client, a.URL, key, app, now.Add(-albumsAgain))
	if err != nil {
		return
	}
	rec := media.LoadRecord(h.Root)
	kept := &rec.AlbumsAsked
	if a.ID == "chaptarrng" {
		kept = &rec.BooksAsked
	}
	// One no longer missing has had its turn, but counts for its day.
	lacks := map[string]bool{}
	for _, m := range missing {
		lacks[strconv.Itoa(m.ID)] = true
	}
	asked, today := map[string]time.Time{}, 0
	for id, at := range *kept {
		recent := now.Sub(at) < albumsDay
		if recent {
			today++
		}
		if recent || lacks[id] {
			asked[id] = at
		}
	}
	// What it took without being asked here, by hand in the app say, counts for the day too.
	counted := map[int]bool{}
	for id, at := range took {
		if s := strconv.Itoa(id); now.Sub(at) < albumsDay && now.Sub((*kept)[s]) >= albumsDay {
			counted[id] = true
			today++
		}
	}
	coming := 0
	for id, on := range queued {
		if _, ours := asked[strconv.Itoa(id)]; on && !counted[id] && (!ours || now.Sub(asked[strconv.Itoa(id)]) >= albumsDay) {
			coming++ // one asked for today is counted already
		}
	}
	n := albumsAllowed(day, today, coming, free, uint64(wiring.ImportMinimumGB(env))<<30) // #nosec G115 -- never negative
	missing = slices.DeleteFunc(missing, func(m lidarrAlbum) bool { _, on := queued[m.ID]; return on || fetched[m.ID] })
	slices.SortStableFunc(missing, func(x, y lidarrAlbum) int {
		return cmp.Or(asked[strconv.Itoa(x.ID)].Compare(asked[strconv.Itoa(y.ID)]), y.ReleaseDate.Compare(x.ReleaseDate), cmp.Compare(x.ID, y.ID))
	})
	var ids []int
	for _, m := range missing[:min(n, len(missing))] {
		if now.Sub(asked[strconv.Itoa(m.ID)]) >= albumsDay {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	body, _ := json.Marshal(map[string]any{"name": app.command, app.ids: ids})
	// Noted before it is asked: an answer that never comes may still have been heard.
	for _, id := range ids {
		asked[strconv.Itoa(id)] = now
	}
	*kept = asked
	if rec.Save(h.Root) != nil {
		return
	}
	_ = arrPost(ctx, client, strings.TrimRight(a.URL, "/")+"/api/v1/command", key, string(body))
}
