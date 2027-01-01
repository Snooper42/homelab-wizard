package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/usage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// TestArrPendingReadsEachApp: what's on the way is asked of each app that
// is up, and what can't be read keeps them up.
func TestArrPendingReadsEachApp(t *testing.T) {
	queue, left := 0, 9.0
	torrents := `[]`
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/queue":
			if r.Header.Get("X-Api-Key") != "sonarr-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"totalRecords": queue, "records": []map[string]any{{"id": 1, "status": "downloading", "sizeleft": left}}[:min(queue, 1)]})
		case "/api/v2/auth/login":
			if r.FormValue("password") != "pw" {
				w.Write([]byte("Fails."))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s1"})
			w.Write([]byte("Ok."))
		case "/api/v2/torrents/info":
			if c, err := r.Cookie("SID"); err != nil || c.Value != "s1" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(torrents))
		case "/api/v1/request":
			if r.URL.Query().Get("filter") != "processing" || r.Header.Get("X-Api-Key") != "seerr-key" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"pageInfo": map[string]int{"results": requests}, "results": []map[string]any{{"id": 1, "createdAt": "2026-12-01T10:00:00.000Z", "updatedAt": "2026-12-02T10:00:00.000Z"}}[:min(requests, 1)]})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := func(file, text string) string {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}
	apps := map[string]wiring.App{
		"sonarr":      {ID: "sonarr", Name: "Sonarr", URL: srv.URL, ConfigDir: dir("config.xml", "<Config><ApiKey>sonarr-key</ApiKey></Config>")},
		"radarr":      {ID: "radarr", Name: "Radarr", URL: srv.URL, ConfigDir: t.TempDir()}, // not set up yet: no key
		"qbittorrent": {ID: "qbittorrent", Name: "qBittorrent", URL: srv.URL},
		"seerr":       {ID: "seerr", Name: "Seerr", URL: srv.URL, ConfigDir: dir("settings.json", `{"main":{"apiKey":"seerr-key"}}`)},
	}
	env := map[string]string{"QBITTORRENT_PASSWORD": "pw"}
	ctx := context.Background()

	if now := arrPending(ctx, apps, env); now.Pending || now.Seeding || now.Requests {
		t.Fatalf("nothing on the way: %+v", now)
	}
	queue = 2
	now := arrPending(ctx, apps, env)
	if !now.Pending || !strings.Contains(now.Why, "Sonarr has 2") || !now.Waits || now.Queue == "" {
		t.Fatalf("a queue: %+v", now)
	}
	if same := arrPending(ctx, apps, env); same.Queue != now.Queue {
		t.Fatal("a queue in which nothing moved reads as another")
	}
	left = 5
	if moved := arrPending(ctx, apps, env); moved.Queue == now.Queue {
		t.Fatal("a download that went on reads as standing still")
	}
	queue = 0
	torrents = `[{"state":"downloading","progress":0.4},{"state":"uploading","progress":1}]`
	if now := arrPending(ctx, apps, env); !now.Pending || !strings.Contains(now.Why, "qBittorrent has 1 downloading") || now.Waits {
		t.Fatalf("a download: %+v", now)
	}
	torrents = `[{"state":"pausedDL","progress":0.4},{"state":"stalledUP","progress":1}]`
	if now := arrPending(ctx, apps, env); now.Pending || !now.Seeding {
		t.Fatalf("seeding, and a paused download: %+v", now)
	}
	torrents = `[{"state":"pausedUP","progress":1}]`
	if now := arrPending(ctx, apps, env); now.Pending || now.Seeding {
		t.Fatalf("a finished, paused torrent: %+v", now)
	}
	// qBittorrent unread (no password): it and its tunnel stay up, the rest may rest.
	if now := arrPending(ctx, apps, map[string]string{}); now.Pending || !now.Seeding {
		t.Fatalf("qBittorrent unread: %+v", now)
	}
	requests = 1
	if now := arrPending(ctx, apps, env); !now.Pending || !now.Requests || !now.Waits || now.Asked.Day() != 2 {
		t.Fatalf("a request on the way: %+v", now)
	}
	requests = 0
	// Sonarr answering with an error: kept up rather than stopped with something on the way.
	broken := apps["sonarr"]
	broken.ConfigDir = dir("config.xml", "<ApiKey>wrong</ApiKey>")
	apps["sonarr"] = broken
	if now := arrPending(ctx, apps, env); !now.Pending || !strings.Contains(now.Why, "couldn't be read") || now.Waits {
		t.Fatalf("Sonarr unread: %+v", now)
	}
}

