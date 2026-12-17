package wiring

// Fetching a link again, for the weekly link check (homelab links check):
// TorBox dropped its release, so the app deletes the link, keeps the
// episode or film wanted, and searches for it again, as the Mac's
// link-keeper did. By the link's path, which is the same in the app
// (/tv/…, /movies/…).

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

// RefetchLinks has Sonarr and Radarr fetch again each link the app files
// in its library; it says how many links it asked for. A link neither app
// knows is passed over.
func (w *Wirer) RefetchLinks(ctx context.Context, files []links.LinkFile) (int, error) {
	byApp := map[string][]string{}
	for _, f := range files {
		for _, l := range libraries[:2] { // Sonarr's /tv, Radarr's /movies
			if strings.HasPrefix(f.Path, l.path+"/") && w.has(l.id) {
				byApp[l.id] = append(byApp[l.id], f.Path)
			}
		}
	}
	done := 0
	if paths := byApp["sonarr"]; len(paths) > 0 {
		n, err := w.refetchEpisodes(ctx, paths)
		done += n
		if err != nil {
			return done, err
		}
	}
	if paths := byApp["radarr"]; len(paths) > 0 {
		n, err := w.refetchFilms(ctx, paths)
		done += n
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

func (w *Wirer) refetchEpisodes(ctx context.Context, paths []string) (int, error) {
	key, err := w.ready(ctx, "sonarr")
	if err != nil {
		return 0, err
	}
	var series []struct {
		ID   int    `json:"id"`
		Path string `json:"path"`
	}
	if err := w.call(ctx, "sonarr", key, http.MethodGet, "series", nil, &series); err != nil {
		return 0, err
	}
	bySeries := map[int][]string{}
	for _, p := range paths {
		for _, s := range series {
			if s.Path != "" && strings.HasPrefix(p, strings.TrimRight(s.Path, "/")+"/") {
				bySeries[s.ID] = append(bySeries[s.ID], p)
			}
		}
	}
	done := 0
	for id, want := range bySeries {
		var files []struct {
			ID   int    `json:"id"`
			Path string `json:"path"`
		}
		if err := w.call(ctx, "sonarr", key, http.MethodGet, fmt.Sprintf("episodefile?seriesId=%d", id), nil, &files); err != nil {
			return done, err
		}
		var episodes []struct {
			ID            int `json:"id"`
			EpisodeFileID int `json:"episodeFileId"`
		}
		if err := w.call(ctx, "sonarr", key, http.MethodGet, fmt.Sprintf("episode?seriesId=%d", id), nil, &episodes); err != nil {
			return done, err
		}
		for _, p := range want {
			for _, f := range files {
				if f.Path != p {
					continue
				}
				var eps []int
				for _, e := range episodes {
					if e.EpisodeFileID == f.ID {
						eps = append(eps, e.ID)
					}
				}
				if err := w.call(ctx, "sonarr", key, http.MethodDelete, fmt.Sprintf("episodefile/%d", f.ID), nil, nil); err != nil {
					return done, err
				}
				if len(eps) > 0 {
					if err := w.call(ctx, "sonarr", key, http.MethodPut, "episode/monitor", map[string]any{"episodeIds": eps, "monitored": true}, nil); err != nil {
						return done, err
					}
					if err := w.call(ctx, "sonarr", key, http.MethodPost, "command", map[string]any{"name": "EpisodeSearch", "episodeIds": eps}, nil); err != nil {
						return done, err
					}
				}
				done++
			}
		}
	}
	return done, nil
}

func (w *Wirer) refetchFilms(ctx context.Context, paths []string) (int, error) {
	key, err := w.ready(ctx, "radarr")
	if err != nil {
		return 0, err
	}
	var movies []struct {
		ID        int `json:"id"`
		MovieFile *struct {
			ID   int    `json:"id"`
			Path string `json:"path"`
		} `json:"movieFile"`
	}
	if err := w.call(ctx, "radarr", key, http.MethodGet, "movie", nil, &movies); err != nil {
		return 0, err
	}
	done := 0
	for _, p := range paths {
		for _, m := range movies {
			if m.MovieFile == nil || m.MovieFile.Path != p {
				continue
			}
			if err := w.call(ctx, "radarr", key, http.MethodDelete, fmt.Sprintf("moviefile/%d", m.MovieFile.ID), nil, nil); err != nil {
				return done, err
			}
			if err := w.call(ctx, "radarr", key, http.MethodPut, "movie/editor", map[string]any{"movieIds": []int{m.ID}, "monitored": true}, nil); err != nil {
				return done, err
			}
			if err := w.call(ctx, "radarr", key, http.MethodPost, "command", map[string]any{"name": "MoviesSearch", "movieIds": []int{m.ID}}, nil); err != nil {
				return done, err
			}
			done++
		}
	}
	return done, nil
}
