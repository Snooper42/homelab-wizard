package mediacmd

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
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
// One qBittorrent stopped in error is another matter: it says so when it can't write, with the drive full, read-only or
// away, and the release is good (tried, Dec 31, 2026: four albums at 90% thrown away and blocklisted). So it is left
// alone until there is room again, then started again; only when it stops once more, and others have come in since, is
// the release to blame.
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

// dlDrive is the downloads drive as it is now: there is false while it is away or can't be written to, or its room
// can't be told. keep is what the apps leave free on it (IMPORT_MIN_FREE_GB).
type dlDrive struct {
	there      bool
	free, keep uint64
}

// takesLinks is whether a link file still fits; spare is the room for whole files.
func (d dlDrive) takesLinks() bool { return d.there && d.free >= 1<<30 }

func (d dlDrive) spare() int64 {
	if !d.takesLinks() || d.free <= d.keep {
		return 0
	}
	return int64(min(d.free-d.keep, 1<<62)) // #nosec G115 -- capped
}

// startAgain is how long after a broken download was started again it is once more, while nothing says whose fault it is.
const startAgain = 24 * time.Hour

// stuckInQbit adds the torrents qBittorrent can't get anywhere with, by hash; none when it can't be read.
// started is when each that stopped in error was last started again, which this keeps.
func stuckInQbit(ctx context.Context, client *http.Client, apps map[string]wiring.App, env map[string]string, now time.Time, after time.Duration, d dlDrive, started map[string]time.Time, stuck map[string]qbitTorrent) {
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
	here := map[string]bool{}
	spare := d.spare()
	var again []string
	for _, t := range torrents {
		id := strings.ToLower(t.Hash)
		here[id] = true
		if id == "" || !t.Stuck(now, after) {
			continue
		}
		if !t.Broken() {
			stuck[id] = t
			continue
		}
		if drive || spare <= 0 {
			continue
		}
		at, tried := started[id]
		switch {
		case tried && now.Sub(at) >= after && cameSince(torrents, at):
			stuck[id] = t
		case (!tried || now.Sub(at) >= startAgain) && t.AmountLeft <= spare:
			spare -= t.AmountLeft
			again = append(again, id)
		}
	}
	for id := range started {
		if !here[id] {
			delete(started, id)
		}
	}
	if len(again) > 0 && downloads.QbitStart(ctx, client, qbitURL(q, env), env, again) == nil {
		for _, id := range again {
			started[id] = now
		}
	}
}

// cameSince is whether qBittorrent has written anything since at: a download finished, or one is moving.
func cameSince(torrents []qbitTorrent, at time.Time) bool {
	return slices.ContainsFunc(torrents, func(t qbitTorrent) bool {
		moving := t.Progress < 1 && (t.State == "downloading" || t.State == "forcedDL") && t.LastActivity > at.Unix()
		return moving || t.Progress >= 1 && t.CompletionOn > at.Unix()
	})
}

// decypharrEnding is what a download's folder leaves off its name (Decypharr's RemoveExtension): "Show.720p" keeps its end.
var decypharrEnding = regexp.MustCompile(`(?i)\.(?:mkv|mp4|m4v|avi|mov|wmv|webm|mpe?g|ts|m2ts|iso|flv|flac|mp3|m4a|m4b|aac|ogg|opus|wav|wma|alac|aiff?|ape|dsf)$`)

// stuckInDecypharr adds those Decypharr gave up on, by hash. Its queue is apart from what plays: taking one out leaves
// every link in the library. But it takes the download's folder too, which it names after the download, so one is left
// where that folder could be more than its own. With no room, what it couldn't write is no fault of the release.
func stuckInDecypharr(ctx context.Context, apps map[string]wiring.App, env map[string]string, now time.Time, after time.Duration, d dlDrive, stuck map[string]qbitTorrent) {
	a, ok := apps["decypharr"]
	if !ok || !d.takesLinks() {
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
		if t.Category == wiring.DecypharrMusic && d.spare() <= 0 {
			continue // whole files, not links
		}
		if t.State != "error" || t.Hash == "" || !own || good[folder(t)] || t.AddedOn <= 0 || now.Sub(time.Unix(t.AddedOn, 0)) < after {
			continue
		}
		t.Progress = 0 // got to TorBox but not from there counts as broken too
		stuck[strings.ToLower(t.Hash)] = t
	}
}

// rescueStalledIn hands each stuck download back to the app that asked for it, saying in words what it did; nothing
// when it is off, or for an app that can't be read. best: Best versions looks for films and episodes, so Radarr and
// Sonarr don't pick a worse one first when a link broke. d is the downloads drive, started as stuckInQbit keeps it.
func rescueStalledIn(ctx context.Context, apps map[string]wiring.App, env map[string]string, now time.Time, best bool, d dlDrive, started map[string]time.Time) []string {
	said, _, _ := rescueFrom(ctx, apps, env, now, best, d, started)
	return said
}