// TestArrRestsAndWakes: the owner, Nov 9: "All arr apps should rest unless
// there is something actually pending", waking once a night; seeding
// keeps qBittorrent up; a person's start or stop is theirs.
func TestArrRestsAndWakes(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	var on arrNow
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow { return on }
	t.Cleanup(func() { arrPendingNow = was })

	now := time.Date(2026, 10, 6, 10, 0, 0, 0, time.Local)
	ctr := func(service string, running bool) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: running, Health: "healthy", Project: "homelab_media_automation", Service: service}
	}
	all := func(running bool) []docker.FakeContainer {
		return []docker.FakeContainer{ctr("sonarr", running), ctr("radarr", running), ctr("qbittorrent", running), ctr("gluetun", running), ctr("seerr", true)}
	}
	tick := func(ctrs []docker.FakeContainer, env map[string]string, at time.Time) string {
		t.Helper()
		setClock(t, at)
		calls := clitest.FakeDocker(t, ctrs)
		if env == nil {
			env = h.EnvMap()
		}
		h.restArr(context.Background(), env, at)
		return clitest.ReadCalls(t, calls)
	}
	path := stopped.Path(root)
	upFor := func(want string) {
		t.Helper()
		if got := media.LoadRecord(root).ArrWhy; got != want {
			t.Fatalf("up for %q, want %q", got, want)
		}
	}
	if err := usage.Record(usage.Path(root), time.Now(), map[string]usage.Reading{"sonarr": {Mem: 250 << 20}}); err != nil {
		t.Fatal(err)
	}

	// Something pending, or TIDY_ARR_REST=false: up.
	on = arrNow{Pending: true, Why: "Sonarr has 1 in its queue", Up: media.UpDownload}
	if log := tick(all(true), nil, now); strings.Contains(log, "stop") {
		t.Fatalf("rested with something pending:\n%s", log)
	}
	upFor(media.UpDownload)
	on = arrNow{}
	// 15 minutes after the last pending: still up.
	if log := tick(all(true), nil, now.Add(5*time.Minute)); strings.Contains(log, "stop") {
		t.Fatalf("rested 5 minutes after something pending:\n%s", log)
	}
	later := now.Add(time.Hour)
	offEnv := h.EnvMap()
	offEnv["TIDY_ARR_REST"] = "false"
	if log := tick(all(true), offEnv, later); strings.Contains(log, "stop") {
		t.Fatalf("rested with TIDY_ARR_REST=false:\n%s", log)
	}
	upFor("")

	// Library's Fix all, still going after an hour, asks them to its end; over, they rest.
	fix := library.FixState{Now: &library.FixNow{PID: os.Getpid(), Start: time.Now().UTC(), ID: "movies-series"}}
	if err := fix.Save(root); err != nil {
		t.Fatal(err)
	}
	if log := tick(all(true), nil, later); strings.Contains(log, "stop") {
		t.Fatalf("rested during Fix all:\n%s", log)
	}
	if err := (library.FixState{}).Save(root); err != nil {
		t.Fatal(err)
	}

	// Seeding: Sonarr and Radarr rest, qBittorrent and Gluetun stay up; Seerr always.
	on = arrNow{Seeding: true}
	log := tick(all(true), nil, later)
	if !strings.Contains(log, "stop sonarr") || !strings.Contains(log, "stop radarr") || strings.Contains(log, "stop qbittorrent") || strings.Contains(log, "stop gluetun") || strings.Contains(log, "stop seerr") {
		t.Fatalf("seeding:\n%s", log)
	}
	for _, id := range []string{"sonarr", "radarr"} {
		if s, ok := stopped.Load(path)[id]; !ok || s.Why != WhyTidy {
			t.Fatalf("stopped.json: %+v", stopped.Load(path))
		}
	}
	if rec := media.LoadRecord(root); !rec.ArrResting || len(rec.ArrStopped) != 2 {
		t.Fatalf("record: %+v", rec)
	}
	if r := stopped.Load(path); r["sonarr"].Freed != 250<<20 || r["radarr"].Freed != 0 {
		t.Fatalf("what they gave back: %+v", r)
	}

	// Not by day, nor in the evening. At 1:00 they wake, Gluetun's order kept, and leave stopped.json.
	resting := []docker.FakeContainer{ctr("sonarr", false), ctr("radarr", false), ctr("qbittorrent", true), ctr("gluetun", true), ctr("seerr", true)}
	if log := tick(resting, nil, later.Add(13*time.Hour)); strings.Contains(log, "start") {
		t.Fatalf("woken before the night, with nothing asked for:\n%s", log)
	}
	log = tick(resting, nil, later.Add(14*time.Hour))
	if !strings.Contains(log, "start radarr") || !strings.Contains(log, "start sonarr") {
		t.Fatalf("the night's wake:\n%s", log)
	}
	if st := stopped.Load(path); st.Has("sonarr") || st.Has("radarr") {
		t.Fatalf("still in stopped.json after waking: %+v", st)
	}
	upFor(media.UpNight)
	rec := media.LoadRecord(root)
	if rec.ArrResting || rec.ArrWoke.IsZero() {
		t.Fatalf("after waking: %+v", rec)
	}

	// Nothing seeding: all four rest, qBittorrent before Gluetun.
	on = arrNow{}
	rec.ArrWoke = later.Add(-time.Hour)
	_ = rec.Save(root)
	log = tick(all(true), nil, later)
	q, g := strings.Index(log, "stop qbittorrent"), strings.Index(log, "stop gluetun")
	if q < 0 || g < 0 || g < q {
		t.Fatalf("qBittorrent should stop before Gluetun:\n%s", log)
	}
	upFor("")
	// Woken for a request: Gluetun starts before qBittorrent.
	on = arrNow{Requests: true, Asked: later.Add(30 * time.Second)}
	log = tick(append(all(false)[:4], ctr("seerr", true)), nil, later.Add(time.Minute))
	gs, qs := strings.Index(log, "start gluetun"), strings.Index(log, "start qbittorrent")
	if gs < 0 || qs < 0 || qs < gs {
		t.Fatalf("a request should wake them, Gluetun first:\n%s", log)
	}
	upFor(media.UpRequest)

	// Someone starts one while they rest: up for three hours.
	on = arrNow{}
	rec = media.LoadRecord(root)
	rec.ArrWoke = later.Add(-time.Hour)
	_ = rec.Save(root)
	tick(all(true), nil, later.Add(2*time.Hour)) // rest all four
	_ = stopped.Update(path, func(r stopped.Record) bool { delete(r, "sonarr"); return true })
	tick([]docker.FakeContainer{ctr("sonarr", true), ctr("radarr", false), ctr("qbittorrent", false), ctr("gluetun", false), ctr("seerr", true)}, nil, later.Add(2*time.Hour+time.Minute))
	if rec := media.LoadRecord(root); rec.ArrResting || !rec.ArrLeftUp {
		t.Fatalf("someone's start not kept: %+v", rec)
	}
	upFor(media.UpPerson)
	if log := tick(all(true), nil, later.Add(5*time.Hour)); strings.Contains(log, "stop") {
		t.Fatalf("stopped what someone started, within three hours:\n%s", log)
	}
	if log := tick(all(true), nil, later.Add(6*time.Hour)); !strings.Contains(log, "stop sonarr") {
		t.Fatalf("one someone started stays up for good:\n%s", log)
	}
	_ = stopped.Update(path, func(r stopped.Record) bool { clear(r); return true })

	// A person's stop is never undone: theirs stays stopped through a wake.
	_ = stopped.Update(path, func(r stopped.Record) bool {
		r["radarr"] = stopped.Stop{Since: now.UTC()}
		return true
	})
	rec = media.LoadRecord(root)
	rec.ArrResting, rec.ArrStopped = false, nil
	rec.ArrLeftUp, rec.ArrWoke, rec.ArrBusy = false, later.Add(-time.Hour), time.Time{}
	_ = rec.Save(root)
	log = tick([]docker.FakeContainer{ctr("sonarr", true), ctr("radarr", false), ctr("qbittorrent", true), ctr("gluetun", true), ctr("seerr", true)}, nil, later.Add(20*time.Hour))
	if strings.Contains(log, "radarr") {
		t.Fatalf("touched the Radarr a person stopped:\n%s", log)
	}
	if s := stopped.Load(path)["radarr"]; s.Why != "" {
		t.Fatalf("a person's stop changed: %+v", s)
	}
}

