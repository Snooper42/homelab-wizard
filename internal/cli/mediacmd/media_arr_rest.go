package mediacmd

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/usage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// The *arr apps rest too (the owner, Nov 9: "All arr apps should rest
// unless there is something actually pending"), as Tdarr does: once nothing
// is pending, the agent stops them and notes each in data/stopped.json as
// Tidy Up's ("tidy"), which everything that starts apps by itself skips.
//
//   - Pending (any keeps them all up, as they call each other): anything in
//     a Sonarr, Radarr, Lidarr or ChaptarrNG queue; a torrent not finished in
//     qBittorrent; a Seerr or SeerrNG request approved and not yet available; and 15
//     minutes after any of these, or after they started.
//   - Links TorBox dropped, while they are renewed (links.Report.Renewing).
//   - Best versions still finding what's missing, however long ago it was asked for (wiring's Best.Seeks): its first
//     few looks, and copies sent, for a few hours at most. One nobody has counts no longer.
//   - Something that only waits doesn't: a queue in which nothing has moved
//     for two hours, or a request not found an hour and a half after it was
//     made. One film nobody has kept 1.9 GB in use for good (the owner's
//     Mac, Dec 24). It is looked for again at night, as they wake.
//   - A torrent seeding keeps qBittorrent and Gluetun up (the owner: yes),
//     not the rest.
//   - slskd running keeps Gluetun up: it has no network but Gluetun's, and
//     its downloads are asked for on its own page, not in an app's queue.
//     Kapowarr running does too while searching goes through the VPN: it leaves by Gluetun's proxy.
//   - What can't be read counts as pending: they stay up rather than stop
//     with something on the way. qBittorrent without its Web UI password
//     (QBITTORRENT_PASSWORD) can't be read, so it and Gluetun stay up.
//   - They wake once a night, at 1:00 (nightLook; the owner, Dec 28: "turn
//     on maybe at night or if request is approved"), ask for an RSS sync and
//     a search of what's missing (of albums, a few a day: media_albums.go), and stay up an hour for it; at once when Seerr or ReadMeABook has a request; and for Tidy Up's job that hands them
//     the libraries (media arr). Then they rest again once nothing is
//     pending.
//   - Someone who starts one while they rest keeps them up for three hours;
//     a stop made by a person is never undone here.
//     TIDY_ARR_REST=false keeps them up.
//
// Seerr, SeerrNG, Jellyfin and Navidrome stay up: the household opens them.

// arrCore rest together, in the order they stop; they start in the other.
var arrCore = []string{"sonarr", "radarr", "lidarr", "bazarr", "prowlarr", "flaresolverr"}

// arrTorrent are the downloaders and the tunnel they run through, stopped
// in this order (SABnzbd and qBittorrent first) and started the other way
// round. A Usenet download in SABnzbd is in an app's queue, read below.
var arrTorrent = []string{"sabnzbd", "qbittorrent", "gluetun"}

var (
	arrRestAfter = 15 * time.Minute
	// arrNightStay is how long they stay up for a wake at night: nobody needs the memory then, and better copies are
	// found while they are up.
	arrNightStay = time.Hour
	// arrLeftFor is how long one someone started keeps them up.
	arrLeftFor   = 3 * time.Hour
	arrStartWait = 2 * time.Minute
	arrAsk       = 2 * time.Second // how often a starting one is asked
	// arrStillAfter is how long a queue in which nothing moves keeps them up.
	arrStillAfter = 2 * time.Hour
	// askedFresh is how long a request keeps them up: a release often turns
	// up within the first hour (wiring's bestWaits).
	askedFresh = 90 * time.Minute
)

// arrQueues are the apps with a download queue, with their API version.
var arrQueues = downloads.Queues

// arrSearch is what each app is asked on a wake: an RSS sync, and a search
// of what's missing; Lidarr's albums and ChaptarrNG's books a few a day (searchAlbums).
var arrSearch = map[string][]string{
	"sonarr":     {"RssSync", "MissingEpisodeSearch"},
	"radarr":     {"RssSync", "MissingMoviesSearch"},
	"lidarr":     {"RssSync"},
	"chaptarrng": {"RssSync"},
}

