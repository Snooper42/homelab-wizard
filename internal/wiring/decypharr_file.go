package wiring

// Filing Decypharr's links: Tidy Up files the household's downloads, so
// Connect apps turns Sonarr's and Radarr's own import (Completed Download
// Handling) off, and the apps would never file a link Decypharr finished.
// So the homelab asks them to, for each finished grab of Decypharr's alone:
// Sonarr's DownloadedEpisodesScan, Radarr's DownloadedMoviesScan, on the
// link folder (/downloads/strm/<name>, decypharrconf.FolderNaming), with
// the grab's download ID, copying the link into the library. The apps
// match it to the episode or film by that ID, and import .strm files
// (both skip the sample check for them). What Decypharr finished is mostly
// no longer in its queue (leftQueue). It replaces the Mac's
// strm-importer (the owner, Dec 17). A film's folder isn't scanned but
// looked through, so its trailer is never filed (decypharr_film.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// FiledPath keeps which of Decypharr's grabs are filed, and the tries of
// those not yet, so a filed one is never asked about again.
func FiledPath(root string) string { return filepath.Join(root, "data", "links-filed.json") }

// Filed is that record.
type Filed struct {
	Done  map[string]time.Time `json:"done"`            // by download ID
	Tries map[string]FileTry   `json:"tries,omitempty"` // not filed yet
}

// FileTry is the asks so far for a grab not yet filed.
type FileTry struct {
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
	Early int       `json:"early,omitempty"` // looks that found nothing to file, one soon after the other
}

// wait is how long until the next look: a download just finished may not have its links written, or playing, for a
// minute, and ten more would be felt.
func (t FileTry) wait() time.Duration {
	if t.Early > 0 && t.Early <= earlyLooks {
		return fileSoon
	}
	return FileEvery
}

// nothingYet is the record after a look that found nothing to file.
func (t FileTry) nothingYet(now time.Time) FileTry {
	if t.Early < earlyLooks && t.Count <= 1 {
		return FileTry{Count: 1, Last: now, Early: t.Early + 1}
	}
	return FileTry{Count: t.Count + 1, Last: now}
}

// FileTries is how many times a grab is asked to be filed; FileEvery is
// how long between two asks: an app that can't match it says so in its
// own Activity, and it isn't asked forever.
const (
	FileTries = 4
	FileEvery = 10 * time.Minute

	earlyLooks = 3
	fileSoon   = 45 * time.Second // the next of the agent's rounds, a minute apart
)

// LoadFiled reads the record; none yet is an empty one.
func LoadFiled(p string) Filed {
	f := Filed{Done: map[string]time.Time{}, Tries: map[string]FileTry{}}
	if data, err := lockedfile.Read(p); err == nil {
		_ = json.Unmarshal(data, &f)
	}
	if f.Done == nil {
		f.Done = map[string]time.Time{}
	}
	if f.Tries == nil {
		f.Tries = map[string]FileTry{}
	}
	return f
}

// SaveFiled keeps the record, replaced whole.
func SaveFiled(p string, f Filed) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(f, "", "  ")
	return lockedfile.Write(p, data, 0o600)
}

// FileReport is one round of filing, in counts.
type FileReport struct {
	Asked   int // asked to be filed now
	Filed   int // found filed (by the apps' history) since last time
	Waiting int // asked before; not filed yet
	GaveUp  int // asked FileTries times; left to the app's Activity
}

// scanCommand is each app's command for a finished download's folder.
var scanCommand = map[string]string{"sonarr": "DownloadedEpisodesScan", "radarr": "DownloadedMoviesScan"}

type finished struct {
	Hash        string `json:"info_hash"`
	Category    string `json:"category"`
	IsComplete  bool   `json:"is_complete"`
	ContentPath string `json:"content_path"`
}

