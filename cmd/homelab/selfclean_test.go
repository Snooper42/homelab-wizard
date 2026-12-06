package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// cleanRunner is the engine for the clean: the containers from a
// FakeRunner, the images listed, the prunes' answers, and every removal kept.
type cleanRunner struct {
	*docker.FakeRunner
	images  []docker.Image
	removed []string
}

func (r *cleanRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	all := strings.Join(args, " ")
	switch {
	case all == "builder prune --force":
		r.Calls = append(r.Calls, all)
		return []byte("ID\tRECLAIMABLE\tSIZE\nabc\ttrue\t1.9GB\nTotal:\t1.9GB\n"), nil
	case all == "image prune --force":
		r.Calls = append(r.Calls, all)
		return []byte("Deleted Images:\ndeleted: sha256:aaa\n\nTotal reclaimed space: 2GB\n"), nil
	case strings.HasPrefix(all, "image ls"):
		r.Calls = append(r.Calls, all)
		var b strings.Builder
		for _, im := range r.images {
			fmt.Fprintf(&b, `{"Containers":"N/A","Repository":%q,"Tag":%q,"ID":%q,"Size":%q}`+"\n", im.Repository, im.Tag, im.ID, im.Size)
		}
		return []byte(b.String()), nil
	case strings.HasPrefix(all, "image rm "):
		r.Calls = append(r.Calls, all)
		r.removed = append(r.removed, args[len(args)-1])
		return nil, nil
	}
	return r.FakeRunner.Output(ctx, name, args...)
}

// cleanLab is a homelab folder with an engine holding the owner's kinds of
// leftovers, and the images nothing may remove.
func cleanLab(t *testing.T, env string) (*homelab, *cleanRunner, *docker.Client, *detect.Report, []docker.Container) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: clitest.CatalogOf(t)}}
	r := &cleanRunner{FakeRunner: &docker.FakeRunner{Containers: []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", ImageID: "sha256:vw", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		// Stopped, by hand: still installed, and its container needs its image.
		{Name: "homelab_media-audiobookshelf-1", Image: "ghcr.io/advplyr/audiobookshelf:latest", ImageID: "sha256:abs", Running: false, Project: "homelab_media", Service: "audiobookshelf"},
		// Mealie run by hand, outside the homelab: Mealie isn't installed, but this container needs its image.
		{Name: "my-mealie", Image: "ghcr.io/mealie-recipes/mealie:nightly", ImageID: "sha256:mealienightly", Running: true},
	}}}
	r.images = []docker.Image{
		{Repository: "vaultwarden/server", Tag: "latest", ID: "sha256:vw", Size: "250MB"},
		{Repository: "ghcr.io/advplyr/audiobookshelf", Tag: "latest", ID: "sha256:abs", Size: "300MB"},
		// Mealie, removed months ago: its image goes.
		{Repository: "ghcr.io/mealie-recipes/mealie", Tag: "latest", ID: "sha256:mealie", Size: "1.2GB"},
		// But not the version kept to undo its update (its rollback name, and its own),
		{Repository: "ghcr.io/mealie-recipes/mealie", Tag: "v2.1", ID: "sha256:mealieold", Size: "1.1GB"},
		{Repository: "homelab-rollback/mealie", Tag: "previous", ID: "sha256:mealieold", Size: "1.1GB"},
		// nor the one a container runs.
		{Repository: "ghcr.io/mealie-recipes/mealie", Tag: "nightly", ID: "sha256:mealienightly", Size: "1.3GB"},
		// The image kept to undo an update, under its rollback name and its own.
		{Repository: "homelab-rollback/vaultwarden", Tag: "previous", ID: "sha256:vwold", Size: "240MB"},
		{Repository: "vaultwarden/server", Tag: "1.33", ID: "sha256:vwold", Size: "240MB"},
		// Vikunja, not installed now, but the newest backup ran it: a restore starts it.
		{Repository: "vikunja/vikunja", Tag: "latest", ID: "sha256:vik", Size: "90MB"},
		// File Browser, removed this week: its rollback week isn't over.
		{Repository: "filebrowser/filebrowser", Tag: "latest", ID: "sha256:fb", Size: "40MB"},
		// Not the homelab's: an image of the owner's own.
		{Repository: "someone/own-tool", Tag: "1", ID: "sha256:own", Size: "10MB"},
		{Repository: "<none>", Tag: "<none>", ID: "sha256:dangling", Size: "500MB"},
	}
	client := &docker.Client{Runner: r, Bin: "docker"}
	containers, err := client.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The newest backup's record of the images its apps ran.
	dir := h.StagingDir("databases", backup.ImagesFolder)
	if _, err := backup.SaveImages(dir, backup.Images{Made: time.Now(), Apps: map[string]backup.AppImage{"vikunja": {Ref: "vikunja/vikunja:latest", ImageID: "sha256:vik"}}}); err != nil {
		t.Fatal(err)
	}
	history.Record(root, history.Entry{Kind: "remove", App: "filebrowser", Who: "this computer", Text: "Removed File Browser (its data is kept)"})
	return h, r, client, detect.Analyze(h.Catalog, containers), containers
}