// arrNow is what's on the way, as the apps that are up say.
type arrNow struct {
	// Pending keeps them all up: a queue, a download, a request, or
	// something that couldn't be read. Why says which, for the log.
	Pending bool
	Why     string
	// Up is the same for the page (media.UpRequest, media.UpDownload); "" for what couldn't be read.
	Up string
	// Seeding keeps qBittorrent and Gluetun up (or they couldn't be read).
	Seeding bool
	// Requests: Seerr has a request approved and not yet available; Asked
	// is when the last of them was made, or approved.
	Requests bool
	Asked    time.Time
	// Waits: what's pending is only queues and requests, which may stand
	// still for good. Queue is what's in the queues and how far, to tell
	// whether anything moves.
	Waits bool
	Queue string
}

// The readers, shared with Status's Downloads card (internal/downloads).
var (
	arrKey            = downloads.Key
	seerrKey          = downloads.SeerrKey
	arrGet            = downloads.Get
	qbitURL           = downloads.QbitURL
	qbitList          = downloads.QbitList
	errNoQbitPassword = downloads.ErrNoQbitPassword
)

type qbitTorrent = downloads.Torrent

// arrPending is what's on the way, asked of each app that is up (apps is
// wiring's view of the running ones). Seerr is asked even while the rest
// rest: its request is what wakes them.
func arrPending(ctx context.Context, apps map[string]wiring.App, env map[string]string) arrNow {
	client := &http.Client{Timeout: 10 * time.Second}
	var now arrNow
	hold := false // something else than a queue or a request
	waits := func(up, why string) {
		if !now.Pending {
			now.Pending, now.Why = true, why
		}
		if now.Up == "" {
			now.Up = up
		}
	}
	pending := func(up, why string) { hold = true; waits(up, why) }
	var moving []string
	for _, q := range arrQueues {
		a, ok := apps[q.ID]
		if !ok {
			continue
		}
		key := arrKey(a.ConfigDir)
		if key == "" || a.URL == "" {
			continue // not set up yet: nothing in its queue
		}
		var page struct {
			TotalRecords int `json:"totalRecords"`
			Records      []struct {
				ID       int     `json:"id"`
				Status   string  `json:"status"`
				State    string  `json:"trackedDownloadState"`
				Sizeleft float64 `json:"sizeleft"`
			} `json:"records"`
		}
		if err := arrGet(ctx, client, a.URL, "/api/"+q.API+"/queue?pageSize=200", key, &page); err != nil {
			pending("", fmt.Sprintf("%s's queue couldn't be read (%v)", a.Name, err))
		} else if page.TotalRecords > 0 {
			waits(media.UpDownload, fmt.Sprintf("%s has %d in its queue", a.Name, page.TotalRecords))
			moving = append(moving, fmt.Sprintf("%s %d", q.ID, page.TotalRecords))
			for _, r := range page.Records {
				moving = append(moving, fmt.Sprintf("%s %d %s %s %.0f", q.ID, r.ID, r.Status, r.State, r.Sizeleft))
			}
		}
	}
	if a, ok := apps["qbittorrent"]; ok {
		downloading, seeding, err := qbitTorrents(ctx, client, qbitURL(a, env), env)
		switch {
		case err != nil:
			// Unread, qBittorrent and its tunnel stay up; a download for
			// Sonarr, Radarr or Lidarr is in their queue, read above.
			now.Seeding = true
		case downloading > 0:
			pending(media.UpDownload, fmt.Sprintf("qBittorrent has %d downloading", downloading))
		case seeding > 0:
			now.Seeding = true
		}
	}
	if a, ok := apps["seerrng"]; ok && seerrKey(a.ConfigDir) != "" && a.URL != "" {
		games, err := downloads.Games(ctx, a)
		if err != nil {
			pending("", fmt.Sprintf("%s's games couldn't be read (%v)", a.Name, err))
		} else if len(games) > 0 {
			now.Requests = true
			if last := games[0].Created; last.After(now.Asked) {
				now.Asked = last
			}
			waits(media.UpRequest, fmt.Sprintf("%s has %d game(s) on the way", a.Name, len(games)))
		}
	}
	for _, id := range downloads.RequestPages {
		a, ok := apps[id]
		if !ok {
			continue
		}
		if key := seerrKey(a.ConfigDir); key != "" && a.URL != "" {
			var page struct {
				PageInfo struct {
					Results int `json:"results"`
				} `json:"pageInfo"`
				Results []seerrAsked `json:"results"`
			}
			if err := arrGet(ctx, client, a.URL, "/api/v1/request?take=100&sort=added&filter=processing", key, &page); err != nil {
				pending("", fmt.Sprintf("%s's requests couldn't be read (%v)", a.Name, err))
			} else if page.PageInfo.Results > 0 {
				now.Requests = true
				if t := lastAsked(page.Results); t.After(now.Asked) {
					now.Asked = t
				}
				waits(media.UpRequest, fmt.Sprintf("%s has %d request(s) on the way", a.Name, page.PageInfo.Results))
			}
		}
	}
	now.Waits = now.Pending && !hold
	if len(moving) > 0 {
		slices.Sort(moving)
		now.Queue = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(moving, "\n"))))
	}
	return now
}

