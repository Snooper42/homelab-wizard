package mediacmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// The inbox and qBittorrent agree (arr-loop item 0; the owner, Nov 19,
// 2026: disk space first, one copy of every download). Before the inbox
// sweeps, qBittorrent is asked which torrents it still has in hand, and the
// inbox leaves those where they are: filed while qBittorrent still shares
// one, it would show Missing files; filed while one downloads, it would be
// filed half-done. Once a torrent is finished and stopped (wire sets a
// share limit of 0, then Stop), or gone, it is filed: moved once.

// torrentHold is one torrent the inbox waits for, at its path on this
// machine, and why, in the words its card shows.
type torrentHold struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// torrentHolds is what the inbox reads (HOMELAB_MEDIA_TORRENTS). Unread,
// when set, holds qBittorrent's whole folder: it is up, and couldn't be
// asked, so nothing in it is taken for finished.
type torrentHolds struct {
	Held   []torrentHold `json:"held"`
	Unread *struct {
		Root string `json:"root"`
		Why  string `json:"why"`
	} `json:"unread"`
}

// qbitDownloadsInside is where qBittorrent's container sees the downloads
// folder (compose/media-automation.yaml).
const qbitDownloadsInside = "/downloads"

// downloadsRoot is DOWNLOADS_ROOT on this machine, read as the compose
// files read it: ~/ from home, a relative path from the homelab folder, and
// the compose file's own default when unset.
func downloadsRoot(env map[string]string, root, home string) string {
	p := strings.TrimSpace(env["DOWNLOADS_ROOT"])
	switch {
	case p == "":
		p = "/Volumes/Media/downloads"
	case p == "~" || strings.HasPrefix(p, "~/"):
		p = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	case !filepath.IsAbs(p) && !strings.HasPrefix(p, "/"):
		p = filepath.Join(root, p)
	}
	return filepath.Clean(filepath.FromSlash(p))
}

// inboxTorrentHolds asks qBittorrent (running, at a.URL) which torrents the
// inbox must leave alone.
func inboxTorrentHolds(ctx context.Context, a wiring.App, env map[string]string, root, home string) torrentHolds {
	dl := downloadsRoot(env, root, home)
	client, now := &http.Client{Timeout: 10 * time.Second}, time.Now()
	torrents, err := qbitList(ctx, client, qbitURL(a, env), env)
	var out torrentHolds
	if err != nil {
		why := fmt.Sprintf("waiting: qBittorrent couldn't be read (%v), so its downloads stay put until it can", err)
		if errors.Is(err, errNoQbitPassword) {
			why = "waiting: qBittorrent couldn't be read without its password (QBITTORRENT_PASSWORD in Settings), so its downloads stay put"
		}
		out.Unread = &struct {
			Root string `json:"root"`
			Why  string `json:"why"`
		}{dl, why}
		return out
	}
	for _, t := range torrents {
		inside := path.Clean(t.ContentPath)
		rel, ok := strings.CutPrefix(inside, qbitDownloadsInside+"/")
		if !ok || rel == "" || strings.HasPrefix(rel, "../") {
			continue // not in the downloads folder: not the inbox's
		}
		var why string
		switch {
		case t.Progress < 1:
			why = "still downloading in qBittorrent"
		case !t.Stopped():
			why = "qBittorrent is still sharing it"
		case t.Category == wiring.ChaptarrRaw && now.Sub(time.Unix(t.CompletionOn, 0)) < chaptarrTakes:
			why = "waiting: ChaptarrNG takes its downloads"
		case t.Category == wiring.RomarrRaw && now.Sub(time.Unix(t.CompletionOn, 0)) < chaptarrTakes:
			why = "waiting: ROMarrNG takes its downloads"
		default:
			continue // finished and stopped: the inbox's to file
		}
		out.Held = append(out.Held, torrentHold{Path: filepath.Join(dl, filepath.FromSlash(rel)), Why: why})
	}
	return out
}

// chaptarrTakes is how long a finished book is left for ChaptarrNG (and a
// finished game for ROMarrNG, which does the same), which
// takes it within a minute or two, into its own folder in downloads, and
// clears the download away. One it can't take (it reads as another book) is
// the inbox's after that: it still gets to Library.
const chaptarrTakes = time.Hour