// TestArrRestsWithOnlyWaiting: the owner's Mac, Dec 24: 1.9 GB in use for
// good, for a request nothing was found for. A queue in which nothing moves
// and a request not found by now let them rest; they look again at night.
func TestArrRestsWithOnlyWaiting(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	var on arrNow
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow { return on }
	t.Cleanup(func() { arrPendingNow = was })
	ctr := func(service string, running bool) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: running, Health: "healthy", Project: "homelab_media_automation", Service: service}
	}
	tick := func(up bool, at time.Time) string {
		t.Helper()
		calls := clitest.FakeDocker(t, []docker.FakeContainer{ctr("radarr", up), ctr("seerr", true)})
		h.restArr(context.Background(), h.EnvMap(), at)
		return clitest.ReadCalls(t, calls)
	}
	asked := time.Date(2026, 10, 6, 9, 0, 0, 0, time.Local)
	stays := func(what string, at time.Time) {
		t.Helper()
		if log := tick(true, at); strings.Contains(log, "stop") {
			t.Fatalf("%s: rested:\n%s", what, log)
		}
	}
	on = arrNow{Pending: true, Waits: true, Requests: true, Asked: asked}
	stays("a request an hour old", asked.Add(time.Hour))
	on.Queue = "radarr 1 downloading 900"
	stays("a download just begun", asked.Add(80*time.Minute))
	stays("a download, an hour later", asked.Add(140*time.Minute))
	on.Queue = "radarr 1 downloading 400"
	stays("one that moved", asked.Add(220*time.Minute))
	stays("one that moved two samples ago", asked.Add(330*time.Minute))
	on.Waits = false // a torrent downloading, or an app that couldn't be read
	stays("something that isn't only waiting", asked.Add(20*time.Hour))
	on.Waits = true
	rested := asked.Add(21 * time.Hour)
	if log := tick(true, rested); !strings.Contains(log, "stop radarr") {
		t.Fatalf("a queue still for hours, and yesterday's request, keep them up:\n%s", log)
	}

	// The same request doesn't wake them at once; it does at night, and a new one right away.
	if log := tick(false, rested.Add(time.Minute)); strings.Contains(log, "start") {
		t.Fatalf("woken by the request they rested with:\n%s", log)
	}
	if log := tick(false, rested.Add(12*time.Hour)); strings.Contains(log, "start") {
		t.Fatalf("looked for again by day:\n%s", log)
	}
	if log := tick(false, rested.Add(19*time.Hour)); !strings.Contains(log, "start radarr") {
		t.Fatalf("not looked for again at night:\n%s", log)
	}
	rec := media.LoadRecord(root)
	rec.ArrWoke = rested
	_ = rec.Save(root)
	again := rested.Add(20 * time.Hour)
	if log := tick(true, again); !strings.Contains(log, "stop radarr") {
		t.Fatalf("up for good after looking again:\n%s", log)
	}
	on.Asked = again.Add(time.Minute)
	if log := tick(false, again.Add(2*time.Minute)); !strings.Contains(log, "start radarr") {
		t.Fatalf("a new request waits:\n%s", log)
	}
}

