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
// What Lidarr takes by itself from its search sites' newest, and an album someone searches for in Lidarr, isn't counted.
//
// ChaptarrNG's missing books go the same way, with ten a day of their own: its API is Lidarr's with book for album
// (snapetech-org/chaptarrng, Chaptarr.Api.V1: Wanted, Queue, History/since; BookSearchCommand).
const (
	albumsADay  = 10
	albumsDay   = 22 * time.Hour // a little under a day: the night's wake is never to the second
	albumRoom   = 1 << 30
	albumsAgain = 30 * 24 * time.Hour
	albumPage   = 1000
	albumPages  = 50
)

// albumsAllowed is how many albums may be asked for now: asked is how many were in the last day, coming how many are
// still downloading, and free the least room where music is written.
func albumsAllowed(asked, coming int, free, keep uint64) int {
	if free <= keep {
		return 0
	}
	room := int(min((free-keep)/albumRoom, albumsADay)) // #nosec G115 -- at most albumsADay
	return max(min(albumsADay-asked, room)-coming, 0)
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

// missingAlbums are the monitored albums (or books) the app lacks, and queued those in its queue: true while still on the way,
// false once downloaded and waiting to be filed.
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

// fetchedAlbums are those the app took a download of since, and that didn't fail after.
func fetchedAlbums(ctx context.Context, client *http.Client, url, key string, app fewADay, since time.Time) (map[int]bool, error) {
	last := map[string]map[int]time.Time{}
	for _, event := range []string{"grabbed", "downloadFailed"} {
		var events []map[string]json.RawMessage
		if err := arrGet(ctx, client, url, "/api/v1/history/since?date="+since.UTC().Format(time.RFC3339)+"&eventType="+event, key, &events); err != nil {
			return nil, err
		}
		last[event] = map[int]time.Time{}
		for _, e := range events {
			var at time.Time
			if err := json.Unmarshal(e["date"], &at); err != nil {
				return nil, err // unread, it would be fetched again
			}
			if id := numbered(e, app.id); at.After(last[event][id]) {
				last[event][id] = at
			}
		}
	}
	fetched := map[int]bool{}
	for id, at := range last["grabbed"] {
		fetched[id] = at.After(last["downloadFailed"][id])
	}
	return fetched, nil
}

// searchAlbums has Lidarr, or ChaptarrNG, look for the few missing albums or books whose turn it is.
func (h *Cmd) searchAlbums(ctx context.Context, client *http.Client, a wiring.App, key string, app fewADay) {
	env, now := h.EnvMap(), TickNow().UTC()
	free, ok := h.albumFree(env)
	if !ok {
		return
	}
	missing, queued, err := missingAlbums(ctx, client, a.URL, key, app)
	if err != nil {
		return // starting, or busy: the next wake asks
	}
	fetched, err := fetchedAlbums(ctx, client, a.URL, key, app, now.Add(-albumsAgain))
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
	coming := 0
	for id, on := range queued {
		if _, ours := asked[strconv.Itoa(id)]; on && (!ours || now.Sub(asked[strconv.Itoa(id)]) >= albumsDay) {
			coming++ // one asked for today is counted already
		}
	}
	n := albumsAllowed(today, coming, free, uint64(wiring.ImportMinimumGB(env))<<30) // #nosec G115 -- never negative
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
