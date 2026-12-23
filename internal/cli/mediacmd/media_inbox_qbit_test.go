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

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// TestInboxTorrentHolds: before the inbox files anything from qBittorrent's
// folder, qBittorrent is asked which torrents it still has in hand. One
// finished and stopped is free to file; one still sharing and one still
// downloading are held, at their path on this machine; and a qBittorrent
// that can't be read holds its whole folder, saying why.
func TestInboxTorrentHolds(t *testing.T) {
	password := "pw"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			if r.FormValue("password") != password {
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
			w.Write([]byte(`[
				{"state":"stoppedUP","progress":1,"content_path":"/downloads/movies/Heat.1995"},
				{"state":"pausedUP","progress":1,"content_path":"/downloads/movies/Ronin.1998.mkv"},
				{"state":"uploading","progress":1,"content_path":"/downloads/tv/Show.S01"},
				{"state":"downloading","progress":0.4,"content_path":"/downloads/incomplete/Alien.1979"},
				{"state":"stoppedDL","progress":0.7,"content_path":"/downloads/Big.1988.mkv"},
				{"state":"uploading","progress":1,"content_path":"/elsewhere/Other"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	root := t.TempDir()
	a := wiring.App{ID: "qbittorrent", Name: "qBittorrent", URL: srv.URL}
	env := map[string]string{"QBITTORRENT_PASSWORD": "pw", "DOWNLOADS_ROOT": "/Volumes/Big/downloads"}
	ctx := context.Background()

	got := inboxTorrentHolds(ctx, a, env, root, "/home/me")
	if got.Unread != nil {
		t.Fatalf("read fine, nothing unread: %+v", got.Unread)
	}
	want := map[string]string{
		filepath.FromSlash("/Volumes/Big/downloads/tv/Show.S01"):           "qBittorrent is still sharing it",
		filepath.FromSlash("/Volumes/Big/downloads/incomplete/Alien.1979"): "still downloading in qBittorrent",
		filepath.FromSlash("/Volumes/Big/downloads/Big.1988.mkv"):          "still downloading in qBittorrent",
	}
	if len(got.Held) != len(want) {
		t.Fatalf("held %+v, want %v (finished and stopped ones are free; one outside /downloads can't be placed)", got.Held, want)
	}
	for _, h := range got.Held {
		if want[h.Path] != h.Why {
			t.Errorf("held %q: %q, want %q", h.Path, h.Why, want[h.Path])
		}
	}

	// ~/ in DOWNLOADS_ROOT is from home, as the compose files read it.
	env["DOWNLOADS_ROOT"] = "~/dl"
	got = inboxTorrentHolds(ctx, a, env, root, "/home/me")
	if len(got.Held) == 0 || !strings.HasPrefix(got.Held[0].Path, filepath.FromSlash("/home/me/dl/")) {
		t.Fatalf("held %+v, want under /home/me/dl", got.Held)
	}

	// Refused: the whole folder waits, and the card says why. The
	// password itself is never in what's written.
	password = "changed"
	got = inboxTorrentHolds(ctx, a, env, root, "/home/me")
	if got.Unread == nil || got.Unread.Root != filepath.FromSlash("/home/me/dl") || !strings.Contains(got.Unread.Why, "couldn't be read") {
		t.Fatalf("unread: %+v", got.Unread)
	}
	delete(env, "QBITTORRENT_PASSWORD")
	got = inboxTorrentHolds(ctx, a, env, root, "/home/me")
	if got.Unread == nil || !strings.Contains(got.Unread.Why, "QBITTORRENT_PASSWORD") {
		t.Fatalf("no password: %+v", got.Unread)
	}

	// Written where the inbox reads it, and removed when qBittorrent isn't
	// running (nothing is being written then).
	env["QBITTORRENT_PASSWORD"] = "pw"
	password = "pw"
	path := filepath.Join(root, "data", "media-torrents.json")
	if err := writeTorrentHolds(ctx, root, env, "/home/me", &a, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Held []struct{ Path, Why string }
	}
	if err := json.Unmarshal(data, &back); err != nil || len(back.Held) != 3 || strings.Contains(string(data), "pw") {
		t.Fatalf("written: %s (%v)", data, err)
	}
	if err := writeTorrentHolds(ctx, root, env, "/home/me", nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("qBittorrent not running: the file goes, got %v", err)
	}

	// DroppedNeedle installed: slskd's folder waits for it, with or without
	// qBittorrent, and nothing else in downloads does.
	if err := writeTorrentHolds(ctx, root, env, "/home/me", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	back.Held = nil
	if err := json.Unmarshal(data, &back); err != nil || len(back.Held) != 2 ||
		back.Held[0].Path != filepath.FromSlash("/home/me/dl/soulseek") || !strings.Contains(back.Held[0].Why, "DroppedNeedle") ||
		back.Held[1].Path != filepath.FromSlash("/home/me/dl/droppedneedle-usenet") {
		t.Fatalf("DroppedNeedle alone: %s (%v)", data, err)
	}
	if err := writeTorrentHolds(ctx, root, env, "/home/me", &a, true); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	back.Held = nil
	if err := json.Unmarshal(data, &back); err != nil || len(back.Held) != 5 {
		t.Fatalf("with qBittorrent too: %s (%v)", data, err)
	}
}

// TestInboxLeavesReadMeABookItsDownloads: qBittorrent's folder for
// ReadMeABook waits for it while its container is there, running or not; the
// folder it copies finished books into never does.
func TestInboxLeavesReadMeABookItsDownloads(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"DOWNLOADS_ROOT": "/Volumes/Big/downloads"}
	for _, running := range []bool{true, false} {
		clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_readmeabook-readmeabook-1", Image: "x", Running: running, Project: "homelab_readmeabook", Service: "readmeabook"}})
		if err := h.inboxTorrents(context.Background(), env); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(media.TorrentsPath(root))
		var got torrentHolds
		if err != nil || json.Unmarshal(data, &got) != nil || len(got.Held) != 1 || got.Held[0].Path != filepath.FromSlash("/Volumes/Big/downloads/readmeabook-downloads") {
			t.Fatalf("running %v: held %s (%v)", running, data, err)
		}
	}
	folders := media.AppFolders(env, "/home/me")
	for _, n := range []string{wiring.BookInbox, wiring.BookRaw} {
		if !slices.Contains(folders, filepath.FromSlash("/Volumes/Big/downloads/"+n)) {
			t.Errorf("%s isn't one of the apps' own folders: %v", n, folders)
		}
	}
	clitest.FakeDocker(t, nil)
	if err := h.inboxTorrents(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(media.TorrentsPath(root)); !os.IsNotExist(err) {
		t.Fatalf("not installed: something is still held (%v)", err)
	}
}

// TestInboxLeavesSlskdToDroppedNeedle: with DroppedNeedle's container there,
// stopped or running, the inbox holds slskd's folder for it; without it,
// slskd's downloads are the inbox's as before (the owner, Dec 18).
func TestInboxLeavesSlskdToDroppedNeedle(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctr := func(service string, running bool) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: running, Project: "homelab_media_automation", Service: service}
	}
	env := map[string]string{"DOWNLOADS_ROOT": "/Volumes/Big/downloads"}
	path := media.TorrentsPath(root)
	for _, tc := range []struct {
		name string
		ctrs []docker.FakeContainer
		held bool
	}{
		{"running", []docker.FakeContainer{ctr("droppedneedle", true), ctr("slskd", true)}, true},
		{"stopped", []docker.FakeContainer{ctr("droppedneedle", false), ctr("slskd", true)}, true},
		{"not installed", []docker.FakeContainer{ctr("slskd", true)}, false},
	} {
		clitest.FakeDocker(t, tc.ctrs)
		if err := h.inboxTorrents(context.Background(), env); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if !tc.held {
			if !os.IsNotExist(err) {
				t.Fatalf("%s: nothing should be held, got %s (%v)", tc.name, data, err)
			}
			continue
		}
		var got torrentHolds
		if err != nil || json.Unmarshal(data, &got) != nil || len(got.Held) != 2 || got.Held[0].Path != filepath.FromSlash("/Volumes/Big/downloads/soulseek") {
			t.Fatalf("%s: slskd's folder not held: %s (%v)", tc.name, data, err)
		}
	}
}

// The inbox knows each folder the wiring gives an app in downloads: one it
// didn't would be filed, or trashed, as if it were a download.
func TestInboxKnowsTheWiringsFolders(t *testing.T) {
	apps := media.AppFolders(map[string]string{"DOWNLOADS_ROOT": "/dl"}, "/home/me")
	for _, n := range []string{wiring.NeedleSoulseek, wiring.NeedleInbox, wiring.NeedleUsenet} {
		if !slices.Contains(apps, filepath.Join("/dl", n)) {
			t.Errorf("%s isn't in %v", n, apps)
		}
	}
}
