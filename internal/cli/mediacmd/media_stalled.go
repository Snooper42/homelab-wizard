package mediacmd

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Stall rescue (arr item 2c; the owner, Nov 20: requests used to stall,
// most often on a release nobody shares). A torrent qBittorrent can't get
// anywhere with (stalledDL: no one to download from; metaDL: never got
// started) or that broke partway (error), and that hasn't moved for STALL_RESCUE_HOURS (6 unless set; 0 or
// off turns this off) is handed back to the app that asked for it: removed
// from qBittorrent with its files, its release blocklisted so it isn't
// picked again, and the app searches for another (the queue's own Remove,
// as its page does: removeFromClient, blocklist, skipRedownload=false;
// Sonarr's QueueController). A torrent that moves, one stuck a short while,
// and one no app's queue lists (added by hand) are left alone.
//
// What Decypharr couldn't finish goes the same way (the owner's Mac, Dec 26, 2026: eight of Sonarr's sat there for
// weeks as "qBittorrent is reporting an error", which is Decypharr's name to Sonarr): it never tries one again itself.

// stallAfter is how long a stuck torrent waits before it is rescued; 0 off.
func stallAfter(env map[string]string) time.Duration {
	v := strings.ToLower(strings.TrimSpace(env["STALL_RESCUE_HOURS"]))
	switch v {
	case "":
		return 6 * time.Hour
	case "0", "off", "false", "no":
		return 0
	}
	h, err := strconv.ParseFloat(v, 64)
	if err != nil || h < 0 {
		return 6 * time.Hour
	}
	return time.Duration(h * float64(time.Hour))
}

// stuckInQbit adds the torrents qBittorrent can't get anywhere with, by hash; none when it can't be read.
func stuckInQbit(ctx context.Context, client *http.Client, apps map[string]wiring.App, env map[string]string, now time.Time, after time.Duration, stuck map[string]qbitTorrent) {
	q, ok := apps["qbittorrent"]
	if !ok {
		return
	}
	torrents, err := qbitList(ctx, client, qbitURL(q, env), env)
	if err != nil {
		return
	}
	// A finished one in trouble too means the drive is, not the downloads: those would only break again.
	drive := slices.ContainsFunc(torrents, func(t qbitTorrent) bool {
		return t.State == "missingFiles" || t.State == "error" && t.Progress >= 1
	})
	for _, t := range torrents {
		if t.Hash != "" && t.Stuck(now, after) && !(drive && t.Broken()) {
			stuck[strings.ToLower(t.Hash)] = t
		}
	}
}

// decypharrEnding is what a download's folder leaves off its name (Decypharr's RemoveExtension): "Show.720p" keeps its end.
var decypharrEnding = regexp.MustCompile(`(?i)\.(?:mkv|mp4|m4v|avi|mov|wmv|webm|mpe?g|ts|m2ts|iso|flv|flac|mp3|m4a|m4b|aac|ogg|opus|wav|wma|alac|aiff?|ape|dsf)$`)

// stuckInDecypharr adds those Decypharr gave up on, by hash. Its queue is apart from what plays: taking one out leaves
// every link in the library. But it takes the download's folder too, which it names after the download, so one is left
// where that folder could be more than its own.
func stuckInDecypharr(ctx context.Context, apps map[string]wiring.App, env map[string]string, now time.Time, after time.Duration, stuck map[string]qbitTorrent) {
	a, ok := apps["decypharr"]
	if !ok {
		return
	}
	all, err := decypharrList(ctx, a, env, "")
	if err != nil {
		return
	}
	folder := func(t qbitTorrent) string {
		return strings.ToLower(t.Category + "/" + decypharrEnding.ReplaceAllString(t.Name, ""))
	}
	good := map[string]bool{}
	for _, t := range all {
		if t.State != "error" {
			good[folder(t)] = true
		}
	}
	for _, t := range all {
		own := strings.Trim(decypharrEnding.ReplaceAllString(t.Name, ""), ". ") != "" && !strings.ContainsAny(t.Name, "/\\")
		if t.State != "error" || t.Hash == "" || !own || good[folder(t)] || t.AddedOn <= 0 || now.Sub(time.Unix(t.AddedOn, 0)) < after {
			continue
		}
		t.Progress = 0 // got to TorBox but not from there counts as broken too
		stuck[strings.ToLower(t.Hash)] = t
	}
}

// rescueStalledIn hands each stuck download back to the app that asked for it, saying in words what it did; nothing
// when it is off, or for an app that can't be read. best: Best versions looks for films and episodes, so Radarr and
// Sonarr don't pick a worse one first when a link broke. drive: the downloads folder is there; with it away, Decypharr can't finish any.
func rescueStalledIn(ctx context.Context, apps map[string]wiring.App, env map[string]string, now time.Time, best, drive bool) []string {
	after := stallAfter(env)
	if after == 0 {
		return nil
	}
	client := &http.Client{Timeout: 20 * time.Second}
	stuck := map[string]qbitTorrent{}
	stuckInQbit(ctx, client, apps, env, now, after, stuck)
	links := map[string]qbitTorrent{}
	if drive {
		stuckInDecypharr(ctx, apps, env, now, after, links)
	}
	if len(stuck)+len(links) == 0 {
		return nil
	}
	var said []string
	for _, aq := range arrQueues {
		a, ok := apps[aq.ID]
		if !ok {
			continue
		}
		key := arrKey(a.ConfigDir)
		if key == "" || a.URL == "" {
			continue
		}
		var page struct {
			Records []struct {
				ID         int    `json:"id"`
				DownloadID string `json:"downloadId"`
				Title      string `json:"title"`
			} `json:"records"`
		}
		if err := arrGet(ctx, client, a.URL, "/api/"+aq.API+"/queue?pageSize=500", key, &page); err != nil {
			continue
		}
		for _, r := range page.Records {
			id := strings.ToLower(r.DownloadID)
			t, ok := stuck[id]
			link, isLink := links[id]
			if isLink {
				t = link
			} else if !ok {
				continue
			}
			skip := isLink && best && (aq.ID == "radarr" || aq.ID == "sonarr")
			to := fmt.Sprintf("/api/%s/queue/%d?removeFromClient=true&blocklist=true&skipRedownload=%t", aq.API, r.ID, skip)
			if err := arrDo(ctx, client, http.MethodDelete, a.URL, to, key); err != nil {
				continue
			}
			delete(stuck, id)
			delete(links, id)
			name := r.Title
			if name == "" {
				name = t.Name
			}
			if skip {
				said = append(said, fmt.Sprintf("The download of “%s” broke, so another is being looked for.", name))
				continue
			}
			if t.Broken() {
				said = append(said, fmt.Sprintf("The download of “%s” broke, so %s is looking for another.", name, a.Name))
				continue
			}
			said = append(said, fmt.Sprintf("Nobody was sharing “%s” for %s, so %s is looking for another.", name, plainHours(after), a.Name))
		}
	}
	return said
}

// plainHours is a duration as people say it: "6 hours", "an hour".
func plainHours(d time.Duration) string {
	h := d.Hours()
	switch {
	case h == 1:
		return "an hour"
	case h == float64(int(h)):
		return fmt.Sprintf("%d hours", int(h))
	}
	return fmt.Sprintf("%.1f hours", h)
}

// arrDo sends one request with no body to an *arr app's API.
func arrDo(ctx context.Context, client *http.Client, method, base, path, key string) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", key)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("answered %d", resp.StatusCode)
	}
	return nil
}

// rescueStalled is stall rescue in Tidy Up's pass (beside the *arr apps'
// rest, which a stuck torrent would otherwise keep up for good): what it
// does goes into Tidy Up's Recent activity.
func (h *Cmd) rescueStalled(ctx context.Context, env map[string]string, now time.Time) {
	if stallAfter(env) == 0 {
		return
	}
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return
	}
	home, _ := os.UserHomeDir()
	st, err := os.Stat(downloadsRoot(env, h.Root, home))
	said := rescueStalledIn(ctx, apps, env, now, h.bestLooks(apps), err == nil && st.IsDir())
	if len(said) == 0 {
		return
	}
	rec := media.LoadRecord(h.Root)
	for _, s := range said {
		rec.Did("downloads", s, "", now)
	}
	_ = rec.Save(h.Root)
}
