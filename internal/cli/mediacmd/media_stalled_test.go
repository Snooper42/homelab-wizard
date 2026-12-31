package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Stall rescue (arr item 2c): a download nobody shares, stuck for longer
// than STALL_RESCUE_HOURS, is removed from qBittorrent through the app that
// asked for it, its release blocklisted so it isn't picked again, and the
// app searches for another. A download that moves, one stuck only a short
// while, and one no app asked for (added by hand) are left alone.
func TestRescueStalled(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	ago := func(h int) int64 { return now.Add(-time.Duration(h) * time.Hour).Unix() }
	torrents := []map[string]any{
		{"hash": "aaa", "name": "Show S01E01", "state": "stalledDL", "progress": 0.1, "last_activity": ago(10), "added_on": ago(12)},
		{"hash": "bbb", "name": "Show S01E02", "state": "downloading", "progress": 0.5, "last_activity": ago(0), "added_on": ago(12)},
		{"hash": "ccc", "name": "Show S01E03", "state": "stalledDL", "progress": 0.2, "last_activity": ago(1), "added_on": ago(12)},
		{"hash": "ddd", "name": "By hand", "state": "stalledDL", "progress": 0, "last_activity": ago(30), "added_on": ago(30)},
		{"hash": "eee", "name": "A Film", "state": "metaDL", "progress": 0, "last_activity": 0, "added_on": ago(8)},
	}
	queues := map[string][]map[string]any{
		"sonarr": {{"id": 1, "downloadId": "AAA", "title": "Show S01E01"}, {"id": 2, "downloadId": "BBB", "title": "Show S01E02"}, {"id": 3, "downloadId": "CCC", "title": "Show S01E03"}},
		"radarr": {{"id": 7, "downloadId": "EEE", "title": "A Film (2024)"}},
	}
	var mu sync.Mutex
	var deleted, begun []string
	serve := func(app string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			switch {
			case r.URL.Path == "/api/v2/auth/login":
				http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s1"})
				w.Write([]byte("Ok."))
			case r.URL.Path == "/api/v2/torrents/info":
				json.NewEncoder(w).Encode(torrents)
			case r.URL.Path == "/api/v2/torrents/resume" && r.Method == http.MethodPost: // qBittorrent 4's; 5's start isn't there
				begun = append(begun, r.FormValue("hashes"))
			case r.URL.Path == "/api/v3/queue" && r.Method == http.MethodGet:
				if r.Header.Get("X-Api-Key") != app+"-key" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"totalRecords": len(queues[app]), "records": queues[app]})
			case strings.HasPrefix(r.URL.Path, "/api/v3/queue/") && r.Method == http.MethodDelete:
				q := r.URL.Query()
				if q.Get("removeFromClient") != "true" || q.Get("blocklist") != "true" || q.Get("skipRedownload") != "false" {
					http.Error(w, "wrong params "+r.URL.RawQuery, http.StatusBadRequest)
					return
				}
				id := strings.TrimPrefix(r.URL.Path, "/api/v3/queue/")
				deleted = append(deleted, app+":"+id)
				var keep []map[string]any
				for _, rec := range queues[app] {
					if fmt.Sprint(rec["id"]) != id {
						keep = append(keep, rec)
					}
				}
				queues[app] = keep
			default:
				http.NotFound(w, r)
			}
		}))
	}
	qb, son, rad := serve("qbit"), serve("sonarr"), serve("radarr")
	defer qb.Close()
	defer son.Close()
	defer rad.Close()
	keyDir := func(key string) string {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, "config.xml"), []byte("<Config><ApiKey>"+key+"</ApiKey></Config>"), 0o644)
		return d
	}
	apps := map[string]wiring.App{
		"qbittorrent": {ID: "qbittorrent", Name: "qBittorrent", URL: qb.URL},
		"sonarr":      {ID: "sonarr", Name: "Sonarr", URL: son.URL, ConfigDir: keyDir("sonarr-key")},
		"radarr":      {ID: "radarr", Name: "Radarr", URL: rad.URL, ConfigDir: keyDir("radarr-key")},
	}
	env := map[string]string{"QBITTORRENT_PASSWORD": "pw"}
	roomy, started := dlDrive{there: true, free: 200 << 30, keep: 50 << 30}, map[string]time.Time{}

	said := rescueStalledIn(context.Background(), apps, env, now, false, roomy, started)
	if strings.Join(deleted, ",") != "sonarr:1,radarr:7" {
		t.Fatalf("removed %v", deleted)
	}
	if len(said) != 2 || strings.Contains(said[0], "broke") || !strings.Contains(said[0], "Nobody was sharing") || !strings.Contains(said[0], "Show S01E01") || !strings.Contains(said[0], "Sonarr is looking for another") || !strings.Contains(said[1], "A Film") {
		t.Fatalf("said %q", said)
	}
	// Again: nothing more (the app has dropped them from its queue).
	if again := rescueStalledIn(context.Background(), apps, env, now, false, roomy, started); len(again) != 0 || len(deleted) != 2 {
		t.Fatalf("second run: %q, removed %v", again, deleted)
	}
	// One that stopped in error partway: qBittorrent couldn't write it, which is no fault of the release. With a finished
	// one in trouble, no room, or the drive away or read-only, it stays exactly as it is.
	queues["sonarr"] = append(queues["sonarr"], map[string]any{"id": 9, "downloadId": "FFF", "title": "Show S01E09"})
	broken := map[string]any{"hash": "fff", "name": "Show S01E09", "state": "error", "progress": 0.4, "amount_left": 1 << 30, "last_activity": ago(100), "added_on": ago(200)}
	torrents = append(torrents, broken, map[string]any{"hash": "111", "name": "Finished", "state": "missingFiles", "progress": 1, "last_activity": ago(100), "added_on": ago(200)})
	torrents[2]["state"] = "queuedDL" // that one waits its turn from here on
	at := now
	pass := func(what string, d dlDrive, removed, begins int) []string {
		t.Helper()
		said := rescueStalledIn(context.Background(), apps, env, at, false, d, started)
		if len(deleted) != 2+removed || len(said) != removed || len(begun) != begins {
			t.Fatalf("%s: said %q, removed %v, started again %v", what, said, deleted, begun)
		}
		return said
	}
	pass("a finished one in trouble", roomy, 0, 0)
	torrents = torrents[:len(torrents)-1]
	pass("full", dlDrive{there: true, free: 0, keep: 50 << 30}, 0, 0)
	pass("less than the apps leave free", dlDrive{there: true, free: 36 << 30, keep: 50 << 30}, 0, 0)
	pass("away or read-only", dlDrive{}, 0, 0)
	pass("less room than it still needs", dlDrive{there: true, free: 50<<30 + 1<<20, keep: 50 << 30}, 0, 0)
	// Room again: started again, once.
	pass("room again", roomy, 0, 1)
	if begun[0] != "fff" {
		t.Fatalf("started again: %v", begun)
	}
	at = now.Add(7 * time.Hour)
	pass("stopped again, and nothing else came in since", roomy, 0, 1)
	at = now.Add(25 * time.Hour)
	pass("a day later", roomy, 0, 2)
	// Stopped once more while another comes in: the release is to blame.
	torrents[1]["last_activity"] = at.Add(time.Hour).Unix()
	at = at.Add(2 * time.Hour)
	pass("just started again", roomy, 0, 2)
	at = at.Add(5 * time.Hour)
	if said := pass("the release is to blame", roomy, 1, 2); !strings.Contains(said[0], "“Show S01E09” broke, so Sonarr is looking for another") || deleted[2] != "sonarr:9" {
		t.Fatalf("broken: %q, removed %v", said, deleted)
	}
	torrents = torrents[:len(torrents)-1]
	if said := rescueStalledIn(context.Background(), apps, env, at, false, roomy, started); len(said) != 0 || len(deleted) != 3 || len(started) != 0 {
		t.Fatalf("gone: said %q, removed %v, still remembered %v", said, deleted, started)
	}
	deleted = deleted[:2]
	// Turned off: nothing is touched.
	queues["sonarr"] = append(queues["sonarr"], map[string]any{"id": 1, "downloadId": "AAA", "title": "Show S01E01"})
	if said := rescueStalledIn(context.Background(), apps, map[string]string{"QBITTORRENT_PASSWORD": "pw", "STALL_RESCUE_HOURS": "0"}, now, false, roomy, started); len(said) != 0 || len(deleted) != 2 {
		t.Fatalf("off: %q, removed %v", said, deleted)
	}
}

