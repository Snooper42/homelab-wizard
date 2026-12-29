package mediacmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Lidarr's albums come from TorBox as real songs, and Decypharr writes each
// song under its final name from its first byte: an interrupted one looks
// finished. So before the inbox sweeps, Decypharr is asked which albums it
// hasn't finished, and the inbox leaves those where they are.

// decypharrHolds is what the inbox waits for in Decypharr's music folder:
// each album not finished, or the whole folder while Decypharr can't say
// (a is nil when it is stopped).
func decypharrHolds(ctx context.Context, a *wiring.App, env map[string]string, root, home string) []torrentHold {
	folder := filepath.Join(downloadsRoot(env, root, home), wiring.DecypharrMusic)
	if a == nil {
		return []torrentHold{{Path: folder, Why: "waiting: Decypharr isn't running, and it may still have albums to finish"}}
	}
	albums, err := decypharrList(ctx, *a, env, wiring.DecypharrMusic)
	if err != nil {
		return []torrentHold{{Path: folder, Why: fmt.Sprintf("waiting: Decypharr couldn't be read (%v), so its albums stay put until it can", err)}}
	}
	var out []torrentHold
	for _, g := range albums {
		if g.State == "pausedUP" { // finished, as Decypharr says it
			continue
		}
		why := "still downloading in Decypharr"
		if g.State == "error" {
			why = "Decypharr couldn't finish it"
		}
		// Its folder is its name, less a song's or video's ending
		// (decypharrconf.FolderNaming). Either may be the one there.
		names := []string{g.Name}
		if bare := strings.TrimSuffix(g.Name, filepath.Ext(g.Name)); bare != g.Name && bare != "" {
			names = append(names, bare)
		}
		for _, n := range names {
			if n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\`) {
				continue
			}
			out = append(out, torrentHold{Path: filepath.Join(folder, n), Why: why})
		}
	}
	return out
}

// decypharrList is Decypharr's own queue, one app's part of it or ("") all, read as qBittorrent's
// is (its API speaks qBittorrent's), signed in with its token.
func decypharrList(ctx context.Context, a wiring.App, env map[string]string, category string) ([]qbitTorrent, error) {
	token, err := decypharrconf.OwnToken(a.ConfigDir, env["DECYPHARR_API_TOKEN"])
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, fmt.Errorf("no sign-in token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.URL, "/")+"/api/v2/torrents/info?category="+url.QueryEscape(category), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("it isn't answering")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("it answered %s", resp.Status)
	}
	var out []qbitTorrent
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("its answer couldn't be read")
	}
	return out, nil
}