// standsStill is whether what's pending only waits: nothing in a queue has
// moved for arrStillAfter, and nothing was asked for within askedFresh. It
// keeps in rec what the queues held, and since when.
func (now arrNow) standsStill(rec *media.Record, at time.Time) bool {
	if now.Queue != rec.ArrQueue {
		rec.ArrQueue, rec.ArrMoved = now.Queue, at.UTC()
	}
	return now.Waits &&
		(now.Queue == "" || at.Sub(rec.ArrMoved) >= arrStillAfter) &&
		(!now.Requests || at.Sub(now.Asked) >= askedFresh)
}

// The night's look starts at nightStart, done before Library's cleaning at 3:00 and the backup at 4:00, and may start
// until nightEnd. A computer that sleeps or is off every night gets it by day, nightMissed after they last rested.
const (
	nightStart  = 1
	nightEnd    = 6
	nightMissed = 36 * time.Hour
)

// atNight is whether at is within the night's hours, on this computer's clock.
func atNight(at time.Time) bool { h := at.Local().Hour(); return h >= nightStart && h < nightEnd }

// nightLook is whether apps resting since rested are due their look of the night.
func nightLook(rested, at time.Time) bool {
	l := at.Local()
	start := time.Date(l.Year(), l.Month(), l.Day(), nightStart, 0, 0, 0, l.Location())
	return atNight(at) && rested.Before(start) || at.Sub(rested) >= nightMissed
}

// requestsWake is whether requests on the way start the apps Library
// rested: one made or approved since they rested, or, for those not found
// by then, the night's look.
func requestsWake(asked, rested, at time.Time) bool {
	return asked.After(rested) || nightLook(rested, at)
}

// qbitTorrents counts qBittorrent's torrents still downloading (or waiting
// to: anything not finished and not paused) and those seeding.
func qbitTorrents(ctx context.Context, client *http.Client, base string, env map[string]string) (downloading, seeding int, err error) {
	torrents, err := qbitList(ctx, client, base, env)
	if err != nil {
		return 0, 0, err
	}
	for _, t := range torrents {
		switch {
		case t.Progress < 1 && !t.Stopped():
			downloading++
		case t.Progress >= 1 && !t.Stopped():
			seeding++
		}
	}
	return downloading, seeding, nil
}

// arrRunning is wiring's view of the catalog apps running now, and the
// containers' start times by app.
func (h *Cmd) arrRunning(ctx context.Context) (map[string]wiring.App, map[string]time.Time, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	running := func(id string) bool { st, _ := report.State(id); return st == detect.Running }
	started := map[string]time.Time{}
	for _, c := range containers {
		if !c.StartedAt.IsZero() {
			started[c.Service()] = c.StartedAt
		}
	}
	return wiring.AppsFrom(h.Catalog, running, h.EnvMap(), HomeDir()), started, nil
}

// arrPendingNow is arrPending; tests replace it.
var arrPendingNow = arrPending