// TestArrStaysUpWhileLinksAreRenewed: homelab links best renews what TorBox
// dropped through Sonarr and Radarr, so they wake for it and stay up until
// each could be sent; with the best versions off nothing would use them.
func TestArrStaysUpWhileLinksAreRenewed(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow { return arrNow{} }
	t.Cleanup(func() { arrPendingNow = was })
	tick := func(up bool, at time.Time) string {
		t.Helper()
		setClock(t, at)
		calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media_automation-radarr-1", Image: "x", Running: up, Health: "healthy", Project: "homelab_media_automation", Service: "radarr"}})
		h.restArr(context.Background(), h.EnvMap(), at)
		return clitest.ReadCalls(t, calls)
	}
	now := time.Date(2026, 10, 6, 10, 0, 0, 0, time.Local) // by day: at night they are up anyway
	if log := tick(true, now); !strings.Contains(log, "stop radarr") {
		t.Fatalf("not resting to begin with:\n%s", log)
	}
	check := now.Add(time.Hour)
	if err := links.SaveReport(links.CheckPath(root), links.Report{CheckedAt: check, Links: 90, Broken: 30, Gone: make([]string, 30)}); err != nil {
		t.Fatal(err)
	}
	if log := tick(false, check); strings.Contains(log, "start") {
		t.Fatalf("woken with the best versions off:\n%s", log)
	}
	if err := wiring.SaveBest(wiring.BestPath(root), wiring.Best{On: true}); err != nil {
		t.Fatal(err)
	}
	if log := tick(false, check); !strings.Contains(log, "start radarr") {
		t.Fatalf("30 links gone, and Radarr rests on:\n%s", log)
	}
	if log := tick(true, check.Add(100*time.Minute)); strings.Contains(log, "stop") {
		t.Fatalf("rested with links still to renew:\n%s", log)
	}
	if log := tick(true, check.Add(3*time.Hour)); !strings.Contains(log, "stop radarr") {
		t.Fatalf("up for good after renewing:\n%s", log)
	}
}