// FileLinks has Sonarr and Radarr file each of Decypharr's finished grabs
// not yet filed, keeping the record in f (the caller saves it).
func (w *Wirer) FileLinks(ctx context.Context, f *Filed, now time.Time) (FileReport, error) {
	var r FileReport
	if !w.has("decypharr") {
		return r, nil
	}
	var grabs []finished
	for page := 1; page <= 1000; page++ {
		var res struct {
			Torrents []finished `json:"torrents"`
			Total    int        `json:"total"`
		}
		if err := w.decypharrCall(ctx, http.MethodGet, fmt.Sprintf("/api/torrents?limit=100&page=%d", page), nil, &res); err != nil {
			return r, err
		}
		grabs = append(grabs, res.Torrents...)
		if len(res.Torrents) == 0 || page*100 >= res.Total {
			break
		}
	}
	var errs []error
	left, err := w.leftQueue(ctx, grabs, *f, now)
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if err != nil {
		errs = append(errs, err) // the queue's own are still filed
	}
	grabs = append(grabs, left...)
	sort.Slice(grabs, func(i, j int) bool { return grabs[i].Hash < grabs[j].Hash })
	// One that can't be filed doesn't hold back the others, nor what's asked for next: one the app itself fails on counts
	// as a try. An app that doesn't answer at all is left until the next round.
	down := map[string]bool{}
	for _, g := range grabs {
		if down[g.Category] {
			continue
		}
		err := w.fileGrab(ctx, g, f, &r, now)
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		if err == nil {
			continue
		}
		errs = append(errs, fmt.Errorf("%s: %w", path.Base(g.ContentPath), err))
		var no *url.Error
		if errors.As(err, &no) || errors.As(err, new(notReady)) {
			down[g.Category] = true
		} else if id := strings.ToUpper(g.Hash); errors.As(err, new(*statusError)) && now.Sub(f.Tries[id].Last) >= FileEvery {
			f.Tries[id] = FileTry{Count: f.Tries[id].Count + 1, Last: now}
		}
	}
	return r, errors.Join(errs...)
}

// grabbedFor is how long after a grab it's still looked for in Decypharr.
const grabbedFor = 7 * 24 * time.Hour

// leftQueue is the finished grabs Decypharr's queue doesn't have: with link
// files alone (default_download_action none) it takes each out of the queue
// the moment it's done, so the queue only ever shows what failed or is still
// coming. They're among everything it holds (/api/browse/__all__, each by
// its link folder's name). What was grabbed is the apps' own history: of a
// title's grabs that came, only the newest counts, and none from before the
// title was last filed, so an old, worse copy never goes over a newer one.
func (w *Wirer) leftQueue(ctx context.Context, queue []finished, f Filed, now time.Time) ([]finished, error) {
	type grab struct {
		app, id string
		titles  []string
	}
	queued := map[string]bool{}
	for _, g := range queue {
		queued[strings.ToUpper(g.Hash)] = g.IsComplete
	}
	var errs []error
	var grabs []*grab
	look := false // for one that isn't filed yet
	for _, app := range linkApps {
		if !w.has(app) {
			continue
		}
		key, err := w.ready(ctx, app)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var res struct {
			Records []struct {
				EventType  string    `json:"eventType"`
				DownloadID string    `json:"downloadId"`
				Date       time.Time `json:"date"`
				MovieID    int       `json:"movieId"`
				EpisodeID  int       `json:"episodeId"`
			} `json:"records"`
		}
		q := url.Values{"page": {"1"}, "pageSize": {"1000"}, "sortKey": {"date"}, "sortDirection": {"descending"}}
		if err := w.call(ctx, app, key, http.MethodGet, "history?"+q.Encode(), nil, &res); err != nil {
			errs = append(errs, err)
			continue
		}
		sort.SliceStable(res.Records, func(i, j int) bool { return res.Records[i].Date.After(res.Records[j].Date) })
		since, byID := map[string]bool{}, map[string]*grab{}
		for _, rec := range res.Records {
			title := fmt.Sprintf("%s-%d-%d", app, rec.MovieID, rec.EpisodeID)
			if rec.EventType == "downloadFolderImported" {
				since[title] = true // filed after every grab still to come here
			}
			id := strings.ToUpper(rec.DownloadID)
			if rec.EventType != "grabbed" || id == "" || rec.MovieID+rec.EpisodeID == 0 || since[title] || now.Sub(rec.Date) > grabbedFor {
				continue
			}
			g := byID[id]
			if g == nil {
				g = &grab{app: app, id: id}
				byID[id] = g
				grabs = append(grabs, g)
			}
			g.titles = append(g.titles, title)
			if _, done := f.Done[id]; !done && !queued[id] && f.Tries[id].Count < FileTries {
				look = true
			}
		}
	}
	if !look {
		return nil, errors.Join(errs...)
	}
	folder := map[string]string{}
	for page := 1; page <= 1000; page++ {
		var res struct {
			Entries []struct {
				Name string `json:"name"`
				Hash string `json:"info_hash"`
			} `json:"entries"`
			Pages int `json:"total_pages"`
		}
		if err := w.decypharrCall(ctx, http.MethodGet, fmt.Sprintf("/api/browse/__all__?limit=100&page=%d", page), nil, &res); err != nil {
			return nil, errors.Join(append(errs, err)...)
		}
		for _, e := range res.Entries {
			folder[strings.ToUpper(e.Hash)] = e.Name
		}
		if len(res.Entries) == 0 || page >= res.Pages {
			break
		}
	}
	var out []finished
	newer := map[string]bool{} // titles a newer grab came for
	for _, g := range grabs {
		name := folder[g.id]
		if name == "" {
			continue // it never came, or not yet
		}
		newest := false
		for _, t := range g.titles {
			newest = newest || !newer[t]
			newer[t] = true
		}
		if newest && !queued[g.id] {
			out = append(out, finished{Hash: g.id, Category: g.app, IsComplete: true, ContentPath: name})
		}
	}
	return out, errors.Join(errs...)
}

