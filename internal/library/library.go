// Package library is Library's screen (Tidy Up): what it shows, read without Python, its
// settings, and its jobs, which run homelab media and pass the engines' events on. The desktop
// app (app/tidy.go) and homelab serve, for Homelab Wizard on another computer (the mirror), both
// answer the screen from here, so the two never drift apart.
package library

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/romm"
)

// Save keeps settings in the homelab's .env: the desktop app's SaveSettings, or homelab serve's
// (with who asked in its record).
type Save func(values map[string]string) error

// TidyUp is what the Tidy Up screen shows.
type TidyUp struct {
	Libraries []TidyLibrary    `json:"libraries"`
	Lock      *media.Lock      `json:"lock,omitempty"`
	Stale     *media.Lock      `json:"stale,omitempty"`
	Activity  []media.Activity `json:"activity"`
	Freed     int64            `json:"freed"`
	Checks    []media.Check    `json:"checks"`
	Inbox     TidyInbox        `json:"inbox"`
	// Today is what the inbox filed today, newest first (What I did today).
	Today []media.Filed `json:"today"`
	// Needs is what the inbox couldn't place, or Undo put back (Needs a look).
	Needs []media.Need `json:"needs"`
	// MediaRoot is where the libraries live (MEDIA_ROOT, resolved).
	MediaRoot string `json:"mediaRoot"`
	// Settings are the TIDY_ settings from .env, for the screen's words.
	Settings map[string]string `json:"settings"`
	// Reports is the folder the engines write their reports into.
	Reports string `json:"reports"`
	Trash   string `json:"trash"` // "the Trash", or "the Recycle Bin"
	// Tdarr are the libraries homelab media tdarr setup made ("movies", "tv").
	Tdarr map[string]string `json:"tdarr,omitempty"`
	// Drive is the disk most of the libraries are on, and its space; none
	// when no library's folder is there.
	Drive *TidyDrive `json:"drive,omitempty"`
	// Podcasts is Library's last look at Audiobookshelf's podcasts (homelab
	// media podcasts tend, every half hour): how many, what it asked for, and
	// those that can't keep up, with why. None before the first look.
	Podcasts *media.Run `json:"podcasts,omitempty"`
	// Games is RomM's games folder, read only; none on a homelab from before it.
	Games *TidyGames `json:"games,omitempty"`
	// Fix is Fix all: what one press would set right, and what the last one did.
	Fix *FixAll `json:"fix,omitempty"`
	// PodcastsFolder is Audiobookshelf's podcasts folder, read only: each podcast's episodes
	// and size for the Podcasts page (Podcasts above is Library's last look through its API).
	PodcastsFolder *TidyPodcasts `json:"podcastsFolder,omitempty"`
	// WaitingFor is the media drive while the system doesn't let it be read yet
	// (macOS asks, and someone has to click Allow): nothing else of it was read.
	WaitingFor string `json:"waitingFor,omitempty"`
	// NeverHere: the libraries are set to a drive this homelab has never seen, so
	// where they live is asked, with this computer's own disk to choose.
	NeverHere bool `json:"neverHere,omitempty"`
}