// The images go only when nothing needs them (the owner, Dec 2: 13.8 GB of
// images no container used, among them apps since removed).
func TestWeeklyCleanRemovesOnlyLeftoverImages(t *testing.T) {
	h, r, client, report, containers := cleanLab(t, "")
	c := h.selfClean(context.Background(), client, report, containers, time.Now())
	slices.Sort(r.removed)
	if want := []string{"ghcr.io/mealie-recipes/mealie:latest"}; !slices.Equal(r.removed, want) {
		t.Fatalf("removed %v, want only Mealie's unused one: %v", r.removed, want)
	}
	for _, kept := range []string{"vaultwarden", "audiobookshelf", "homelab-rollback", "vikunja", "filebrowser", "own-tool"} {
		for _, ref := range r.removed {
			if strings.Contains(ref, kept) {
				t.Errorf("removed %s", ref)
			}
		}
	}
	// Build cache 1.9 GB + untagged 2 GB + Mealie 1.2 GB.
	if want := int64(1.9e9 + 2e9 + 1.2e9); c.Freed != want {
		t.Errorf("freed %d, want %d", c.Freed, want)
	}
	for _, call := range r.Calls {
		if strings.Contains(call, "volume") || strings.Contains(call, "--force") && strings.HasPrefix(call, "image rm") || strings.Contains(call, " -a") || strings.Contains(call, "--all") && strings.Contains(call, "prune") {
			t.Errorf("a call the clean never makes: %q", call)
		}
	}
}

// An image of an app once removed, its week passed, goes; the rollback tag
// and a running container keep theirs whatever the history says.
func TestWeeklyCleanAfterTheRollbackWeek(t *testing.T) {
	h, r, client, report, containers := cleanLab(t, "")
	h.selfClean(context.Background(), client, report, containers, time.Now().Add(8*24*time.Hour))
	if !slices.Contains(r.removed, "filebrowser/filebrowser:latest") {
		t.Errorf("a week after File Browser was removed, its image stays: %v", r.removed)
	}
	if slices.ContainsFunc(r.removed, func(s string) bool { return strings.Contains(s, "vaultwarden") || strings.Contains(s, "rollback") }) {
		t.Errorf("removed %v", r.removed)
	}
}