// restArr, from the agent's minute, rests the *arr apps when nothing is
// pending, and wakes them once a night or for a Seerr request.
func (h *Cmd) restArr(ctx context.Context, env map[string]string, now time.Time) {
	if off(env["TIDY_ARR_REST"]) {
		h.arrWhy("")
		return
	}
	if h.JobRunning() {
		return
	}
	apps, started, err := h.arrRunning(ctx)
	if err != nil {
		return
	}
	path := stopped.Path(h.Root)
	rec := media.LoadRecord(h.Root)
	// Links TorBox dropped are renewed through them, a few an hour.
	renewing := links.LoadReport(links.CheckPath(h.Root)).Renewing(now) && wiring.LoadBest(wiring.BestPath(h.Root)).On
	if rec.ArrResting {
		rest := stopped.Load(path)
		for _, id := range rec.ArrStopped {
			if s, ok := rest[id]; !ok || s.Why != WhyTidy {
				// Someone started one, or said it's no longer stopped: up
				// is theirs for a while (arrLeftFor).
				h.wakeArr(ctx, func(string) {}, false)
				rec = media.LoadRecord(h.Root)
				rec.ArrLeftUp, rec.ArrWhy = true, media.UpPerson
				_ = rec.Save(h.Root)
				return
			}
		}
		switch {
		case nightLook(rec.ArrRested, now):
			h.wakeArr(ctx, func(string) {}, true)
			h.arrWhy(media.UpNight)
		case renewing:
			h.wakeArr(ctx, func(string) {}, false)
			h.arrWhy(media.UpLinks)
		default:
			if on := arrPendingNow(ctx, onlySeerr(apps), env); on.Requests && requestsWake(on.Asked, rec.ArrRested, now) {
				h.wakeArr(ctx, func(string) {}, true)
				h.arrWhy(media.UpRequest)
			}
		}
		return
	}
	// Library's Fix all asks Radarr and Sonarr to its end, which may be hours.
	if library.LoadFix(h.Root).Running() != "" {
		return
	}
	if rec.ArrLeftUp {
		if now.Sub(rec.ArrWoke) < arrLeftFor {
			return
		}
		rec.ArrLeftUp = false
	}
	held := stopped.Load(path)
	var up []string // ours to rest: running, and not stopped by anyone
	for _, id := range slices.Concat(arrCore, arrTorrent) {
		if _, ok := apps[id]; ok && !held.Has(id) {
			up = append(up, id)
		}
	}
	if len(up) == 0 {
		return
	}
	// Up a while after they started (a wake, an install, an update), and
	// after a job used them or something was last pending.
	for _, id := range up {
		if t, ok := started[id]; ok && now.Sub(t) < arrRestAfter {
			return
		}
	}
	stay := arrRestAfter
	if atNight(rec.ArrWoke) {
		stay = arrNightStay
	}
	if now.Sub(rec.ArrWoke) < stay || now.Sub(rec.ArrBusy) < arrRestAfter {
		return
	}
	if renewing {
		rec.ArrBusy, rec.ArrWhy = now.UTC(), media.UpLinks
		_ = rec.Save(h.Root)
		return
	}
	state := arrPendingNow(ctx, apps, env)
	seeks := wiring.LoadBest(wiring.BestPath(h.Root)).Seeks(now)
	if still := state.standsStill(&rec, now); seeks || state.Pending && !still {
		rec.ArrBusy, rec.ArrWhy = now.UTC(), state.Up
		if seeks {
			rec.ArrWhy = media.UpRequest
		}
		_ = rec.Save(h.Root)
		return
	}
	var rest []string
	_, soulseek := apps["slskd"]
	_, comics := apps["kapowarr"]
	needed := soulseek || comics && catalog.SearchThroughVPN(compose.MapLookup(env))
	for _, id := range up {
		if needed && id == catalog.VPNApp {
			continue
		}
		if slices.Contains(arrTorrent, id) {
			if state.Seeding {
				continue
			}
			// The battery saver's, until it is plugged in.
			if bs := battery.Load(battery.Path(h.Root)); slices.Contains(bs.Paused, id) || slices.Contains(bs.Finishing, id) {
				continue
			}
		}
		rest = append(rest, id)
	}
	if len(rest) == 0 {
		return
	}
	core.NoteBeforeRest(ctx, h.Root, apps, env, rest)
	resting := h.stopForTidy(ctx, rest, now)
	if len(resting) == 0 {
		return
	}
	rec = media.LoadRecord(h.Root)
	rec.ArrResting, rec.ArrStopped, rec.ArrRested, rec.ArrBusy = true, resting, now.UTC(), time.Time{}
	rec.ArrWhy = ""
	_ = rec.Save(h.Root)
	h.UI.Info("Resting: %s. Library starts them again at night, for a request, or for a job", strings.Join(resting, ", "))
}

// arrWhy keeps what the download apps are up for, for the page.
func (h *Cmd) arrWhy(why string) {
	rec := media.LoadRecord(h.Root)
	if rec.ArrWhy == why || (rec.ArrResting && why != "") {
		return // unchanged, or they didn't start
	}
	rec.ArrWhy = why
	_ = rec.Save(h.Root)
}

