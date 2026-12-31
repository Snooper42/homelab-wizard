package logwatch

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// nest is what Immich puts before its words.
const nest = `[Nest] 6  - 12/24/2026, 12:00:01 AM   ERROR [Microservices:{"id":"00000000-0000-4000-8000-000000000001"}] `

// Each known error, as its app really writes it.
func TestKnown(t *testing.T) {
	for id, lines := range map[string][]string{
		"cloudflare-token": {
			"Error determining zone_id: 9109 Invalid access token. Please confirm that you have supplied valid Cloudflare API credentials.",
			"cloudflare: Authentication error (10000)",
		},
		"certificate-renewal": {
			`[12/24/2026] [1:46:01 AM] [SSL      ] › ✖  error     Error: Command failed: certbot renew --force-renewal --cert-name "npm-5"`,
			"Failed to renew certificate npm-5 with error: something",
		},
		"vpn-login":         {"2026-12-24T01:00:00Z INFO [openvpn] AUTH: Received control message: AUTH_FAILED", "ERROR Wireguard settings: private key is not set"},
		"disk-full":         {"write /data/x: no space left on device", "Error: ENOSPC: no space left on device, write"},
		"database-password": {`FATAL:  password authentication failed for user "immich"`},
		"database-away":     {"Error: connect ECONNREFUSED 172.18.0.4:5432", "redis: dial tcp: connection refused"},
		"database-broken":   {"sqlite3.DatabaseError: database disk image is malformed"},
		"database-busy":     {"SQLite error (5): database is locked"},
		"memory":            {"FATAL ERROR: Reached heap limit Allocation failed - JavaScript heap out of memory"},
		"permission":        {"Error: EACCES: permission denied, open '/config/x'"},
		"names":             {"getaddrinfo EAI_AGAIN api.example.com", "dial tcp: lookup api.example.com: no such host"},
		"app-key":           {"[Error] Invalid API Key provided"},
		"torbox-refused": {`"error": "failed to process torrent: failed to submit torrent to debrid: failed to process torrent: error"`,
			"DownloadDecisions: Couldn't add release 'Show.S01E01.BluRay' from Indexer The Pirate Bay (Prowlarr) to download queue.: Failed to connect to qBittorrent, check your settings."},
		"search-rest":     {"Torznab: API Request Limit reached for Torrentio (Prowlarr). Disabled for 01:00:00"},
		"too-many":        {"Got status code: 429 from the metadata server"},
		"photo-missing":   {nest + "Unable to run job handler (AssetGenerateThumbnails): Error: Input file is missing: /data/upload/a/01/b.HEIC"},
		"photo-damaged":   {nest + "Unable to run job handler (AssetGenerateThumbnails): Error: VipsJpeg: premature end of JPEG image"},
		"video-thumbnail": {nest + "Unable to run job handler (AssetGenerateThumbnails): Error: ffmpeg exited with code 234: Conversion failed!"},
	} {
		for _, l := range lines {
			got := Read(l)
			if len(got) != 1 || got[0].Known != id || got[0].Title == "" {
				t.Errorf("%s: %q read as %+v", id, l, got)
			}
		}
	}
	for _, l := range []string{
		"INFO started on port 5432", "GET /api/v1/tasks 200 9ms", "0 errors", "error_log /data/logs/x.log warn;", "",
		"[1:46:01 AM] [Global   ] › ℹ  info      Renewing SSL certs expiring within 30 days ...", "level=info msg=\"no error\"",
	} {
		if got := Read(l); len(got) != 0 {
			t.Errorf("%q read as a problem: %+v", l, got)
		}
	}
	seen := map[string]bool{}
	for _, k := range list {
		if seen[k.id] {
			t.Errorf("%s is there twice", k.id)
		}
		seen[k.id] = true
	}
	if !Tell("cloudflare-token") || Tell("too-many") || Tell("nothing") {
		t.Error("which ones are told")
	}
}

// The owner's log (Dec 24): the same failure every hour is one line, counted.
func TestReadGroups(t *testing.T) {
	start := time.Date(2026, 12, 23, 3, 46, 1, 0, time.UTC)
	var b strings.Builder
	for i := range 24 {
		at := start.Add(time.Duration(i) * time.Hour)
		s := at.Format(time.RFC3339Nano)
		fmt.Fprintf(&b, "%s \x1b[34m[%s]\x1b[0m [SSL      ] › ℹ  info      Renewing SSL certs\n", s, at.Format("1/2/2006"))
		fmt.Fprintf(&b, "%s Error determining zone_id: 9109 Invalid access token.\n", s)
		fmt.Fprintf(&b, "%s [%s] [SSL      ] › ✖  error     Host npm-%d took %dms\n", s, at.Format("1/2/2006"), i, 100+i)
	}
	fmt.Fprintf(&b, "%s [Error] once only\n", start.Add(30*time.Minute).Format(time.RFC3339Nano))
	got := Read(b.String())
	if len(got) != 3 || got[0].Known != "cloudflare-token" || got[0].Count != 24 || !got[0].First.Equal(start) || !got[0].Last.Equal(start.Add(23*time.Hour)) {
		t.Fatalf("%+v", got)
	}
	if got[1].Text != "Host npm-0 took 100ms" || got[1].Count != 24 || got[2].Text != "once only" {
		t.Errorf("%+v", got[1:])
	}
	now := start.Add(24 * time.Hour)
	if !got[0].Repeats(now) || got[2].Repeats(now) {
		t.Error("the hourly one keeps coming back, the single one doesn't")
	}
	if got[0].Repeats(now.Add(5 * time.Hour)) {
		t.Error("put right five hours ago, it still counts")
	}
	if (Problem{Count: 50, First: start, Last: start.Add(time.Minute)}).Repeats(start.Add(time.Hour)) {
		t.Error("one bad minute counts as coming back")
	}
}