// An installed app's older versions go too, once no container runs them and its update's week is over (the owner,
// Dec 4: 63 images for 42 containers, 8.5 GB of them freed by hand). Never its version now, even with no container
// (it starts again from it), an image any container names by name though its ID differs (the proxy's, on the owner's
// Mac: its container's image ID not the one listed under its tag), a stopped container's, the undo window's, or one
// of an app updated this week.
func TestWeeklyCleanClearsAnInstalledAppsOldVersions(t *testing.T) {
	h, r, client, report, containers := cleanLab(t, "NPM_VERSION=2.17.0\n")
	r.images = append(r.images,
		// Vaultwarden's and Audiobookshelf's older versions: no container runs them.
		docker.Image{Repository: "vaultwarden/server", Tag: "1.32", ID: "sha256:vw132", Size: "230MB"},
		docker.Image{Repository: "ghcr.io/advplyr/audiobookshelf", Tag: "2.10", ID: "sha256:abs210", Size: "280MB"},
		// The proxy, built here: 2.17.0 is the version the compose file names now (no container yet: kept), 2.16.0
		// the one its container was started from, listed under another ID than the container says (kept by its
		// name), 2.15.0 an older one nothing names (goes).
		docker.Image{Repository: "homelab/nginx-proxy-manager-crowdsec", Tag: "2.17.0", ID: "sha256:npm217", Size: "1.9GB"},
		docker.Image{Repository: "homelab/nginx-proxy-manager-crowdsec", Tag: "2.16.0", ID: "sha256:1492c95b1302", Size: "1.91GB"},
		docker.Image{Repository: "homelab/nginx-proxy-manager-crowdsec", Tag: "2.15.0", ID: "sha256:npm215", Size: "1.88GB"},
		// Uptime Kuma, updated two days ago: its old version is the undo, whatever its name.
		docker.Image{Repository: "louislam/uptime-kuma", Tag: "2", ID: "sha256:kuma", Size: "400MB"},
		docker.Image{Repository: "louislam/uptime-kuma", Tag: "1.23.15", ID: "sha256:kumaold", Size: "390MB"},
	)
	r.Containers = append(r.Containers,
		docker.FakeContainer{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec:2.16.0", ImageID: "sha256:a29fb260eef3", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
		docker.FakeContainer{Name: "homelab_security-uptime-kuma-1", Image: "louislam/uptime-kuma:2", ImageID: "sha256:kuma", Running: true, Project: "homelab_security", Service: "uptime-kuma"},
	)
	containers, err := client.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	report = detect.Analyze(h.Catalog, containers)
	history.Record(h.Root, history.Entry{At: time.Now().Add(-48 * time.Hour), Kind: "update", App: "uptime-kuma", Who: "the nightly update", Text: "Updated Uptime Kuma"})

	c := h.selfClean(context.Background(), client, report, containers, time.Now())
	slices.Sort(r.removed)
	want := []string{"ghcr.io/advplyr/audiobookshelf:2.10", "ghcr.io/mealie-recipes/mealie:latest", "homelab/nginx-proxy-manager-crowdsec:2.15.0", "vaultwarden/server:1.32"}
	if !slices.Equal(r.removed, want) {
		t.Fatalf("removed %v\nwant %v", r.removed, want)
	}
	if len(c.Old) != 3 || len(c.Images) != 1 {
		t.Errorf("old versions %v, of apps gone %v", c.Old, c.Images)
	}
	if got := cleanWords(c); !strings.Contains(got, "3 older versions of installed apps") || !strings.Contains(got, "1 image of apps no longer installed") {
		t.Errorf("said %q", got)
	}
	// A week after Uptime Kuma's update, its old version goes too.
	r.removed = nil
	h.selfClean(context.Background(), client, report, containers, time.Now().Add(8*24*time.Hour))
	if !slices.Contains(r.removed, "louislam/uptime-kuma:1.23.15") || slices.Contains(r.removed, "louislam/uptime-kuma:2") {
		t.Errorf("after the update's week: removed %v", r.removed)
	}
}

// writeLog writes a Library job log, aged.
func writeLog(t *testing.T, dir, name string, age time.Duration, lines ...string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	return p
}

// Library's logs of runs that changed nothing go after a week (the owner's
// Mac: 11,184 collects that found nothing); every other log stays.
func TestWeeklyCleanLibraryLogs(t *testing.T) {
	h, _, client, report, containers := cleanLab(t, "")
	dir := media.LogDir(h.Root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	week := 8 * 24 * time.Hour
	nothing := `{"type":"result","ok":true,"replaced":0,"filed":[]}`
	gone := []string{
		writeLog(t, dir, "tv-collect-20261120-030000.jsonl", week, `{"type":"step","n":1,"total":2,"text":"Asking Tdarr"}`, nothing),
		writeLog(t, dir, "movies-collect-20261120-030500.jsonl", week, nothing),
		writeLog(t, dir, "music-status-20261120-031000.jsonl", week, `{"type":"kv","label":"songs","value":"3000"}`, `{"type":"result","ok":true,"songs":3000}`),
		writeLog(t, dir, "inbox-scan-20261120-031500.jsonl", week, `{"type":"result","ok":true,"filed":{}}`),
	}
	kept := []string{
		writeLog(t, dir, "tv-collect-20261127-030000.jsonl", 2*24*time.Hour, nothing), // this week's
		writeLog(t, dir, "movies-collect-20261120-040000.jsonl", week, `{"type":"result","ok":true,"replaced":3,"filed":[]}`),
		writeLog(t, dir, "tv-collect-20261120-041000.jsonl", week, `{"type":"warn","text":"slow"}`, nothing),
		writeLog(t, dir, "tv-collect-20261120-042000.jsonl", week, `{"type":"fail","text":"Tdarr isn't answering"}`),
		writeLog(t, dir, "tv-collect-20261120-043000.jsonl", week, `{"type":"step","text":"cut short, no result"}`),
		writeLog(t, dir, "music-status-20261120-044000.jsonl", week, `{"type":"result","ok":false}`),
		writeLog(t, dir, "music-finalize-20261120-050000.jsonl", week, `{"type":"result","ok":true}`),
		writeLog(t, dir, "music-delete-backup-20261120-050500.jsonl", week, `{"type":"result","ok":true}`),
		writeLog(t, dir, "nosuch-thing-20261120-051000.jsonl", week, `{"type":"result","ok":true}`),
		writeLog(t, dir, "notes.txt", week, "the owner's own"),
	}
	c := h.selfClean(context.Background(), client, report, containers, time.Now())
	for _, p := range gone {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("kept %s, a run that changed nothing, a week old", filepath.Base(p))
		}
	}
	for _, p := range kept {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("removed %s", filepath.Base(p))
		}
	}
	if c.Logs != len(gone) {
		t.Errorf("%d logs, want %d", c.Logs, len(gone))
	}
}