// What Decypharr couldn't finish is handed back like a stuck torrent, and nothing else of Decypharr's is touched: taking
// one out takes the folder it names after the download, so whatever else may live there keeps it where it is.
func TestRescueWhatDecypharrGaveUpOn(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	entry := func(hash, name, category, state string, hours int) map[string]any {
		return map[string]any{"hash": hash, "name": name, "category": category, "state": state, "progress": 1, "added_on": now.Add(-time.Duration(hours) * time.Hour).Unix()}
	}
	held := []map[string]any{
		entry("a1", "Show.S01E01.720p", "sonarr", "error", 400),
		entry("a2", "Show.S01E01.1080p", "sonarr", "pausedUP", 400), // another copy, in its own folder
		entry("a3", "Show.S01E03", "sonarr", "error", 2),            // broke just now
		entry("a4", "Show.S01E04", "sonarr", "downloading", 400),
		entry("a5", "", "sonarr", "error", 400),     // its folder would be every episode's
		entry("a6", ".mkv", "sonarr", "error", 400), // the same
		entry("a7", "../music", "sonarr", "error", 400),
		entry("b1", "Artist - Album.flac", "music", "error", 400),
		entry("b2", "Artist - Album", "music", "pausedUP", 1), // a good copy in the same folder
		entry("b3", "Artist - Other", "music", "error", 400),
		entry("c1", "Nobody's", "sonarr", "error", 400), // no app lists it
	}
	queue := func(ids ...string) []map[string]any {
		out := []map[string]any{}
		for i, id := range ids {
			out = append(out, map[string]any{"id": i + 1, "downloadId": strings.ToUpper(id), "title": "The one called " + id})
		}
		return out
	}
	run := func(t *testing.T, best bool, d dlDrive, token string) (said, deleted []string) {
		var mu sync.Mutex
		serve := func(app string, records []map[string]any) wiring.App {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>"+app+"-key</ApiKey></Config>"), 0o644)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				switch {
				case r.URL.Path == "/api/v2/torrents/info" && r.Header.Get("Authorization") == "Bearer dtoken":
					json.NewEncoder(w).Encode(held)
				case strings.HasSuffix(r.URL.Path, "/queue"):
					json.NewEncoder(w).Encode(map[string]any{"records": records})
				case r.Method == http.MethodDelete:
					q := r.URL.Query()
					if q.Get("removeFromClient") != "true" || q.Get("blocklist") != "true" {
						t.Errorf("%s: %s", app, r.URL.RawQuery)
					}
					deleted = append(deleted, app+":"+filepath.Base(r.URL.Path)+":"+q.Get("skipRedownload"))
				default:
					http.Error(w, "no", http.StatusUnauthorized)
				}
			}))
			t.Cleanup(s.Close)
			return wiring.App{ID: app, Name: strings.ToUpper(app[:1]) + app[1:], URL: s.URL, ConfigDir: dir}
		}
		apps := map[string]wiring.App{"decypharr": serve("decypharr", nil), // no qBittorrent here at all
			"sonarr": serve("sonarr", queue("a1", "a2", "a3", "a4", "a5", "a6", "a7")), "lidarr": serve("lidarr", queue("b1", "b2", "b3"))}
		said = rescueStalledIn(context.Background(), apps, map[string]string{"DECYPHARR_API_TOKEN": token}, now, best, d, map[string]time.Time{})
		return said, deleted
	}
	roomy := dlDrive{there: true, free: 1 << 40}
	said, deleted := run(t, false, roomy, "dtoken")
	if got := strings.Join(deleted, " "); got != "sonarr:1:false lidarr:3:false" {
		t.Errorf("removed %s", got)
	}
	if got := strings.Join(said, "\n"); got != "The download of “The one called a1” broke, so Sonarr is looking for another.\nThe download of “The one called b3” broke, so Lidarr is looking for another." {
		t.Errorf("said %s", got)
	}
	// Best versions looks for films and episodes itself: Sonarr isn't to pick one first. Music is still Lidarr's.
	said, deleted = run(t, true, roomy, "dtoken")
	if got := strings.Join(deleted, " "); got != "sonarr:1:true lidarr:3:false" {
		t.Errorf("with Best versions: removed %s", got)
	}
	if len(said) != 2 || said[0] != "The download of “The one called a1” broke, so another is being looked for." {
		t.Errorf("with Best versions: said %q", said)
	}
	for name, got := range map[string]func() ([]string, []string){
		"the drive away":    func() ([]string, []string) { return run(t, false, dlDrive{}, "dtoken") },
		"the drive full":    func() ([]string, []string) { return run(t, false, dlDrive{there: true, free: 1 << 20}, "dtoken") },
		"Decypharr says no": func() ([]string, []string) { return run(t, false, roomy, "wrong") },
	} {
		if said, deleted := got(); len(said)+len(deleted) != 0 {
			t.Errorf("%s: said %q, removed %v", name, said, deleted)
		}
	}
	// Little room: a link still fits, an album doesn't.
	if _, deleted := run(t, false, dlDrive{there: true, free: 36 << 30, keep: 50 << 30}, "dtoken"); strings.Join(deleted, " ") != "sonarr:1:false" {
		t.Errorf("little room: removed %v", deleted)
	}
}