// TestArrRestKeepsSlskdsTunnel: slskd has no network but Gluetun's, and
// its downloads are asked for on its own page, so while it runs the rest
// never stops Gluetun under it; qBittorrent still rests.
func TestArrRestKeepsSlskdsTunnel(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow { return arrNow{} }
	t.Cleanup(func() { arrPendingNow = was })
	ctr := func(service string, running bool) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: running, Health: "healthy", Project: "homelab_media_automation", Service: service}
	}
	tick := func(ctrs ...docker.FakeContainer) string {
		t.Helper()
		calls := clitest.FakeDocker(t, ctrs)
		h.restArr(context.Background(), h.EnvMap(), time.Now())
		return clitest.ReadCalls(t, calls)
	}

	log := tick(ctr("sonarr", true), ctr("qbittorrent", true), ctr("gluetun", true), ctr("slskd", true))
	if !strings.Contains(log, "stop qbittorrent") || !strings.Contains(log, "stop sonarr") {
		t.Fatalf("the rest should still rest:\n%s", log)
	}
	// What Setup's step should say of the downloads while qBittorrent rests is asked just before.
	if a := setup.Remember(root, "downloads-private", setup.Asked{}); !a.Kept || !strings.Contains(a.Said, "VPN hasn't connected") {
		t.Fatalf("not asked before its rest: %+v", a)
	}
	if strings.Contains(log, "stop gluetun") || strings.Contains(log, "stop slskd") {
		t.Fatalf("stopped slskd's tunnel:\n%s", log)
	}
	if stopped.Load(stopped.Path(root)).Has("gluetun") {
		t.Fatal("Gluetun noted as resting while slskd runs")
	}

	// Without slskd, Gluetun rests with qBittorrent as before.
	rec := media.LoadRecord(root)
	rec.ArrResting, rec.ArrStopped = false, nil
	_ = rec.Save(root)
	_ = stopped.Update(stopped.Path(root), func(r stopped.Record) bool { clear(r); return true })
	if log := tick(ctr("qbittorrent", true), ctr("gluetun", true)); !strings.Contains(log, "stop gluetun") {
		t.Fatalf("Gluetun should rest without slskd:\n%s", log)
	}
}

