package wiring

// The film among a grab's links. A release can hold the film with its
// trailer, deleted scenes and other clips, each a link of its own. Radarr
// can't tell them apart (a .strm file says nothing of its length), and its
// folder scan files every one as the film in turn, so the last one stays:
// a film asked for came back as a two-minute clip (the owner, Dec 22). So
// each link is opened, and Radarr is given the one as long as the film.

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

// LinkFolder reads a grab's link folder (its path as Radarr knows it):
// each link's address by its path.
type LinkFolder func(ctx context.Context, folder string) (map[string]string, error)

// tooShort is the part of a film's own length under which a video isn't
// it. A cut of the film can run shorter, no trailer comes near.
const tooShort = 0.6

// smallFilm is the least a minute of film takes, for a video whose header
// doesn't say how long it is: 100 minutes in under 300 MB is no film.
const smallFilm = 3_000_000

// maxLinks is how many of a folder's links are opened, at most.
const maxLinks = 40

// A video is the film, isn't, or can't be told.
type isFilm int

const (
	unsure isFilm = iota
	film
	notFilm
)

func judge(v links.Video, runtime int) isFilm {
	switch {
	case runtime < 5: // Radarr doesn't know the film's length
		return unsure
	case v.Minutes > 0 && v.Minutes < float64(runtime)*tooShort:
		return notFilm
	case v.Minutes > 0:
		return film
	case v.Size > 0 && v.Size < int64(runtime)*smallFilm:
		return notFilm
	}
	return unsure
}

// How a film's grab stands after a look at its links.
type filing int

const (
	nothing filing = iota // no link is the film yet: it stays wanted
	asked                 // Radarr was asked to file it now
	filed                 // Radarr filed it before
)

// fileFilm has Radarr file the film among a grab's links.
func (w *Wirer) fileFilm(ctx context.Context, key, download, folder string) (filing, error) {
	id, err := w.filmOf(ctx, key, download)
	if err != nil || id == 0 {
		return nothing, err
	}
	if done, err := w.filedFrom(ctx, "radarr", key, id, folder, time.Time{}); err != nil || done {
		return filed, err
	}
	at, err := w.Links(ctx, folder)
	if err != nil {
		return nothing, err
	}
	if len(at) == 0 {
		return nothing, nil // not written yet
	}
	var m struct {
		Runtime int `json:"runtime"`
	}
	if err := w.call(ctx, "radarr", key, http.MethodGet, "movie/"+strconv.Itoa(id), nil, &m); err != nil {
		return nothing, err
	}
	var items []resource
	q := url.Values{"folder": {folder}, "filterExistingFiles": {"false"}}
	if err := w.call(ctx, "radarr", key, http.MethodGet, "manualimport?"+q.Encode(), nil, &items); err != nil {
		return nothing, err
	}
	var look []string
	for i, it := range items {
		if p, _ := it["path"].(string); at[p] != "" && i < maxLinks {
			look = append(look, at[p])
		}
	}
	seen := w.probe(ctx, look)
	if ctx.Err() != nil {
		return nothing, ctx.Err()
	}
	var best, maybe resource
	var bestSize int64
	unknown := 0
	for i, it := range items {
		p, _ := it["path"].(string)
		v, plays := seen[at[p]]
		if at[p] == "" || i >= maxLinks || !plays {
			continue
		}
		switch judge(v, m.Runtime) {
		case film:
			if best == nil || v.Size > bestSize { // the largest of two whole copies
				best, bestSize = it, v.Size
			}
		case unsure:
			maybe = it
			unknown++
		}
	}
	if best == nil && unknown == 1 {
		best = maybe // the only one that can be the film
	}
	if best == nil {
		return nothing, nil
	}
	file := map[string]any{
		"path": best["path"], "folderName": path.Base(folder), "movieId": id, "downloadId": download,
		"quality": best["quality"], "languages": best["languages"], "releaseGroup": best["releaseGroup"], "indexerFlags": best["indexerFlags"],
	}
	if q := w.sentQuality(download, best["quality"]); q != nil {
		file["quality"] = q
	}
	dropNil(file)
	body := map[string]any{"name": "ManualImport", "importMode": "copy", "files": []any{file}}
	return asked, w.call(ctx, "radarr", key, http.MethodPost, "command", body, nil)
}

// probesAtOnce is how many of a download's links are opened at a time: a season of 25 one by one took minutes.
const probesAtOnce = 4

// probe opens each link, and is what those that play are, by address.
func (w *Wirer) probe(ctx context.Context, addresses []string) map[string]links.Video {
	seen, base := map[string]links.Video{}, w.Apps["decypharr"].URL
	var mu sync.Mutex
	var wg sync.WaitGroup
	slot := make(chan struct{}, probesAtOnce)
	for _, a := range addresses {
		slot <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slot; wg.Done() }()
			v, err := links.Probe(ctx, w.HTTP, base, a)
			if err != nil {
				return
			}
			mu.Lock()
			seen[a] = v
			mu.Unlock()
		}()
	}
	wg.Wait()
	return seen
}

// filmOf is the film Radarr grabbed a download for; 0 when its history
// doesn't say.
func (w *Wirer) filmOf(ctx context.Context, key, download string) (int, error) {
	var res struct {
		Records []struct {
			MovieID int `json:"movieId"`
		} `json:"records"`
	}
	q := url.Values{"downloadId": {download}, "pageSize": {"50"}}
	if err := w.call(ctx, "radarr", key, http.MethodGet, "history?"+q.Encode(), nil, &res); err != nil {
		return 0, err
	}
	for _, r := range res.Records {
		if r.MovieID > 0 {
			return r.MovieID, nil
		}
	}
	return 0, nil
}

// filedFrom is whether Radarr has filed the film from this link folder. Its
// history names the download only while Radarr still follows it, so the
// folder is what tells, and a film is never filed twice. The same for a
// show in Sonarr. Only what was filed after since counts.
func (w *Wirer) filedFrom(ctx context.Context, app, key string, id int, folder string, since time.Time) (bool, error) {
	var records []struct {
		EventType string    `json:"eventType"`
		Date      time.Time `json:"date"`
		Data      struct {
			DroppedPath string `json:"droppedPath"`
		} `json:"data"`
	}
	if err := w.call(ctx, app, key, http.MethodGet, map[string]string{"radarr": "history/movie?movieId=", "sonarr": "history/series?seriesId="}[app]+strconv.Itoa(id), nil, &records); err != nil {
		return false, err
	}
	for _, r := range records {
		if r.EventType == "downloadFolderImported" && !r.Date.Before(since) && strings.HasPrefix(r.Data.DroppedPath, folder+"/") {
			return true, nil
		}
	}
	return false, nil
}