// onlySeerr is apps with only the request pages in it (Seerr, SeerrNG): what's asked while the rest rest.
func onlySeerr(apps map[string]wiring.App) map[string]wiring.App {
	out := map[string]wiring.App{}
	for _, id := range downloads.RequestPages {
		if a, ok := apps[id]; ok {
			out[id] = a
		}
	}
	return out
}

// stopForTidy stops ids in order, each noted in data/stopped.json as Tidy
// Up's first (so nothing that starts apps starts it meanwhile), and returns
// the ones it stopped. One that won't stop is taken out of the record again.
func (h *Cmd) stopForTidy(ctx context.Context, ids []string, now time.Time) []string {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	path := stopped.Path(h.Root)
	mine := stopped.Stop{Since: now.UTC().Truncate(time.Second), Why: WhyTidy}
	var done []string
	for _, id := range ids {
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		added := false
		mine.Freed = usage.Held(usage.Path(h.Root), id)
		if err := stopped.Update(path, func(r stopped.Record) bool {
			if r.Has(id) {
				return false
			}
			r[id], added = mine, true
			return true
		}); err != nil || !added {
			continue
		}
		if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "stop", a.ID); err != nil {
			h.UI.Warn("%s: couldn't stop it to rest: %v", a.Name(), err)
			_ = stopped.Update(path, func(r stopped.Record) bool {
				if s, ok := r[id]; ok && s.Why == WhyTidy && s.Since.Equal(mine.Since) {
					delete(r, id)
					return true
				}
				return false
			})
			continue
		}
		done = append(done, id)
	}
	return done
}

// wakeArr starts the *arr apps Tidy Up rested, in the order they depend on
// each other (Gluetun before qBittorrent), and with search asks Sonarr,
// Radarr and Lidarr for an RSS sync and a search of what's missing. On
// battery with the battery saver on, qBittorrent and Gluetun stay resting
// until power, as the saver would pause them again.
func (h *Cmd) wakeArr(ctx context.Context, say func(string), search bool) {
	rec := media.LoadRecord(h.Root)
	if !rec.ArrResting {
		return
	}
	path := stopped.Path(h.Root)
	onBattery, known := battery.Power()
	saver := known && onBattery && !strings.EqualFold(h.EnvMap()["BATTERY_SAVER"], "false")
	client, err := h.Docker(ctx)
	if err != nil {
		return
	}
	order := slices.Concat(arrCore, arrTorrent)
	slices.Reverse(order)
	// Prowlarr and FlareSolverr have no network but Gluetun's while searching goes through the VPN: they can't start
	// without it, on battery either.
	env := h.EnvMap()
	tunnel := (slices.Contains(rec.ArrStopped, catalog.SearchApp) || slices.Contains(rec.ArrStopped, catalog.SolverApp)) && catalog.SearchThroughVPN(compose.MapLookup(env))
	var still []string
	var woke []string
	for _, id := range order {
		if !slices.Contains(rec.ArrStopped, id) {
			continue
		}
		s, ok := stopped.Load(path)[id]
		if !ok || s.Why != WhyTidy {
			continue // started by someone, or stopped by a person since
		}
		if saver && slices.Contains(arrTorrent, id) && !(id == catalog.VPNApp && tunnel) {
			still = append(still, id)
			continue
		}
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		say("Starting " + a.Name() + ", which was resting")
		if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "start", a.ID); err != nil {
			say(fmt.Sprintf("%s didn't start: %v", a.Name(), err))
			still = append(still, id)
			continue
		}
		_ = stopped.Update(path, func(r stopped.Record) bool {
			if s, ok := r[id]; ok && s.Why == WhyTidy {
				delete(r, id)
				return true
			}
			return false
		})
		woke = append(woke, id)
	}
	rec = media.LoadRecord(h.Root)
	rec.ArrStopped, rec.ArrResting, rec.ArrWoke = still, len(still) > 0, TickNow().UTC()
	if len(still) > 0 {
		rec.ArrRested = TickNow().UTC() // the rest of it waits for power, or the next wake
	}
	_ = rec.Save(h.Root)
	if search && len(woke) > 0 {
		// ChaptarrNG doesn't rest (SeerrNG's own search goes through it), but searches with what just woke.
		h.arrSearch(ctx, append(woke, "chaptarrng"))
	}
}

// UseArr is useArr for homelab links check, which has Sonarr and Radarr
// fetch again what TorBox dropped.
func (h *Cmd) UseArr(ctx context.Context, say func(string)) { h.useArr(ctx, say) }

