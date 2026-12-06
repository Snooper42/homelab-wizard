// Look it up, for Needs a look: albums on MusicBrainz, films and shows in Radarr, Sonarr or Jellyfin.

package library

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// FindAlbums is Name these songs' Look it up: the albums MusicBrainz
// has by that name and artist, for the person to pick the one these songs
// are. Only the two names typed are sent.
func FindAlbums(ctx context.Context, artist, album string) ([]media.Album, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return media.FindAlbums(ctx, nil, artist, album)
}

// FindTitles is It's a film…'s and It's an episode…'s Look it up:
// kind "movie" or "show", and the films or shows Radarr, Sonarr, or
// Jellyfin find for what's typed, for the person to pick one.
func FindTitles(ctx context.Context, root, kind, term string) ([]media.Title, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return media.FindTitles(ctx, nil, kind, term, TitleSources(ctx, root))
}

// TitleSources are the apps here that can look a title up: Radarr and
// Sonarr while they run (each with the key in its config.xml), and
// Jellyfin when Settings has its API key. A test sets its own.
var TitleSources = func(ctx context.Context, root string) []media.TitleSource {
	env := core.Env(root)
	var out []media.TitleSource
	if c, err := core.Catalog(root); err == nil {
		if _, containers, err := core.Containers(ctx); err == nil {
			home, _ := os.UserHomeDir()
			apps := wiring.New(c, containers, env, home).Apps
			for _, id := range []string{"radarr", "sonarr"} {
				if app, ok := apps[id]; ok {
					out = append(out, media.TitleSource{App: id, URL: app.URL, Key: media.ArrKey(app.ConfigDir)})
				}
			}
		}
	}
	if key := strings.TrimSpace(env["JELLYFIN_API_KEY"]); key != "" {
		port := strings.TrimSpace(env["JELLYFIN_PORT"])
		if port == "" {
			port = "8096"
		}
		out = append(out, media.TitleSource{App: "jellyfin", URL: "http://127.0.0.1:" + port, Key: key})
	}
	return out
}