// Never anyone's files: not the media drive, its $RECYCLE.BIN, a Trash, or
// a backup; the clean names none of them.
func TestWeeklyCleanNeverTouchesFiles(t *testing.T) {
	media := t.TempDir()
	h, r, client, report, containers := cleanLab(t, "MEDIA_ROOT="+media+"\nBACKUP_DESTINATION=./backups\n")
	keep := []string{
		filepath.Join(media, "$RECYCLE.BIN", "S-1-5-21", "$R0001.mkv"),
		filepath.Join(media, ".Trashes", "501", "old.mkv"),
		filepath.Join(media, "tv", "Show", "S01E01.mkv"),
		filepath.Join(h.Root, "backups", "Homelab Backups", "dblock.zip"),
		filepath.Join(h.Root, "recovery-staging", "databases", "immich.sql.gz"),
	}
	old := time.Now().Add(-90 * 24 * time.Hour)
	for _, p := range keep {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, old, old)
	}
	var out strings.Builder
	h.UI = &ui.UI{Out: &out}
	h.selfClean(context.Background(), client, report, containers, time.Now())
	for _, p := range keep {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s is gone", p)
		}
	}
	for _, s := range append(r.Calls, out.String()) {
		if strings.Contains(s, "RECYCLE") || strings.Contains(s, "Trash") || strings.Contains(s, media) {
			t.Errorf("the clean named %q", s)
		}
	}
}

// Weekly, said in Recent activity with what it freed; switched off, nothing.
func TestWeeklyCleanOnceAWeekAndItsSwitch(t *testing.T) {
	h, r, client, report, containers := cleanLab(t, "")
	now := time.Now()
	h.weeklyClean(context.Background(), client, report, containers, now)
	entries, _ := history.List(h.Root, history.Filter{})
	i := slices.IndexFunc(entries, func(e history.Entry) bool { return e.Kind == "cleanup" })
	if i < 0 || entries[i].Text != "Cleared the homelab's leftovers: 5.1 GB freed (1 image of apps no longer installed, Docker's build cache and untagged images)" {
		t.Fatalf("Recent activity: %+v", entries)
	}
	calls := len(r.Calls)
	h.weeklyClean(context.Background(), client, report, containers, now.Add(24*time.Hour))
	if len(r.Calls) != calls {
		t.Errorf("ran again the next day: %v", r.Calls[calls:])
	}
	h.weeklyClean(context.Background(), client, report, containers, now.Add(7*24*time.Hour))
	if len(r.Calls) == calls {
		t.Error("a week on, it didn't run")
	}

	h, r, client, report, containers = cleanLab(t, "DISK_CLEANUP=false\n")
	h.weeklyClean(context.Background(), client, report, containers, time.Now())
	for _, c := range r.Calls {
		if strings.Contains(c, "prune") || strings.HasPrefix(c, "image") {
			t.Errorf("switched off, it ran %q", c)
		}
	}
	if entries, _ := history.List(h.Root, history.Filter{}); slices.ContainsFunc(entries, func(e history.Entry) bool { return e.Kind == "cleanup" }) {
		t.Error("switched off, yet in Recent activity")
	}
}

func TestCleanHelpers(t *testing.T) {
	for in, want := range map[string]string{
		"docker.io/library/postgres:16": "postgres", "postgres": "postgres", "lscr.io/linuxserver/mealie:latest": "lscr.io/linuxserver/mealie",
		"localhost:5000/x/y:1": "localhost:5000/x/y", "localhost:5000/x/y": "localhost:5000/x/y", "vaultwarden/server@sha256:abc": "vaultwarden/server",
	} {
		if got := imageRepo(in); got != want {
			t.Errorf("imageRepo(%q) = %q, want %q", in, got, want)
		}
	}
	if got := reclaimed("Total reclaimed space: 0B\n"); got != 0 {
		t.Errorf("0B: %d", got)
	}
	if got := reclaimed("nothing said"); got != 0 {
		t.Errorf("no total: %d", got)
	}
	if got := commaInt(11184); got != "11,184" {
		t.Errorf("commaInt: %s", got)
	}
	if got := cleanWords(cleaned{Freed: 2_000_000_000, Logs: 11184}); got != "Cleared the homelab's leftovers: 2.0 GB freed (Docker's build cache and untagged images), and 11,184 of Library's logs of runs that changed nothing" {
		t.Errorf("words: %s", got)
	}
}
