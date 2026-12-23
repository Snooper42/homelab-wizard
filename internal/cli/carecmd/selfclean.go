package carecmd

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// The weekly clean (DISK_CLEANUP): the homelab's own leftovers, and only
// those. On the owner's Mac (Dec 2) Docker held 13.8 GB in images no
// container used (older versions, and the apps since removed; Dec 4, 8.5 GB
// of an installed app's older versions it had left) and 1.9 GB
// of build cache, and Library kept 12,883 job logs, 11,184 of them collects
// that found nothing. Never: anyone's files, a Trash or $RECYCLE.BIN, a
// backup, a volume, an image a container uses (running or stopped), one the
// newest backup ran (pinImages starts it again), one kept to undo an update
// (updates.RollbackRef), or one of an app removed or updated this week.

// cleanKey is the setting; anything but false is on.
const cleanKey = "DISK_CLEANUP"

// cleanEvery is how often it runs: weekly, from the nightly backup (a
// little under seven days, so a backup an hour early doesn't skip a week).
const cleanEvery = 7*24*time.Hour - 3*time.Hour

// logQuietAge is how old a Library log of a run that changed nothing must
// be to go; others stay their 30 days (media.LogKeep).
const logQuietAge = 7 * 24 * time.Hour

// cleanState is when the clean last ran.
type cleanState struct {
	Last time.Time `json:"last"`
}

func (h *Cmd) cleanStatePath() string { return filepath.Join(h.LogsDir(), "selfclean.json") }

// cleaned is what one clean did.
type cleaned struct {
	Freed  int64    // bytes, as the engine and the files said
	Images []string // the references removed: of apps no longer installed
	Old    []string // installed apps' older versions removed
	Logs   int      // Library's logs removed
}

// WeeklyClean runs the clean when it is on and a week has passed, and says
// in Recent activity what it freed.
func (h *Cmd) WeeklyClean(ctx context.Context, client *docker.Client, report *detect.Report, containers []docker.Container, now time.Time) {
	env := h.EnvMap()
	if strings.EqualFold(strings.TrimSpace(env[cleanKey]), "false") {
		return
	}
	var st cleanState
	if data, err := os.ReadFile(h.cleanStatePath()); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	if now.Sub(st.Last) < cleanEvery {
		return
	}
	h.UI.Info("the weekly clean: the homelab's own leftovers")
	c := h.selfClean(ctx, client, report, containers, now)
	st.Last = now
	h.NoteSent(h.cleanStatePath(), "the weekly clean", st)
	if c.Freed == 0 && c.Logs == 0 {
		h.UI.OK("the weekly clean: nothing to clear")
		return
	}
	text := cleanWords(c)
	h.UI.OK("%s", text)
	h.Record("cleanup", "", "the weekly clean", text)
}