// TidyDrive is the media drive: its name ("Hobbies", "M:"; "" for the
// machine's own disk) and space in bytes.
type TidyDrive struct {
	Name  string `json:"name,omitempty"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
	// FullOn is about when it fills at the rate it has been (YYYY-MM-DD),
	// from the watchdog's daily readings: none within a year, or too few of
	// them. Grew is what grew most on it this week ("TV +12 GB").
	FullOn string `json:"fullOn,omitempty"`
	Grew   string `json:"grew,omitempty"`
}

// TidyLibrary is one library: its folder, where it stands, and its last runs.
type TidyLibrary struct {
	Kind   string               `json:"kind"`
	Folder string               `json:"folder"`
	Found  bool                 `json:"found"`
	Stage  string               `json:"stage"` // music: new, scanned, built, swapped, verified, freed
	Last   map[string]media.Run `json:"last,omitempty"`
	Freed  int64                `json:"freed"`
	// Counts are the engine's own record (movies, tv: lean, bloated,
	// queued, failed; audiobooks: merged, failed), from ~/.homelab-media.
	Counts map[string]int `json:"counts,omitempty"`
	// Waiting: downloads in Tdarr's queue before they're filed.
	Waiting int `json:"waiting,omitempty"`
	// Size is the library's size on disk as last measured (in the
	// background, at most every few hours); 0 until it has been.
	Size int64 `json:"size,omitempty"`
	// NoCalibre: books in a folder that isn't a Calibre library (no
	// metadata.db), Loose of them, for Make a Calibre library to offer.
	NoCalibre bool `json:"noCalibre,omitempty"`
	Loose     int  `json:"loose,omitempty"`
	// Shrinking is what Tdarr is shrinking of a film or TV library, as
	// the last Collect saw it (every few minutes); none when nothing is
	// with Tdarr, or when that look is too old to say.
	Shrinking *TidyShrinking `json:"shrinking,omitempty"`
	// ComicVineKey: comics only, whether Settings has a Comic Vine key
	// (COMICVINE_API_KEY), never the key; without one, Check asks for it.
	ComicVineKey bool `json:"comicVineKey,omitempty"`
	// Damaged, music only: songs that changed on the drive by themselves, by path under the library.
	Damaged []string `json:"damaged,omitempty"`
	// Going, films and shows only: those marked to let go, waiting for this computer to put them in the Trash.
	Going []TidyGoing `json:"going,omitempty"`
	// NotSetUp: never had a folder or a run, and its drive is there (a
	// library that is away is never this; see notSetUp).
	NotSetUp bool `json:"notSetUp,omitempty"`
	// Soulseek: music only, whether slskd is set up (its key and a Soulseek
	// sign-in in Settings), so clean albums can be swapped for explicit ones.
	Soulseek bool `json:"soulseek,omitempty"`
	// Hidden: left out of Library (TIDY_HIDDEN).
	Hidden bool `json:"hidden,omitempty"`
	// InUse says what it has under way, so it can't be hidden; "" when
	// nothing is.
	InUse string `json:"inUse,omitempty"`
}

// TidyShrinking is a film or TV library's videos with Tdarr: how many
// are left, the ones it is on, and roughly when all are done (Unix
// seconds; none until a video's pace is known).
type TidyShrinking struct {
	At     float64       `json:"at"`
	Left   int           `json:"left"`
	On     []TidyVideoOn `json:"on"`
	Each   *float64      `json:"each,omitempty"`
	DoneAt *float64      `json:"doneAt,omitempty"`
}

// TidyVideoOn is a video Tdarr is shrinking now: its name, how far it is
// (0 to 100), and when it'll be done (none while Tdarr can't say).
type TidyVideoOn struct {
	Name    string   `json:"name"`
	Percent int      `json:"percent"`
	DoneAt  *float64 `json:"doneAt,omitempty"`
}

// shrinkingFresh is how old Collect's look at Tdarr may be and still be
// shown: it looks every five minutes while anything is with Tdarr.
const shrinkingFresh = 30 * time.Minute

// TidyInbox is the Downloads watcher: the folders it watches (Gone: those
// not there now, a drive unplugged), and When it files what's in them
// (TIDY_INBOX_WHEN: arrive, daily, or manual).
type TidyInbox struct {
	Folders  []string   `json:"folders"`
	Gone     []string   `json:"gone,omitempty"`
	When     string     `json:"when"`
	Watching bool       `json:"watching"`
	Last     *media.Run `json:"last,omitempty"`
}

// Read reads Tidy Up's record, the lock, and what this machine has.
func Read(ctx context.Context, root string) (TidyUp, error) {
	env := core.Env(root)
	home, _ := os.UserHomeDir()
	rec := media.LoadRecord(root)
	out := TidyUp{Activity: rec.Activity, Settings: map[string]string{}, Reports: media.ReportsDir(root),
		Trash: media.TrashName(goruntime.GOOS), Tdarr: rec.TdarrLibraries}
	if out.Activity == nil {
		out.Activity = []media.Activity{}
	}
	if r, ok := rec.Last["podcasts"]["tend"]; ok {
		out.Podcasts = &r
	}
	for k, v := range env {
		if strings.HasPrefix(k, "TIDY_") {
			out.Settings[k] = v
		}
	}
	if l, running := media.ReadLock(root); running {
		out.Lock = &l
	} else if l.PID > 0 {
		out.Stale = &l
	}
	out.MediaRoot = mediaRoot(env, home)
	if out.WaitingFor = waitingFor(out.MediaRoot); out.WaitingFor != "" {
		for _, kind := range media.Kinds {
			out.Libraries = append(out.Libraries, TidyLibrary{Kind: kind, Folder: media.Library(env, home, kind), Last: rec.Last[kind]})
		}
		out.Checks, out.Today, out.Needs = []media.Check{}, []media.Filed{}, []media.Need{}
		return out, nil
	}
	sizes := media.LoadSizes(home)
	out.NeverHere = neverHere(out.MediaRoot, rec, sizes)
	present := map[string]string{}
	var locs []diskspace.Location
	for _, kind := range media.Kinds {
		lib := TidyLibrary{Kind: kind, Folder: media.Library(env, home, kind), Last: rec.Last[kind], Freed: rec.Freed[kind]}
		_, err := os.Stat(lib.Folder)
		lib.Found = err == nil
		lib.Stage = stage(kind, rec.Last[kind])
		lib.Counts, lib.Waiting = engineCounts(home, kind)
		lib.Shrinking = engineShrinking(home, kind, time.Now())
		lib.Size = sizes[kind].Bytes
		if kind == "music" {
			lib.Damaged = media.DamagedSongs(root)
		}
		if kind == "movies" || kind == "tv" {
			lib.Going = going(root, kind)
		}
		if kind == "comics" {
			lib.ComicVineKey = isSet(env["COMICVINE_API_KEY"])
		}
		if kind == "music" {
			lib.Soulseek = isSet(env["SLSKD_API_KEY"]) && isSet(env["SOULSEEK_USER"])
		}
		if lib.Found && kind == "books" && !media.IsCalibreLibrary(lib.Folder) {
			lib.NoCalibre, lib.Loose = true, media.LooseBooks(lib.Folder)
		}
		if lib.Found {
			present[kind] = lib.Folder
			locs = append(locs, diskspace.Location{Name: kind, Path: lib.Folder})
		}
		out.Freed += lib.Freed
		out.Libraries = append(out.Libraries, lib)
	}
	hidden := hiddenSections(env["TIDY_HIDDEN"])
	for i := range out.Libraries {
		l := &out.Libraries[i]
		l.NotSetUp = notSetUp(*l, env)
		l.Hidden = slices.Contains(hidden, l.Kind)
		l.InUse = inUse(*l, out.Lock)
	}
	out.Fix = ReadFix(root, out.Libraries)
	games := readGames(mediaRoot(env, home))
	games.Hidden = slices.Contains(hidden, Games)
	games.Last = rec.Last[Games]
	games.Romm = romm.State(root, env, rec)
	games.NotSetUp = games.NotSetUp && len(games.Last) == 0
	if games.Found {
		games.Size = sizes[Games].Bytes
		present[Games] = games.Folder
	}
	out.Games = &games
	pods := readPodcasts(mediaRoot(env, home), out.Podcasts != nil)
	pods.Hidden = slices.Contains(hidden, Podcasts)
	out.PodcastsFolder = &pods
	out.Drive = mediaDrive(locs)
	out.Drive.ahead(root, home, env, locs, time.Now())
	// Measured again in the background when older than six hours: the next read has them.
	RefreshSizes(home, present, 6*time.Hour, time.Now)
	out.Inbox = TidyInbox{Folders: media.InboxFolders(env, home), When: inboxWhen(env["TIDY_INBOX_WHEN"]), Watching: !offSetting(env["TIDY_UP"]) && !offSetting(env["TIDY_INBOX"])}
	for _, f := range out.Inbox.Folders {
		if _, err := os.Stat(f); err != nil {
			out.Inbox.Gone = append(out.Inbox.Gone, f)
		}
	}
	if r, ok := rec.Last["inbox"]["scan"]; ok {
		out.Inbox.Last = &r
	}
	out.Today = media.FiledToday(root, time.Now())
	out.Needs = media.NeedsLook(root)
	out.Checks = media.Preflight(ctx, media.DefaultProbe(), env, home)
	return out, nil
}

// RefreshSizes starts the background measure (a test swaps it, so nothing
// keeps writing into its temporary home after it ends).
var RefreshSizes = media.RefreshSizes

// mediaDrive is the disk holding the most libraries (the media drive), by
// the name of its top folder: "Hobbies" for /Volumes/Hobbies/music, "M:" on
// Windows.
func mediaDrive(locs []diskspace.Location) *TidyDrive {
	var best *diskspace.Volume
	for _, v := range diskspace.Check(locs) {
		if best == nil || len(v.Names) > len(best.Names) {
			v := v
			best = &v
		}
	}
	if best == nil {
		return nil
	}
	return &TidyDrive{Name: driveName(best.Path, os.Getenv("USER")), Free: best.Free, Total: best.Total}
}

// ahead says about when the drive fills and what grew on it, from the
// readings the watchdog and the nightly backup keep. It only reads.
func (d *TidyDrive) ahead(root, home string, env map[string]string, locs []diskspace.Location, now time.Time) {
	if d == nil {
		return
	}
	names := map[string]bool{}
	for _, l := range locs {
		names[l.Name] = true
	}
	// The history is by the first of the homelab's folders on each disk:
	// theirs first, then the libraries, says which disk is this one.
	var on *diskspace.Volume
	most := 0
	for _, v := range diskspace.Check(append(diskspace.Locations(root, home, env), locs...)) {
		n := 0
		for _, x := range v.Names {
			if names[x] {
				n++
			}
		}
		if n > most {
			v := v
			on, most = &v, n
		}
	}
	if on == nil {
		return
	}
	if days, _, ok := diskspace.Runway(diskspace.LoadHistory(diskspace.HistoryPath(root))[on.Names[0]], now); ok && days <= 365 {
		d.FullOn = now.AddDate(0, 0, int(days)).Format(time.DateOnly)
	}
	d.Grew = diskspace.GrowthWords(diskspace.OnDisk(diskspace.Grown(diskspace.LoadGrowth(diskspace.GrowthPath(root))), *on), 3)
}

// driveName is a drive's name from a folder on it: the volume's name on a Mac
// (/Volumes/Hobbies), a mounted drive's on Linux (/media/you/Hobbies or
// /media/Hobbies, /run/media/deck/Hobbies, /mnt/Hobbies), the drive letter
// on Windows, else "" (the machine's own disk).
func driveName(p, user string) string {
	if v := filepath.VolumeName(p); v != "" {
		return v
	}
	parts := strings.Split(filepath.ToSlash(filepath.Clean(p)), "/")
	at := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	switch at(1) {
	case "Volumes", "mnt":
		return at(2)
	case "media":
		if at(2) == user && at(3) != "" {
			return at(3)
		}
		return at(2)
	case "run":
		if at(2) == "media" {
			return at(4)
		}
	}
	return ""
}

// isSet is whether a setting from .env has a value of its own, not the example's __REPLACE_ME__.
func isSet(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && !strings.HasPrefix(v, "__")
}

func offSetting(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "false" || v == "0" || v == "no" || v == "off"
}

// nothingToCompare is a music check that couldn't run for want of the old library. The engine is vendored; its words are
// matched here. The old library is kept inside the music folder, so an unplugged drive never reads as this.
func nothingToCompare(verify media.Run) bool {
	return !verify.OK && strings.Contains(strings.ToLower(verify.Why), "no backup of your originals")
}

// stage is where a library's cleanup stands, from its last runs.
func stage(kind string, last map[string]media.Run) string {
	// A finalize that stopped because the library was swapped in already (by an earlier run whose end the
	// app didn't see) is where finalize leads: counted as done, so the screen moves on to Check instead of
	// asking to swap in again. The engine is vendored; its words are matched here.
	if f, ok := last["finalize"]; ok && !f.OK && strings.Contains(strings.ToLower(f.Why), "already swapped in") {
		last = maps.Clone(last)
		f.OK = true
		last["finalize"] = f
	}
	after := func(a, b string) bool {
		ra, ok := last[a]
		return ok && ra.OK && (last[b].At.IsZero() || ra.At.After(last[b].At))
	}
	switch kind {
	case "music":
		switch {
		// The old library is gone already (freed another way): a check has nothing to compare with, and never will,
		// so the clean-up is over rather than asked about for good.
		case nothingToCompare(last["verify"]) && last["verify"].At.After(last["finalize"].At) && after("finalize", "undo") && after("finalize", "run"):
			return "freed"
		case after("free-space", "run") && after("free-space", "finalize"):
			return "freed"
		case after("verify", "finalize") && after("finalize", "undo"):
			return "verified"
		case after("finalize", "undo") && after("finalize", "run"):
			return "swapped"
		case after("run", "scan") || last["run"].OK:
			return "built"
		case last["scan"].OK:
			return "scanned"
		}
	case "books":
		switch {
		case after("apply", "review"):
			return "applied"
		case last["review"].OK:
			return "reviewed"
		}
	case "comics":
		// Filed until an Undo after it: Recently done offers Undo meanwhile.
		switch {
		case after("file", "undo"):
			return "filed"
		case last["scan"].OK:
			return "scanned"
		}
	default:
		if last["run"].OK {
			return "running"
		}
		if last["scan"].OK {
			return "scanned"
		}
	}
	return "new"
}

// engineCounts reads an engine's own record in ~/.homelab-media.
func engineCounts(home, kind string) (map[string]int, int) {
	data, err := os.ReadFile(filepath.Join(home, ".homelab-media", kind+".json"))
	if err != nil {
		return nil, 0
	}
	var st struct {
		Files   map[string]struct{ Status string } `json:"files"`
		Pending map[string]json.RawMessage         `json:"pending"`
		Done    map[string]json.RawMessage         `json:"done"`
		Failed  map[string]json.RawMessage         `json:"failed"`
	}
	if json.Unmarshal(data, &st) != nil {
		return nil, 0
	}
	counts := map[string]int{}
	for _, f := range st.Files {
		counts[f.Status]++
	}
	if st.Done != nil {
		counts["merged"] = len(st.Done)
	}
	if len(st.Failed) > 0 {
		counts["failed"] += len(st.Failed)
	}
	return counts, len(st.Pending)
}

// engineShrinking reads what the film or TV engine last saw Tdarr
// shrinking (its "shrinking", written by Collect); none when there is
// none, or when it is older than shrinkingFresh (Collect stopped looking:
// Tdarr away, the homelab stopped), so a stale video isn't shown as on.
func engineShrinking(home, kind string, now time.Time) *TidyShrinking {
	if kind != "movies" && kind != "tv" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(home, ".homelab-media", kind+".json"))
	if err != nil {
		return nil
	}
	var st struct {
		Shrinking *struct {
			At     float64  `json:"at"`
			Left   int      `json:"left"`
			Each   *float64 `json:"each"`
			DoneAt *float64 `json:"done_at"`
			On     []struct {
				Name    string   `json:"name"`
				Percent int      `json:"percent"`
				DoneAt  *float64 `json:"done_at"`
			} `json:"on"`
		} `json:"shrinking"`
	}
	if json.Unmarshal(data, &st) != nil || st.Shrinking == nil || st.Shrinking.Left <= 0 {
		return nil
	}
	sh := st.Shrinking
	at := time.Unix(0, int64(sh.At*1e9))
	if at.After(now.Add(time.Minute)) || now.Sub(at) > shrinkingFresh {
		return nil
	}
	out := &TidyShrinking{At: sh.At, Left: sh.Left, Each: sh.Each, DoneAt: sh.DoneAt, On: []TidyVideoOn{}}
	for _, v := range sh.On {
		out.On = append(out.On, TidyVideoOn{Name: v.Name, Percent: max(0, min(100, v.Percent)), DoneAt: v.DoneAt})
	}
	return out
}