// useArr is called before Tidy Up's job that hands the *arr apps the
// libraries: resting ones are started first, and they rest only a while
// after.
func (h *Cmd) useArr(ctx context.Context, say func(string)) {
	h.wakeArr(ctx, say, false)
	rec := media.LoadRecord(h.Root)
	rec.ArrBusy, rec.ArrLeftUp, rec.ArrWhy = TickNow().UTC(), false, media.UpLibrary
	_ = rec.Save(h.Root)
}

// arrStarted waits for a starting app to answer, up to arrStartWait.
func arrStarted(ctx context.Context, client *http.Client, url, api, key string) bool {
	for deadline := time.Now().Add(arrStartWait); ctx.Err() == nil && time.Now().Before(deadline); time.Sleep(arrAsk) {
		var status map[string]any
		if arrGet(ctx, client, url, "/api/"+api+"/system/status", key, &status) == nil {
			return true
		}
	}
	return false
}

// arrUp starts the resting apps and waits until those with a queue answer: what comes next asks them at once.
func (h *Cmd) arrUp(ctx context.Context) {
	if !media.LoadRecord(h.Root).ArrResting {
		return
	}
	h.wakeArr(ctx, func(string) {}, false)
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return
	}
	client := &http.Client{Timeout: 10 * time.Second}
	for _, q := range arrQueues {
		if a, ok := apps[q.ID]; ok && a.URL != "" {
			if key := arrKey(a.ConfigDir); key != "" {
				arrStarted(ctx, client, a.URL, q.API, key)
			}
		}
	}
}

// arrSearch asks each woken app with a queue for an RSS sync and a search
// of what's missing, once its API answers (up to arrStartWait).
func (h *Cmd) arrSearch(ctx context.Context, woke []string) {
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return
	}
	client := &http.Client{Timeout: 10 * time.Second}
	for _, q := range arrQueues {
		a, ok := apps[q.ID]
		if !ok || !slices.Contains(woke, q.ID) {
			continue
		}
		key := arrKey(a.ConfigDir)
		if key == "" || a.URL == "" {
			continue
		}
		arrStarted(ctx, client, a.URL, q.API, key)
		for _, name := range arrSearch[q.ID] {
			body := strings.NewReader(`{"name":"` + name + `"}`)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.URL, "/")+"/api/"+q.API+"/command", body)
			if err != nil {
				continue
			}
			req.Header.Set("X-Api-Key", key)
			req.Header.Set("Content-Type", "application/json")
			if resp, err := client.Do(req); err == nil {
				resp.Body.Close()
			}
		}
		if app, ok := fewApps[q.ID]; ok {
			h.searchAlbums(ctx, client, a, key, app)
		}
	}
}

// mediaArr hands the libraries to Tidy Up: Sonarr, Radarr, and Lidarr stop
// renaming files and importing finished downloads; LazyLibrarian is told how.
func (h *Cmd) mediaArr(ctx context.Context, args []string) error {
	fs := cli.NewFlags("media arr")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	// Resting *arr apps are started first: the hand-over needs them up.
	h.useArr(ctx, func(msg string) { h.UI.Info("%s", msg) })
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	w := wiring.New(h.Catalog, containers, h.EnvMap(), HomeDir())
	u := h.UI
	plan := w.HandOverPlan()
	if len(plan) == 0 {
		u.Println("Nothing to hand over: none of Sonarr, Radarr, Lidarr, or LazyLibrarian is running.")
		return nil
	}
	if u.JSON {
		cli.Emit(u, "handover", plan)
	} else {
		u.Title("Library owns the libraries")
		for _, l := range plan {
			u.Info("%s", l.Text)
		}
	}
	if err := h.GoAhead(*apply, "\nChange these settings?"); err != nil {
		return err
	}
	failed := 0
	w.HandOver(ctx, func(l wiring.Link) {
		if u.JSON {
			cli.Emit(u, "link", l)
		}
		switch l.State {
		case "failed":
			failed++
			if !u.JSON {
				u.Fail("%s: %s", l.Text, l.Detail)
			}
		case "manual":
			if !u.JSON {
				u.Warn("%s: %s", l.Text, l.Detail)
			}
		default:
			if !u.JSON {
				u.OK("%s%s", l.Text, u.Dim(map[string]string{"already": " (already)"}[l.State]))
			}
		}
	})
	if failed > 0 {
		return fmt.Errorf("%d setting(s) not changed", failed)
	}
	return nil
}