// Kapowarr leaves by Gluetun's proxy while searching goes through the VPN, so Gluetun stays up for it, and only then.
func TestArrRestKeepsKapowarrsTunnel(t *testing.T) {
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow { return arrNow{} }
	t.Cleanup(func() { arrPendingNow = was })
	for through, stays := range map[string]bool{"on": true, "off": false} {
		root, _ := clitest.RepoCopy(t, "PROTONVPN_WIREGUARD_PRIVATE_KEY=made-up", "SEARCH_THROUGH_VPN="+through)
		h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
		if err != nil {
			t.Fatal(err)
		}
		var ctrs []docker.FakeContainer
		for _, s := range []string{"sonarr", "gluetun", "kapowarr"} {
			ctrs = append(ctrs, docker.FakeContainer{Name: "homelab_media_automation-" + s + "-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: s})
		}
		calls := clitest.FakeDocker(t, ctrs)
		h.restArr(context.Background(), h.EnvMap(), time.Now())
		log := clitest.ReadCalls(t, calls)
		if !strings.Contains(log, "stop sonarr") || strings.Contains(log, "stop gluetun") == stays {
			t.Errorf("through the VPN %s:\n%s", through, log)
		}
	}
}

// TestArrWakeStartsProwlarrsTunnel: searching through the VPN, Prowlarr has no network but Gluetun's, and Docker
// won't start it without: Gluetun starts first, on battery too, where the downloaders stay asleep.
func TestArrWakeStartsProwlarrsTunnel(t *testing.T) {
	was := battery.Power
	t.Cleanup(func() { battery.Power = was })
	battery.Power = func() (bool, bool) { return true, true }
	for _, c := range []struct {
		through string
		tunnel  bool
	}{{"on", true}, {"off", false}} {
		root, _ := clitest.RepoCopy(t, "PROTONVPN_WIREGUARD_PRIVATE_KEY=made-up", "SEARCH_THROUGH_VPN="+c.through)
		h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{"prowlarr", "qbittorrent", "gluetun"}
		var ctrs []docker.FakeContainer
		if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
			for _, id := range ids {
				r[id] = stopped.Stop{Since: time.Now().UTC(), Why: WhyTidy}
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			ctrs = append(ctrs, docker.FakeContainer{Name: "homelab_media_automation-" + id + "-1", Image: "x", Project: "homelab_media_automation", Service: id})
		}
		rec := media.LoadRecord(root)
		rec.ArrResting, rec.ArrStopped, rec.ArrRested = true, ids, time.Now().UTC()
		if err := rec.Save(root); err != nil {
			t.Fatal(err)
		}
		calls := clitest.FakeDocker(t, ctrs)
		h.wakeArr(context.Background(), func(string) {}, false)
		log := clitest.ReadCalls(t, calls)
		g, p := strings.Index(log, "start gluetun"), strings.Index(log, "start prowlarr")
		if p < 0 || (g >= 0) != c.tunnel || g > p {
			t.Fatalf("SEARCH_THROUGH_VPN=%s:\n%s", c.through, log)
		}
		if strings.Contains(log, "start qbittorrent") || !media.LoadRecord(root).ArrResting {
			t.Fatalf("qBittorrent woke on battery:\n%s", log)
		}
	}
}

// TestArrStartedWaitsForAStartingApp: Radarr answers a while after its container starts, and Fix all asked it at
// once: the film series were left out (the owner's Mac, Dec 26). One that never answers doesn't hold it for good.
func TestArrStartedWaitsForAStartingApp(t *testing.T) {
	ask, wait := arrAsk, arrStartWait
	arrAsk, arrStartWait = time.Millisecond, 5*time.Second
	t.Cleanup(func() { arrAsk, arrStartWait = ask, wait })
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Path != "/api/v3/system/status" || r.Header.Get("X-Api-Key") != "k" {
			t.Errorf("asked %s", r.URL.Path)
		}
		if asked < 4 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"appName":"Radarr"}`))
	}))
	defer srv.Close()
	if !arrStarted(context.Background(), srv.Client(), srv.URL, "v3", "k") || asked != 4 {
		t.Fatalf("gave up after %d", asked)
	}
	asked, arrStartWait = -1<<30, 30*time.Millisecond
	if arrStarted(context.Background(), srv.Client(), srv.URL, "v3", "k") {
		t.Fatal("said to answer, starting for ever")
	}
}

// setClock is the clock the minute reads, for this test.
func setClock(t *testing.T, at time.Time) {
	t.Helper()
	was := TickNow
	TickNow = func() time.Time { return at }
	t.Cleanup(func() { TickNow = was })
}

func TestTheNightsLook(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 30, 0, 0, time.Local) }
	for _, c := range []struct {
		what        string
		rested, now time.Time
		want        bool
	}{
		{"the evening", at(6, 9), at(6, 23), false},
		{"past midnight, not yet 1:00", at(6, 9), at(7, 0), false},
		{"the night", at(6, 9), at(7, 1), true},
		{"later the same night, as a job held it up", at(6, 9), at(7, 5), true},
		{"looked already this night", at(7, 2), at(7, 4), false},
		{"the day after a night the computer slept through", at(6, 9), at(7, 12), false},
		{"a second night missed", at(6, 9), at(7, 22), true},
	} {
		if got := nightLook(c.rested, c.now); got != c.want {
			t.Errorf("%s: %v", c.what, got)
		}
	}
}

// It asks for work again 15 minutes after it last saw some, so here it stops at the look after that.
//
// The owner, Dec 28: "turn on maybe at night or if request is approved during the day it could wake it up, but then make
// them turn back off once that job is done". Two days, looked at every ten minutes: when is Radarr up?
func TestADayAndANightOfTheDownloadApps(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.Local)
	hour := func(d, h, m int) time.Time {
		return day.AddDate(0, 0, d).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	asked, here := hour(1, 15, 0), hour(1, 15, 40) // a film asked for on the second afternoon, and there 40 minutes later
	var now time.Time
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow {
		if now.Before(asked) || !now.Before(here) {
			return arrNow{}
		}
		return arrNow{Pending: true, Waits: true, Requests: true, Asked: asked}
	}
	t.Cleanup(func() { arrPendingNow = was })
	up := func() bool { return !stopped.Load(stopped.Path(root)).Has("radarr") }
	var changes []string
	last := true
	for now = hour(0, 20, 0); now.Before(hour(2, 3, 0)); now = now.Add(10 * time.Minute) {
		setClock(t, now)
		clitest.FakeDocker(t, []docker.FakeContainer{
			{Name: "homelab_media_automation-radarr-1", Image: "x", Running: up(), Health: "healthy", Project: "homelab_media_automation", Service: "radarr"},
			{Name: "homelab_media_automation-seerr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "seerr"},
		})
		h.restArr(context.Background(), h.EnvMap(), now)
		if is := up(); is != last {
			last = is
			changes = append(changes, now.Format("2 15:04 ")+map[bool]string{true: "on", false: "off"}[is])
		}
	}
	want := []string{"6 20:00 off", "7 01:00 on", "7 02:00 off", "7 15:00 on", "7 15:40 off", "8 01:00 on", "8 02:00 off"}
	if strings.Join(changes, ", ") != strings.Join(want, ", ") {
		t.Errorf("up and down at %v, want %v", changes, want)
	}
}

// The page knows the download apps by media.ArrApps: the ones that rest here.
func TestArrAppsAreTheOnesThatRest(t *testing.T) {
	if got := slices.Concat(arrCore, arrTorrent); !slices.Equal(got, media.ArrApps) {
		t.Errorf("rest %v, the page has %v", got, media.ArrApps)
	}
}
