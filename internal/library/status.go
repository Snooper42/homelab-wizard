// Where each library stands beyond its folder: never set up, hidden from Library, or busy with
// work that must stay in sight; Games, RomM's ROMs, and Podcasts, Audiobookshelf's downloads, only
// counted here.

package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Games is Library's seventh section: RomM's library (${MEDIA_ROOT}/games, RomM's Structure A:
// roms/{platform}/, bios/{platform}/). It is not one of media.Kinds: Preflight and storage care
// don't walk it. Library counts what is there, and its own engine files it (homelab media games).
const Games = "games"

// Podcasts is Library's eighth section: Audiobookshelf's podcasts folder (${MEDIA_ROOT}/podcasts,
// a folder each podcast, its episodes in it). Like Games it is not one of media.Kinds: Library
// only reads what is there; Audiobookshelf downloads into it, and nothing here writes to it.
const Podcasts = "podcasts"

// Sections are what Library can show and hide: every library, then Games, then Podcasts.
func Sections() []string { return append(slices.Clone(media.Kinds), Games, Podcasts) }

// TidyGames is the games' folder as Library reads it: whether it is there, and each platform
// under roms/ with how many games it holds. Reading it moves nothing; homelab media games files it.
type TidyGames struct {
	Folder    string         `json:"folder"`
	Found     bool           `json:"found"`
	NotSetUp  bool           `json:"notSetUp,omitempty"`
	Hidden    bool           `json:"hidden,omitempty"`
	Platforms []TidyPlatform `json:"platforms"`
	// Games is every platform's games added up.
	Games int `json:"games"`
	// Size is the whole folder's as last measured (media.RefreshSizes), as a library's is.
	Size int64 `json:"size,omitempty"`
	// Last is Games' engine's last run of each action (scan, file, undo), as a library's is.
	Last map[string]media.Run `json:"last,omitempty"`
	// Romm is whether RomM looks again by itself once games are filed: "on",
	// "off" (never connected), or "again" (it stopped taking the connection).
	// None without RomM.
	Romm string `json:"romm,omitempty"`
}

// TidyPlatform is one folder under roms/ (RomM's platform slug, "snes", "ps") and its games.
type TidyPlatform struct {
	Slug  string `json:"slug"`
	Games int    `json:"games"`
	// Bios is how many files bios/{platform} holds (counted, never opened or moved).
	Bios int `json:"bios,omitempty"`
}

// TidyPodcasts is the podcasts' folder as Library reads it: whether it is there, how many
// podcasts, their episodes and their size. Nothing in it is ever moved, renamed or opened.
type TidyPodcasts struct {
	Folder   string `json:"folder"`
	Found    bool   `json:"found"`
	NotSetUp bool   `json:"notSetUp,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	Podcasts int    `json:"podcasts"`
	Episodes int    `json:"episodes"`
	Size     int64  `json:"size"`
}

// readPodcasts reads the podcasts' folder: each podcast once, its episodes and their size (the
// list Library keeps in memory for the page's table). looked: Library has had an answer from
// Audiobookshelf about its podcasts, so a missing folder is never Not set up.
func readPodcasts(root string, looked bool) TidyPodcasts {
	p := TidyPodcasts{Folder: filepath.Join(root, Podcasts)}
	if fi, err := os.Stat(p.Folder); err != nil || !fi.IsDir() {
		_, err := os.Stat(root)
		p.NotSetUp = err == nil && !looked
		return p
	}
	p.Found = true
	items, _ := collection(p.Folder, Podcasts)
	for _, it := range items {
		p.Podcasts++
		p.Episodes += it.Episodes
		p.Size += it.Size
	}
	return p
}

// hiddenSections reads TIDY_HIDDEN: the sections Library leaves out, by name, comma separated.
func hiddenSections(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if slices.Contains(Sections(), s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// notSetUp is a library that never was: no folder, no run, never measured, no path chosen for
// it in .env, and the folder it would be in is there. A drive that is away (its folder's parent
// missing too) or a library that ever ran is Folder not found instead, never Not set up, and
// nothing in it is taken as deleted.
func notSetUp(l TidyLibrary, env map[string]string) bool {
	if l.Found || len(l.Last) > 0 || l.Size > 0 || len(l.Counts) > 0 || l.Waiting > 0 || l.Freed > 0 {
		return false
	}
	if strings.TrimSpace(env["TIDY_"+strings.ToUpper(l.Kind)+"_LIBRARY"]) != "" {
		return false
	}
	_, err := os.Stat(filepath.Dir(l.Folder))
	return err == nil
}

// inUse says what a library has under way that must stay in sight (the owner's rule: a swap in
// progress, shrinking, a review or a check waiting on you are never hidden), or "".
func inUse(l TidyLibrary, lock *media.Lock) string {
	if lock != nil && lock.Kind == l.Kind {
		return "a job is running on it"
	}
	switch l.Kind {
	case "music":
		if l.Stage == "built" || l.Stage == "swapped" || l.Stage == "verified" {
			return "its clean-up is part-way"
		}
	case "books":
		if l.Stage == "reviewed" || l.Stage == "applied" {
			return "its review waits on you"
		}
	case "comics":
		if l.Stage == "scanned" || l.Stage == "filed" {
			return "its Comic Vine check waits on you"
		}
	case "movies", "tv":
		if l.Shrinking != nil || l.Counts["queued"] > 0 || l.Waiting > 0 {
			return "it is being shrunk"
		}
	case "audiobooks":
		if l.Stage == "running" {
			return "its merge is part-way"
		}
	}
	return ""
}

// readGames counts what is in the games' folder: each platform folder under roms/, and in it each
// game once, a multi-file set (.cue with its .bin tracks, .gdi, .m3u with its discs, a folder
// dump) as one. Saves and BIOS are never looked at.
func readGames(root string) TidyGames {
	g := TidyGames{Folder: filepath.Join(root, Games), Platforms: []TidyPlatform{}}
	if fi, err := os.Stat(g.Folder); err != nil || !fi.IsDir() {
		_, err := os.Stat(root)
		g.NotSetUp = err == nil
		return g
	}
	g.Found = true
	entries, err := os.ReadDir(filepath.Join(g.Folder, "roms"))
	if err != nil {
		return g
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		n := countGames(filepath.Join(g.Folder, "roms", e.Name()))
		g.Platforms = append(g.Platforms, TidyPlatform{Slug: e.Name(), Games: n, Bios: countFiles(filepath.Join(g.Folder, "bios", e.Name()))})
		g.Games += n
	}
	sort.SliceStable(g.Platforms, func(i, j int) bool {
		if g.Platforms[i].Games != g.Platforms[j].Games {
			return g.Platforms[i].Games > g.Platforms[j].Games
		}
		return g.Platforms[i].Slug < g.Platforms[j].Slug
	})
	return g
}

// countFiles counts the files (not hidden) directly in dir: 0 when it isn't there.
func countFiles(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			n++
		}
	}
	return n
}

// trackExts are the files a .cue or .gdi points at: part of a game, never one of their own.
var trackExts = []string{".bin", ".raw", ".img", ".sub", ".sbi", ".ccd"}

// countGames counts one platform folder's games, one level deep.
func countGames(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	sheets := false
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !e.IsDir() && (ext == ".cue" || ext == ".gdi") {
			sheets = true
		}
	}
	stems := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			stems["/"+name] = true
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if sheets && slices.Contains(trackExts, ext) {
			continue
		}
		stems[strings.TrimSuffix(name, filepath.Ext(name))] = true
	}
	return len(stems)
}

// SetHidden keeps which sections Library leaves out (TIDY_HIDDEN in .env): a library's Hide and
// its Show. It refuses to hide one with work under way, so a swap, a shrink, a review or a check
// that waits on the owner never drops out of sight; showing one again is always allowed.
func SetHidden(d TidyUp, sections []string, save Save) error {
	var keep []string
	for _, s := range sections {
		s = strings.ToLower(strings.TrimSpace(s))
		if !slices.Contains(Sections(), s) {
			return fmt.Errorf("there is no %q to hide", s)
		}
		if !slices.Contains(keep, s) {
			keep = append(keep, s)
		}
	}
	was := hiddenSections(d.Settings["TIDY_HIDDEN"])
	for _, l := range d.Libraries {
		if slices.Contains(keep, l.Kind) && !slices.Contains(was, l.Kind) && l.InUse != "" {
			return errors.New("can't hide " + l.Kind + ": " + l.InUse)
		}
	}
	slices.Sort(keep)
	return save(map[string]string{"TIDY_HIDDEN": strings.Join(keep, ",")})
}