// needleHolds are slskd's and SABnzbd's folders for DroppedNeedle, held
// for it once it is installed (the owner, Dec 18): it takes each finished
// download itself, into its own folder in downloads, which the inbox files.
// Swept first, a download would never reach it.
func needleHolds(env map[string]string, root, home string) []torrentHold {
	dl := downloadsRoot(env, root, home)
	return []torrentHold{
		{Path: filepath.Join(dl, wiring.NeedleSoulseek), Why: "waiting: DroppedNeedle takes slskd's downloads"},
		{Path: filepath.Join(dl, wiring.NeedleUsenet), Why: "waiting: DroppedNeedle takes its Usenet downloads"},
	}
}

// bookHold is qBittorrent's folder for ReadMeABook's downloads, held for it
// once it is installed: it copies each finished book, tagged, into its own
// folder in downloads, which the inbox files, and clears the download away
// once Audiobookshelf has the book. Swept too, a book would be filed twice.
func bookHold(env map[string]string, root, home string) torrentHold {
	return torrentHold{Path: filepath.Join(downloadsRoot(env, root, home), wiring.BookRaw), Why: "waiting: ReadMeABook takes its downloads"}
}

// writeTorrentHolds writes what the inbox waits for where it reads it: what
// qBittorrent (running, qbit) still has in hand, and slskd's and SABnzbd's
// folders for DroppedNeedle while it is installed, and more (Decypharr's
// albums, ReadMeABook's downloads). With none of them, nothing is held, and the file goes.
func writeTorrentHolds(ctx context.Context, root string, env map[string]string, home string, qbit *wiring.App, needle bool, more ...torrentHold) error {
	p := media.TorrentsPath(root)
	if qbit == nil && !needle && len(more) == 0 {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var holds torrentHolds
	if qbit != nil {
		holds = inboxTorrentHolds(ctx, *qbit, env, root, home)
	}
	if needle {
		holds.Held = append(holds.Held, needleHolds(env, root, home)...)
	}
	holds.Held = append(holds.Held, more...)
	data, err := json.Marshal(holds)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// inboxTorrents is writeTorrentHolds with qBittorrent and DroppedNeedle as
// Docker sees them now: DroppedNeedle counts while its container exists,
// running or not, as a stopped one still takes slskd's downloads once it
// starts. Decypharr's albums count while it and Lidarr are installed. Docker
// unread: as if neither were there (the inbox then files on what the files
// themselves say), but for Decypharr's music, whose files say nothing: cut
// off with Docker, half a song has its final name. It waits wherever both
// have settings here.
func (h *Cmd) inboxTorrents(ctx context.Context, env map[string]string) error {
	var qbit *wiring.App
	needle := false
	var more []torrentHold
	read := false
	if client, err := h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			read = true
			report := detect.Analyze(h.Catalog, containers)
			running := func(id string) bool { st, _ := report.State(id); return st == detect.Running }
			apps := wiring.AppsFrom(h.Catalog, running, h.EnvMap(), HomeDir())
			if a, ok := apps["qbittorrent"]; ok {
				qbit = &a
			}
			installed := func(id string) bool { st, _ := report.State(id); return st != detect.NotInstalled }
			if installed("decypharr") && installed("lidarr") {
				var dx *wiring.App
				if a, ok := apps["decypharr"]; ok {
					dx = &a
				}
				more = decypharrHolds(ctx, dx, env, h.Root, HomeDir())
			}
			needle = installed("droppedneedle")
			if installed("readmeabook") {
				more = append(more, bookHold(env, h.Root, HomeDir()))
			}
		}
	}
	if !read && h.decypharrHadMusic() {
		more = decypharrHolds(ctx, nil, env, h.Root, HomeDir())
	}
	return writeTorrentHolds(ctx, h.Root, env, HomeDir(), qbit, needle, more...)
}

// decypharrHadMusic is whether Decypharr and Lidarr have run here, by the
// settings each keeps in its own folder: all there is to go on while Docker
// can't be read.
func (h *Cmd) decypharrHadMusic() bool {
	apps := wiring.AppsFrom(h.Catalog, func(string) bool { return true }, h.EnvMap(), HomeDir())
	for id, file := range map[string]string{"decypharr": decypharrconf.Path, "lidarr": "config.xml"} {
		dir := apps[id].ConfigDir
		if dir == "" {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			return false
		}
	}
	return true
}