func TestStallAfter(t *testing.T) {
	for v, want := range map[string]time.Duration{"": 6 * time.Hour, "12": 12 * time.Hour, "0": 0, "off": 0, "nonsense": 6 * time.Hour} {
		if got := stallAfter(map[string]string{"STALL_RESCUE_HOURS": v}); got != want {
			t.Errorf("%q: %v, want %v", v, got, want)
		}
	}
}

// A download that broke while Sonarr rests wakes it once, and is handed back when its queue has filled; one no app lists
// is remembered, and wakes nothing (the owner's Mac, Dec 27: 25 of them waited for the next wake).
func TestABrokenDownloadWakesTheApps(t *testing.T) {
	now := time.Now()
	hashes := []string{"a1", "c1"}
	removed := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/torrents/info":
			held := []map[string]any{}
			for _, h := range hashes {
				held = append(held, map[string]any{"hash": h, "name": "Show " + h, "category": "sonarr", "state": "error", "added_on": now.Add(-90 * time.Hour).Unix()})
			}
			json.NewEncoder(w).Encode(held)
		case r.Method == http.MethodDelete:
			removed++
			hashes = slices.DeleteFunc(hashes, func(h string) bool { return h == "a1" })
		case strings.HasSuffix(r.URL.Path, "/queue"):
			records := []map[string]any{}
			if slices.Contains(hashes, "a1") {
				records = append(records, map[string]any{"id": 1, "downloadId": "A1", "title": "Show"})
			}
			json.NewEncoder(w).Encode(map[string]any{"totalRecords": len(records), "records": records})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	port := s.URL[strings.LastIndex(s.URL, ":")+1:]
	drive := t.TempDir()
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+port, "SONARR_PORT="+port, "DECYPHARR_API_TOKEN=dtoken", "DOWNLOADS_ROOT="+drive)
	conf := filepath.Join(root, "data", "appdata", "sonarr")
	if err := os.MkdirAll(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>k</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	pass := func(sonarr bool, started, at time.Time) string {
		t.Helper()
		ctr := func(service string, running bool) docker.FakeContainer {
			return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: running, StartedAt: started, Project: "homelab_media_automation", Service: service}
		}
		calls := clitest.FakeDocker(t, []docker.FakeContainer{ctr("decypharr", true), ctr("sonarr", sonarr)})
		h.rescueStalled(context.Background(), h.EnvMap(), at)
		return clitest.ReadCalls(t, calls)
	}
	rest := func(at time.Time) {
		t.Helper()
		if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
			r["sonarr"] = stopped.Stop{Since: at.UTC(), Why: WhyTidy}
			return true
		}); err != nil {
			t.Fatal(err)
		}
		rec := media.LoadRecord(root)
		rec.ArrResting, rec.ArrStopped, rec.ArrRested = true, []string{"sonarr"}, at.UTC()
		if err := rec.Save(root); err != nil {
			t.Fatal(err)
		}
	}
	rest(now)
	// Full: nothing would come of it, and what broke broke for that.
	disks := cli.CheckDisks
	t.Cleanup(func() { cli.CheckDisks = disks })
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		return []diskspace.Volume{{Free: 1 << 20, Total: 1 << 40}}
	}
	if log := pass(false, now, now); strings.Contains(log, "start") {
		t.Fatalf("woken with the drive full:\n%s", log)
	}
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		return []diskspace.Volume{{Free: 1 << 39, Total: 1 << 40}}
	}
	if log := pass(false, now, now); !strings.Contains(log, "start sonarr") || removed != 0 {
		t.Fatalf("not woken for it (%d removed):\n%s", removed, log)
	}
	if rec := media.LoadRecord(root); rec.ArrResting || rec.BrokenWoke.IsZero() {
		t.Fatalf("after waking: %+v", rec)
	}
	// Its queue may not be whole yet: what it lists is handed back, and nothing is called nobody's.
	at := now.Add(2 * time.Minute)
	pass(true, now, at)
	if rec := media.LoadRecord(root); removed != 1 || len(rec.NoAppLists) != 0 {
		t.Fatalf("two minutes in: %d removed, nobody's %v", removed, rec.NoAppLists)
	}
	at = now.Add(6 * time.Minute)
	pass(true, now, at)
	if rec := media.LoadRecord(root); removed != 1 || !slices.Equal(rec.NoAppLists, []string{"c1"}) {
		t.Fatalf("six minutes in: %d removed, nobody's %v", removed, rec.NoAppLists)
	}
	rest(at)
	if log := pass(false, now, now.Add(48*time.Hour)); strings.Contains(log, "start") {
		t.Fatalf("woken for one no app lists:\n%s", log)
	}
	// Another breaks: woken again, but not twice within six hours.
	hashes = append(hashes, "d1")
	if log := pass(false, now, now.Add(48*time.Hour)); !strings.Contains(log, "start sonarr") {
		t.Fatalf("not woken for a new one:\n%s", log)
	}
	// Nothing was handed back, and the agent starts anew: still not before six hours.
	rest(now.Add(49 * time.Hour))
	if h, err = newCmd(&ui.UI{Out: &bytes.Buffer{}}, root); err != nil {
		t.Fatal(err)
	}
	for m := 60; m < 6*60; m += 5 {
		if log := pass(false, now, now.Add(48*time.Hour+time.Duration(m)*time.Minute)); strings.Contains(log, "start") {
			t.Fatalf("woken again %d minutes later:\n%s", m, log)
		}
	}
	// A person stopped it meanwhile: theirs to start.
	stop := func(why string) {
		t.Helper()
		if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
			r["sonarr"] = stopped.Stop{Since: now.UTC(), Why: why}
			return true
		}); err != nil {
			t.Fatal(err)
		}
	}
	stop("")
	if log := pass(false, now, now.Add(55*time.Hour)); strings.Contains(log, "start") {
		t.Fatalf("started what a person stopped:\n%s", log)
	}
	stop(WhyTidy)
	if log := pass(false, now, now.Add(55*time.Hour)); !strings.Contains(log, "start sonarr") {
		t.Fatalf("not woken again after six hours:\n%s", log)
	}
}