func TestReadKeepsFew(t *testing.T) {
	var b strings.Builder
	for i := range 20 {
		fmt.Fprintf(&b, "ERROR problem %s\n", strings.Repeat(string(rune('a'+i)), 300))
	}
	got := Read(b.String())
	if len(got) != Most || len([]rune(got[0].Text)) != maxText || !strings.HasSuffix(got[0].Text, "…") {
		t.Errorf("%d kept, the first %d long", len(got), len([]rune(got[0].Text)))
	}
}

// Decypharr's look at Lidarr's queue fails every 10 seconds and means nothing (the owner's Mac, Dec 24, 2026): it is no
// problem. The same words about Sonarr are one, and so is another answer of Lidarr's.
func TestHarmlessErrorsAreNoProblem(t *testing.T) {
	line := func(arr, said string) string {
		return "2026-12-24T04:21:06.1Z \x1b[90m2026-12-23 23:21:06\x1b[0m \x1b[31m| ERROR |\x1b[0m [arr] Failed to clean up arr queue \x1b[36merror=\x1b[0m\x1b[31m\x1b[1m\"" + said + "\"\x1b[0m\x1b[0m \x1b[36marr=\x1b[0m" + arr + "\n"
	}
	if got := Read(strings.Repeat(line("music", "arr returned 404 Not Found"), 50)); len(got) != 0 {
		t.Errorf("a harmless error is a problem: %+v", got)
	}
	for _, real := range []string{line("sonarr", "arr returned 404 Not Found"), line("music", "arr returned 401 Unauthorized")} {
		if got := Read(line("music", "arr returned 404 Not Found") + real); len(got) != 1 || got[0].Count != 1 {
			t.Errorf("%q gave %+v", real, got)
		}
	}
}

// Immich's midnight, as the owner's Mac logged it (Dec 24, 2026): each error, then its trace with the same words, and
// ffmpeg's banner as an error too. Three things are wrong, not seven.
func TestReadImmichsNight(t *testing.T) {
	said := func(at, words string) string {
		return at + " " + nest + "Unable to run job handler (AssetGenerateThumbnails): Error: " + words + "\n" + at + " Error: " + words + "\n" + at + "     at Object.<anonymous> (/usr/src/app/server/x.js:1:2)\n"
	}
	video := "2026-12-24T05:00:03.1Z [Nest] 6  - 12/24/2026, 12:00:03 AM   ERROR [Microservices:MediaRepository] ffmpeg version 7.1.4-Jellyfin Copyright (c) 2000-2026 the FFmpeg developers\n" +
		said("2026-12-24T05:00:03.2Z", "ffmpeg exited with code 234: Conversion failed!")
	got := Read(said("2026-12-24T05:00:01.1Z", "Input file is missing: /data/upload/a/01/b.HEIC") + said("2026-12-24T05:00:01.2Z", "VipsJpeg: premature end of JPEG image") + video + video)
	if len(got) != 3 || got[0].Known != "video-thumbnail" || got[0].Count != 2 || got[1].Known != "photo-missing" || got[1].Count != 1 || got[2].Known != "photo-damaged" || got[2].Count != 1 {
		t.Fatalf("%+v", got)
	}
	// One it doesn't know is without what Immich puts before it, and said once.
	got = Read(nest + "Unable to run job handler (Sidecar): Error: no such thing\nError: no such thing\n")
	if len(got) != 1 || got[0].Count != 1 || got[0].Text != "Unable to run job handler (Sidecar): Error: no such thing" {
		t.Errorf("%+v", got)
	}
	// The same words later, with no error before them, count.
	if got = Read("ERROR a: no such thing\nError: no such thing\nError: no such thing\n"); len(got) != 2 {
		t.Errorf("%+v", got)
	}
}

// While Sonarr and Radarr rest, Decypharr can't reach them and says so every 10 seconds (the owner's Mac, Dec 2026):
// no problem of its own, nor of AdGuard Home's. One that is up and says no still is one.
func TestDecypharrAskingRestingAppsIsNoProblem(t *testing.T) {
	for said, harmless := range map[string]bool{
		`[arr] Failed to clean up arr queue error="Get \"http://sonarr:8989/api/v3/queue\": dial tcp: lookup sonarr on 127.0.0.11:53: no such host" arr=sonarr`:                                true,
		`[arr] Failed to clean up arr queue error="Get \"http://radarr:7878/api/v3/queue\": dial tcp 172.18.0.9:7878: connect: connection refused" arr=radarr`:                                 true,
		`[arr-indexer] Arr index reconciliation failed error="list radarr movies: Get \"http://radarr:7878/api/v3/movie\": dial tcp: lookup radarr on 127.0.0.11:53: no such host" arr=radarr`: true,
		`[arr] Failed to clean up arr queue error="arr returned 401 Unauthorized" arr=sonarr`:                                                                                                  false,
		`[debrid] Failed to reach TorBox error="dial tcp: lookup api.torbox.app: no such host"`:                                                                                                false,
	} {
		got := Read(strings.Repeat("2026-12-24T04:21:06.1Z 2026-12-23 23:21:06 | ERROR | "+said+"\n", 50))
		if (len(got) == 0) != harmless {
			t.Errorf("%s: %+v", said, got)
		}
	}
}