// rescueFrom is rescueStalledIn, with those of Decypharr's that no app here lists; whole is whether every app was read
// to its end, so that nobody's means nobody's.
func rescueFrom(ctx context.Context, apps map[string]wiring.App, env map[string]string, now time.Time, best bool, d dlDrive, started map[string]time.Time) (said, nobodys []string, whole bool) {
	after := stallAfter(env)
	if after == 0 {
		return nil, nil, false
	}
	client := &http.Client{Timeout: 20 * time.Second}
	stuck := map[string]qbitTorrent{}
	stuckInQbit(ctx, client, apps, env, now, after, d, started, stuck)
	links := map[string]qbitTorrent{}
	stuckInDecypharr(ctx, apps, env, now, after, d, links)
	if len(stuck)+len(links) == 0 {
		return nil, nil, false
	}
	whole = d.takesLinks()
	listed := map[string]bool{}
	for _, aq := range arrQueues {
		a, ok := apps[aq.ID]
		if !ok {
			continue
		}
		key := arrKey(a.ConfigDir)
		if key == "" || a.URL == "" {
			whole = false
			continue
		}
		var page struct {
			Total   int `json:"totalRecords"`
			Records []struct {
				ID         int    `json:"id"`
				DownloadID string `json:"downloadId"`
				Title      string `json:"title"`
			} `json:"records"`
		}
		if err := arrGet(ctx, client, a.URL, "/api/"+aq.API+"/queue?pageSize=500", key, &page); err != nil {
			whole = false
			continue
		}
		whole = whole && page.Total <= len(page.Records)
		for _, r := range page.Records {
			id := strings.ToLower(r.DownloadID)
			listed[id] = true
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
	for id := range links {
		if !listed[id] {
			nobodys = append(nobodys, id)
		}
	}
	slices.Sort(nobodys)
	return said, nobodys, whole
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

const (
	// queueFills is how long after an app started its queue is whole: it asks Decypharr once a minute.
	queueFills = 5 * time.Minute
	// brokenWakes is how often broken downloads wake the resting apps, at most.
	brokenWakes = 6 * time.Hour
)

// wakeForBroken starts the resting apps when Decypharr gave up on something they may have asked for, and whether it did:
// handed back only as they next woke, it waited up to 12 hours more (the owner's Mac, Dec 27: 25 of them). One no app
// listed when they were last asked wakes nothing, and an app a person stopped stays stopped.
func (h *Cmd) wakeForBroken(ctx context.Context, apps map[string]wiring.App, env map[string]string, now time.Time, d dlDrive) bool {
	rec := media.LoadRecord(h.Root)
	held := stopped.Load(stopped.Path(h.Root))
	if !d.takesLinks() || !rec.ArrResting || off(env["TIDY_ARR_REST"]) || h.JobRunning() || now.Sub(rec.BrokenWoke) < brokenWakes ||
		!slices.ContainsFunc(arrQueues, func(q downloads.Queue) bool {
			return slices.Contains(rec.ArrStopped, q.ID) && held[q.ID].Why == WhyTidy
		}) {
		return false
	}
	broken := map[string]qbitTorrent{}
	stuckInDecypharr(ctx, apps, env, now, stallAfter(env), d, broken)
	for _, id := range rec.NoAppLists {
		delete(broken, id)
	}
	if len(broken) == 0 {
		return false
	}
	rec.BrokenWoke = now.UTC()
	_ = rec.Save(h.Root)
	h.useArr(ctx, func(string) {})
	h.UI.Info("Started the resting apps: %d downloads broke, and are handed back", len(broken))
	return true
}

// rescueStalled is stall rescue in Tidy Up's pass (beside the *arr apps'
// rest, which a stuck torrent would otherwise keep up for good): what it
// does goes into Tidy Up's Recent activity.
func (h *Cmd) rescueStalled(ctx context.Context, env map[string]string, now time.Time) {
	if stallAfter(env) == 0 {
		return
	}
	apps, started, err := h.arrRunning(ctx)
	if err != nil {
		return
	}
	home, _ := os.UserHomeDir()
	d := dlDrive{keep: uint64(wiring.ImportMinimumGB(env)) << 30} // #nosec G115 -- never negative
	d.free, d.there = roomOn(downloadsRoot(env, h.Root, home))
	if h.wakeForBroken(ctx, apps, env, now, d) {
		return // their queues fill within a minute or so of starting: the next passes hand them back
	}
	again := media.LoadRecord(h.Root).StartedAgain
	if again == nil {
		again = map[string]time.Time{}
	}
	before := maps.Clone(again)
	said, nobodys, whole := rescueFrom(ctx, apps, env, now, h.bestLooks(apps), d, again)
	rec := media.LoadRecord(h.Root)
	moved := !maps.Equal(before, again)
	rec.StartedAgain = again
	for _, q := range arrQueues {
		_, up := apps[q.ID]
		whole = whole && !slices.Contains(rec.ArrStopped, q.ID) && (!up || now.Sub(started[q.ID]) >= queueFills)
	}
	if whole && !slices.Equal(nobodys, rec.NoAppLists) {
		rec.NoAppLists = nobodys
	} else if len(said) == 0 && !moved {
		return
	}
	for _, s := range said {
		rec.Did("downloads", s, "", now)
	}
	_ = rec.Save(h.Root)
}

// NightLook is when the resting apps next wake by themselves, and whether they rest.
func (h *Cmd) NightLook(now time.Time) (time.Time, bool) {
	rec := media.LoadRecord(h.Root)
	if !rec.ArrResting {
		return time.Time{}, false
	}
	if nightLook(rec.ArrRested, now) {
		return now, true
	}
	l := now.Local()
	at := time.Date(l.Year(), l.Month(), l.Day(), nightStart, 0, 0, 0, l.Location())
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at, true
}