// notReady is an app that isn't up, or has no key yet.
type notReady struct{ error }

// fileGrab is FileLinks for one of them.
func (w *Wirer) fileGrab(ctx context.Context, g finished, f *Filed, r *FileReport, now time.Time) error {
	id, ok := strings.ToUpper(g.Hash), scanCommand[g.Category] != ""
	if !ok || !g.IsComplete || g.Hash == "" || !w.has(g.Category) {
		return nil
	}
	if _, done := f.Done[id]; done {
		return nil
	}
	key, err := w.ready(ctx, g.Category)
	if err != nil {
		return notReady{err}
	}
	swap, ours := w.Swaps[strings.ToLower(g.Hash)]
	ours = ours && g.Category == "sonarr" && w.Links != nil
	imported := false
	if !ours { // a pack of ours may have been filed from before, for other episodes
		imported, err = w.importedFrom(ctx, g.Category, key, id)
	}
	if err != nil {
		return err
	}
	if imported {
		f.Done[id] = now
		delete(f.Tries, id)
		r.Filed++
		w.moved(g)
		return nil
	}
	try := f.Tries[id]
	switch {
	case try.Count >= FileTries:
		r.GaveUp++
		return nil
	case try.Count > 0 && now.Sub(try.Last) < try.wait():
		r.Waiting++
		return nil
	}
	name := path.Base(strings.TrimRight(g.ContentPath, "/"))
	if name == "" || name == "." || name == ".." || name == "/" {
		return nil
	}
	folder := path.Join(decypharrconf.StrmDir, name)
	if g.Category == "radarr" && w.Links != nil || ours {
		var state filing
		if ours {
			state, err = w.fileSeason(ctx, key, id, folder, swap)
		} else {
			state, err = w.fileFilm(ctx, key, id, folder)
		}
		if err != nil {
			return err
		}
		if state == filed {
			f.Done[id] = now
			delete(f.Tries, id)
			r.Filed++
			w.moved(g)
			return nil
		}
		if state == asked {
			f.Tries[id] = FileTry{Count: try.Count + 1, Last: now}
			r.Asked++
			w.moved(g)
		} else {
			f.Tries[id] = try.nothingYet(now)
			r.Waiting++
		}
		return nil
	}
	body := map[string]any{
		"name":             scanCommand[g.Category],
		"path":             folder,
		"downloadClientId": id,
		"importMode":       "Copy",
	}
	if err := w.call(ctx, g.Category, key, http.MethodPost, "command", body, nil); err != nil {
		return err
	}
	f.Tries[id] = FileTry{Count: try.Count + 1, Last: now}
	r.Asked++
	w.moved(g)
	return nil
}

func (w *Wirer) moved(g finished) {
	w.Moved = append(w.Moved, SentLink{App: g.Category, Hash: g.Hash})
}

// titleOf is the film or show a download is for, as what was sent says, or else the app's history; 0 when neither does.
func (w *Wirer) titleOf(ctx context.Context, l SentLink) (int, error) {
	if l.ID > 0 {
		return l.ID, nil
	}
	if s, ok := w.Swaps[strings.ToLower(l.Hash)]; ok && s.ID > 0 && s.App == l.App {
		return s.ID, nil
	}
	key, err := w.ready(ctx, l.App)
	if err != nil {
		return 0, err
	}
	var res struct {
		Records []struct {
			MovieID  int `json:"movieId"`
			SeriesID int `json:"seriesId"`
		} `json:"records"`
	}
	q := url.Values{"downloadId": {strings.ToUpper(l.Hash)}, "pageSize": {"50"}}
	if err := w.call(ctx, l.App, key, http.MethodGet, "history?"+q.Encode(), nil, &res); err != nil {
		return 0, err
	}
	for _, r := range res.Records {
		if id := r.MovieID + r.SeriesID; id > 0 {
			return id, nil
		}
	}
	return 0, nil
}

// importedFrom is whether the app's history has a grab's download filed
// (downloadFolderImported).
func (w *Wirer) importedFrom(ctx context.Context, id, key, download string) (bool, error) {
	var res struct {
		Records []struct {
			EventType string `json:"eventType"`
		} `json:"records"`
	}
	q := url.Values{"downloadId": {download}, "pageSize": {"50"}}
	if err := w.call(ctx, id, key, http.MethodGet, "history?"+q.Encode(), nil, &res); err != nil {
		return false, err
	}
	for _, rec := range res.Records {
		if rec.EventType == "downloadFolderImported" {
			return true, nil
		}
	}
	return false, nil
}