// cleanWords is the line in Recent activity: "Cleared the homelab's
// leftovers: 13.8 GB freed (3 images of apps no longer installed, Docker's
// build cache), and 11,184 of Library's logs of runs that changed nothing".
func cleanWords(c cleaned) string {
	var what []string
	if n := len(c.Old); n > 0 {
		what = append(what, plural(n, "older version")+" of installed apps")
	}
	if n := len(c.Images); n > 0 {
		what = append(what, plural(n, "image")+" of apps no longer installed")
	}
	what = append(what, "Docker's build cache and untagged images")
	s := "Cleared the homelab's leftovers: " + diskspace.Size(uint64(max(c.Freed, 0))) + " freed (" + strings.Join(what, ", ") + ")" // #nosec G115 -- not negative
	if c.Logs > 0 {
		s += ", and " + commaInt(c.Logs) + " of Library's logs of runs that changed nothing"
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// commaInt is 11184 as "11,184".
func commaInt(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// selfClean clears the leftovers now.
func (h *Cmd) selfClean(ctx context.Context, client *docker.Client, report *detect.Report, containers []docker.Container, now time.Time) cleaned {
	var c cleaned
	// Docker's build cache, and images no tag points to (as Fix does when a
	// disk is low): the engine never removes one a container uses.
	for _, args := range [][]string{{"builder", "prune", "--force"}, {"image", "prune", "--force"}} {
		out, err := client.Runner.Output(ctx, client.Bin, args...)
		if err != nil {
			h.UI.Warn("docker %s: %v", strings.Join(args, " "), err)
			continue
		}
		c.Freed += reclaimed(string(out))
	}
	gone, old, freed := h.unusedAppImages(ctx, client, report, containers, now)
	for _, list := range []struct {
		refs []string
		into *[]string
	}{{gone, &c.Images}, {old, &c.Old}} {
		for _, ref := range list.refs {
			// Not forced: the engine refuses one a container still uses.
			if err := client.RemoveImage(ctx, ref); err != nil {
				h.UI.Warn("leaving %s: %v", ref, err)
				continue
			}
			*list.into = append(*list.into, ref)
			c.Freed += freed[ref]
		}
	}
	n, b := quietLibraryLogs(media.LogDir(h.Root), now)
	c.Logs, c.Freed = n, c.Freed+b
	return c
}

var reclaimedRe = regexp.MustCompile(`(?m)^Total(?: reclaimed space)?:\s*(\S+)`)

// reclaimed is the space a prune said it freed: "Total reclaimed space:
// 1.2GB" (image prune), "Total:\t1.9GB" (builder prune).
func reclaimed(out string) int64 {
	m := reclaimedRe.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	return int64(cli.ParseSize(m[1]))
}

// unusedAppImages are the images nothing needs of catalog apps no longer
// installed (gone), and the older versions of apps still installed (old),
// with the size each frees.
func (h *Cmd) unusedAppImages(ctx context.Context, client *docker.Client, report *detect.Report, containers []docker.Container, now time.Time) (gone, old []string, sizes map[string]int64) {
	images, err := client.Images(ctx)
	if err != nil {
		h.UI.Warn("listing the images: %v", err)
		return nil, nil, nil
	}
	// Kept: any image a container was made from, whatever its state, by its
	// ID and by the name it was started from (on the owner's Mac the proxy's
	// container gave an image ID no longer listed, its image listed under its
	// name with another).
	keep, named := map[string]bool{}, map[string]bool{}
	for _, ctr := range containers {
		keep[ctr.ImageID] = true
		if ctr.Image != "" {
			named[refKey(ctr.Image)] = true
		}
	}
	// The newest backup's apps' images: a restore starts those (pinImages).
	if p := backupcmd.NewestIn(h.StagingDir("databases", backup.ImagesFolder)); p != "" {
		if im, err := backup.LoadImages(p); err == nil {
			for _, a := range im.Apps {
				keep[a.ImageID] = true
			}
		}
	}
	// An update to undo: the image under its rollback name, by any name.
	for _, im := range images {
		if strings.HasPrefix(im.Repository, "homelab-rollback/") {
			keep[im.ID] = true
		}
	}
	// Apps removed, updated or rolled back this past week keep theirs.
	recent := map[string]bool{}
	if entries, err := history.List(h.Root, history.Filter{Limit: 500}); err == nil {
		for _, e := range entries {
			if e.App != "" && now.Sub(e.At) < updates.Keep && (e.Kind == "remove" || e.Kind == "update" || e.Kind == "rollback") {
				recent[e.App] = true
			}
		}
	}
	// The repositories of apps not installed, but only those no installed
	// app also runs from (a database image shared between apps).
	// Of apps updated, rolled back or removed this past week, every version stays (the undo window); of
	// every app, the version its compose file names now, even with no container (it starts from that one,
	// and a homelab/* image is built here, not pulled again).
	lookup := compose.MapLookup(h.EnvMap())
	notInstalled, installed, held := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, a := range h.Catalog.Apps {
		if a.Native() != nil || a.Image == "" {
			continue
		}
		ref, err := compose.Interpolate(a.Image, lookup)
		if err != nil || ref == "" {
			continue
		}
		repo := imageRepo(ref)
		named[refKey(ref)] = true
		switch st, _ := report.State(a.ID); {
		case recent[a.ID]:
			held[repo] = true
		case st == detect.Running || st == detect.Stopped:
			installed[repo] = true
		default:
			notInstalled[repo] = true
		}
	}
	sizes = map[string]int64{}
	for _, im := range images {
		repo := imageRepo(im.Repository)
		if im.Tag == "<none>" || im.Repository == "<none>" || held[repo] || keep[im.ID] {
			continue
		}
		switch {
		case installed[repo]:
			// An older version of an app still installed: no container started from it, and not the one named now.
			if named[refKey(im.Ref())] {
				continue
			}
			old = append(old, im.Ref())
		case notInstalled[repo]:
			gone = append(gone, im.Ref())
		default:
			continue
		}
		sizes[im.Ref()] = int64(cli.ParseSize(im.Size))
	}
	return gone, old, sizes
}

// refKey is an image's name as one key whichever way it's written:
// "docker.io/library/postgres" is "postgres:latest". A name by digest
// keeps its digest.
func refKey(ref string) string {
	if name, digest, ok := strings.Cut(ref, "@"); ok {
		return imageRepo(name) + "@" + digest
	}
	tag := "latest"
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		tag = ref[i+1:]
	}
	return imageRepo(ref) + ":" + tag
}

// imageRepo is an image's repository as docker image ls lists it, without
// its tag or digest, and Docker Hub's names short: "docker.io/library/
// postgres:16" is "postgres", "lscr.io/linuxserver/mealie:latest" is
// "lscr.io/linuxserver/mealie".
func imageRepo(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	ref = strings.TrimPrefix(ref, "docker.io/")
	ref = strings.TrimPrefix(ref, "index.docker.io/")
	return strings.TrimPrefix(ref, "library/")
}

// logName is a Library job log's name: <kind>-<action>-<YYYYMMDD-HHMMSS>.jsonl.
var logName = regexp.MustCompile(`^([a-z]+)-([a-z-]+)-\d{8}-\d{6}\.jsonl$`)

// quietWhenNothing are the runs that change files, but whose result says
// when they changed none (media.Describe makes no line for them then).
var quietWhenNothing = map[string]bool{
	"movies collect": true, "tv collect": true, "movies dedupe": true, "tv dedupe": true, "movies leftovers": true, "tv leftovers": true, "movies letgo": true, "tv letgo": true,
	"movies posters": true, "tv posters": true, "scrubber scan": true, "inbox scan": true, "trash restore": true,
}

// quietLibraryLogs removes Library's logs older than a week of runs that
// changed nothing, and says how many and their bytes. A log is kept when it
// is younger, when it warned or failed, when its run is not one Library
// knows, or when its result is missing or says something changed.
func quietLibraryLogs(dir string, now time.Time) (int, int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	n, freed := 0, int64(0)
	for _, e := range entries {
		m := logName.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < logQuietAge {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if !changedNothing(path, m[1], m[2]) {
			continue
		}
		if os.Remove(path) == nil {
			n++
			freed += info.Size()
		}
	}
	return n, freed
}

// changedNothing reads one log: a run that only looks (no media lock: a
// status, a preview), or one whose result says it changed nothing.
func changedNothing(path, kind, action string) bool {
	a, err := media.Lookup(kind, action)
	if err != nil {
		return false
	}
	f, err := os.Open(path) // #nosec G304 -- a log in Library's own folder
	if err != nil {
		return false
	}
	defer f.Close()
	var result map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for sc.Scan() {
		ev, ok := media.ParseEvent(sc.Text())
		if !ok {
			continue
		}
		switch ev.Type {
		case "fail", "warn":
			return false
		case "result":
			result = ev.Raw
		}
	}
	if sc.Err() != nil {
		return false
	}
	if !a.Lock {
		ok, said := result["ok"].(bool)
		return !said || ok
	}
	if ok, said := result["ok"].(bool); said && !ok {
		return false // the run gave up: its log says why
	}
	if result == nil || !quietWhenNothing[kind+" "+action] {
		return false
	}
	text, _ := media.Describe(kind, media.Run{Action: action, OK: true, Result: result})
	return text == ""
}
