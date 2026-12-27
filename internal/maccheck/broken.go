package maccheck

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
)

// brokenHandedBack is whether what Decypharr couldn't finish is still in the list of the app that asked for it, a day
// on: stall rescue hands it back after 6 hours.
func brokenHandedBack(ctx context.Context, m *Machine) Result {
	c, up := m.App("decypharr")
	if !up {
		return notInstalled
	}
	var held []struct {
		Hash  string `json:"hash"`
		State string `json:"state"`
		Added int64  `json:"added_on"`
	}
	token := decypharrconf.Token(mounted(c, "/app"), m.Env["DECYPHARR_API_TOKEN"])
	if !m.ask(ctx, c, decypharrconf.Port, "/api/v2/torrents/info", "Authorization", "Bearer "+token, &held) {
		return cantTell("Decypharr didn't say")
	}
	broke := map[string]bool{}
	for _, h := range held {
		if h.State == "error" && m.Now.Sub(time.Unix(h.Added, 0)) > 24*time.Hour {
			broke[strings.ToLower(h.Hash)] = true
		}
	}
	listed, asked := 0, 0
	for _, a := range []struct {
		id, api string
		port    int
	}{{"sonarr", "v3", 8989}, {"radarr", "v3", 7878}, {"lidarr", "v1", 8686}} {
		c, up := m.App(a.id)
		if !up {
			continue
		}
		var page struct {
			Records []struct {
				DownloadID string `json:"downloadId"`
			} `json:"records"`
		}
		if !m.ask(ctx, c, a.port, "/api/"+a.api+"/queue?pageSize=500", "X-Api-Key", downloads.Key(mounted(c, "/config")), &page) {
			continue
		}
		asked++
		seen := map[string]bool{} // a season is one download, listed once an episode
		for _, r := range page.Records {
			if id := strings.ToLower(r.DownloadID); broke[id] && !seen[id] {
				seen[id] = true
				listed++
			}
		}
	}
	switch {
	case listed > 0:
		return no("%d broken over a day, %d still listed", len(broke), listed)
	case asked == 0 && len(broke) > 0:
		return cantTell("%d broken over a day; Sonarr, Radarr and Lidarr didn't say", len(broke))
	}
	return ok("%d broken over a day, none still listed", len(broke))
}

// mounted is the folder here that the container has at target; "" with none.
func mounted(c docker.Container, target string) string {
	for _, mount := range c.Mounts {
		if mount.Target == target {
			return filepath.Clean(mount.Source)
		}
	}
	return ""
}

// ask reads one of an app's lists at its port here, signed in with a header that stays in the request.
func (m *Machine) ask(ctx context.Context, c docker.Container, port int, path, header, value string, into any) bool {
	for _, p := range c.Ports {
		if p.Port != port || p.HostPort == 0 {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(p.HostPort)+path, nil)
		if err != nil {
			return false
		}
		req.Header.Set(header, value)
		resp, err := m.HTTP.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into) == nil
	}
	return false
}
