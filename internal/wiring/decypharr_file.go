package wiring

// Filing Decypharr's links: Tidy Up files the household's downloads, so
// Connect apps turns Sonarr's and Radarr's own import (Completed Download
// Handling) off, and the apps would never file a link Decypharr finished.
// So the homelab asks them to, for each finished grab of Decypharr's alone:
// Sonarr's DownloadedEpisodesScan, Radarr's DownloadedMoviesScan, on the
// link folder (/downloads/strm/<name>, decypharrconf.FolderNaming), with
// the grab's download ID, copying the link into the library. The apps
// match it to the episode or film by that ID, and import .strm files
// (both skip the sample check for them). It replaces the Mac's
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
}

// FileTries is how many times a grab is asked to be filed; FileEvery is
// how long between two asks: an app that can't match it says so in its
// own Activity, and it isn't asked forever.
const (
	FileTries = 4
	FileEvery = 10 * time.Minute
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
	sort.Slice(grabs, func(i, j int) bool { return grabs[i].Hash < grabs[j].Hash })
	// One that can't be filed doesn't hold back the others, nor what's asked for next: one the app itself fails on counts
	// as a try. An app that doesn't answer at all is left until the next round.
	var errs []error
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
		return nil
	}
	try := f.Tries[id]
	switch {
	case try.Count >= FileTries:
		r.GaveUp++
		return nil
	case try.Count > 0 && now.Sub(try.Last) < FileEvery:
		r.Waiting++
		return nil
	}
	name := path.Base(strings.TrimRight(g.ContentPath, "/"))
	if name == "" || name == "." || name == "/" {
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
			return nil
		}
		f.Tries[id] = FileTry{Count: try.Count + 1, Last: now}
		if state == asked {
			r.Asked++
		} else {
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
	return nil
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