// Whatever stopped it (no room, the drive away, or read-only, which roomOn reads as away), the download stays while that
// lasts and goes on after; with a finished one missing its files as well, it stays until that one is put right.
func TestAStoppedDownloadGoesOnOnceTheDriveIsBack(t *testing.T) {
	now := time.Now()
	old := now.Add(-100 * time.Hour).Unix()
	roomy := dlDrive{there: true, free: 200 << 30, keep: 50 << 30}
	for name, was := range map[string]dlDrive{"full": {there: true, keep: 50 << 30}, "away or read-only": {keep: 50 << 30}} {
		t.Run(name, func(t *testing.T) {
			torrents := []map[string]any{{"hash": "aaa", "name": "Show S01E01", "state": "error", "progress": 0.4, "amount_left": 1 << 30, "last_activity": old, "added_on": old}}
			lost := map[string]any{"hash": "bbb", "name": "Finished", "state": "missingFiles", "progress": 1, "last_activity": old, "added_on": old}
			var mu sync.Mutex
			var begun []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				switch r.URL.Path {
				case "/api/v2/auth/login":
					http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s"})
					w.Write([]byte("Ok."))
				case "/api/v2/torrents/info":
					json.NewEncoder(w).Encode(torrents)
				case "/api/v2/torrents/start":
					begun = append(begun, r.FormValue("hashes"))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			apps := map[string]wiring.App{"qbittorrent": {ID: "qbittorrent", Name: "qBittorrent", URL: srv.URL}}
			started := map[string]time.Time{}
			pass := func(d dlDrive) {
				t.Helper()
				if said := rescueStalledIn(context.Background(), apps, map[string]string{"QBITTORRENT_PASSWORD": "pw"}, now, false, d, started); len(said) != 0 {
					t.Fatalf("said %q", said)
				}
			}
			pass(was)
			torrents = append(torrents, lost)
			pass(roomy)
			if len(begun) != 0 {
				t.Fatalf("started again too soon: %v", begun)
			}
			torrents = torrents[:1]
			pass(roomy)
			if strings.Join(begun, ",") != "aaa" {
				t.Fatalf("started again: %v", begun)
			}
		})
	}
}
