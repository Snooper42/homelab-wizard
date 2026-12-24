// Fix all: what Library can set right with one press, counted from what its checks already found, and what the last one did.

package library

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// FixPart is one kind of thing Fix all sets right, each with an Undo. In the order they're done: extra copies go before
// names, as two copies of a film can't both have its name.
type FixPart struct {
	ID, Kind string
	// Look finds how many, changing nothing; Apply sets them right.
	Look, Apply []string
	// New: what arrives is set right by itself (never a copy removed).
	New bool
}

// FixParts is every part of Fix all.
var FixParts = []FixPart{
	{ID: "films-twice", Kind: "movies", Look: []string{"scan"}, Apply: []string{"dedupe"}},
	{ID: "films-names", Kind: "movies", Look: []string{"names"}, Apply: []string{"names", "--apply"}, New: true},
	{ID: "episodes-twice", Kind: "tv", Look: []string{"scan"}, Apply: []string{"dedupe"}},
	{ID: "episodes-names", Kind: "tv", Look: []string{"names"}, Apply: []string{"names", "--apply"}, New: true},
	{ID: "music-twice", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "twice", "--apply"}},
	{ID: "music-loose", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "loose", "--apply"}},
	{ID: "albums", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "albums", "--apply"}, New: true},
	{ID: "narrators", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "narrators", "--apply"}, New: true},
	{ID: "pictures", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "pictures", "--apply"}, New: true},
	{ID: "collections", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "collections", "--apply"}, New: true},
	{ID: "books", Kind: "books", Look: []string{"review"}, Apply: []string{"apply"}, New: true},
}

// FixAll is Fix all as the screen shows it.
type FixAll struct {
	// Found is what it would set right now, only those with something.
	Found []FixFound `json:"found"`
	Count int        `json:"count"`
	// Needs waits for the person: which name an artist keeps, a book that looks misfiled.
	Needs []FixFound `json:"needs"`
	// Unlooked: a library here was never looked at.
	Unlooked bool `json:"unlooked,omitempty"`
	// Last is the last Fix all; none before the first.
	Last *FixRun `json:"last,omitempty"`
	// Now is the part being set right (or put back) by any window or device; "" when none is.
	Now string `json:"now,omitempty"`
}

// FixFound is how many of one part.
type FixFound struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	N    int    `json:"n"`
}

// FixRun is one Fix all.
type FixRun struct {
	At      time.Time `json:"at"`
	Stopped bool      `json:"stopped,omitempty"`
	Parts   []FixDone `json:"parts"`
}

// FixDone is what a part came to.
type FixDone struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Done int    `json:"done"`
	// Failed: those that couldn't be set right; Why, when the part couldn't run.
	Failed int    `json:"failed,omitempty"`
	Why    string `json:"why,omitempty"`
	// Undo: it can be put back now.
	Undo   bool `json:"undo,omitempty"`
	Undone bool `json:"undone,omitempty"`
	// Run is its run in the trash log. Stamp is Calibre's database as Fix all left it: Undo puts the whole database
	// back, so it's offered only while nothing has been added or edited since.
	Run   string `json:"run,omitempty"`
	Stamp int64  `json:"stamp,omitempty"`
}

// FixState is data/media-fix.json.
type FixState struct {
	Last *FixRun `json:"last,omitempty"`
	// Known are the things found the first time each part was looked at (and since): they wait for Fix all. Anything
	// else is new, and set right by itself.
	Known  map[string][]string `json:"known,omitempty"`
	Looked time.Time           `json:"looked,omitzero"`
	// Now is the Fix all under way, for every other window and device to follow.
	Now *FixNow `json:"now,omitempty"`
}

// FixNow is the process at it, since when, and the part it's on.
type FixNow struct {
	PID   int       `json:"pid"`
	Start time.Time `json:"start"`
	ID    string    `json:"id"`
}

// Running is the part a Fix all is on now; "" when none runs (one that ended without saying so isn't running).
func (s FixState) Running() string {
	if s.Now == nil || !media.Runs(s.Now.PID, s.Now.Start) {
		return ""
	}
	return s.Now.ID
}

func fixPath(root string) string { return filepath.Join(root, "data", "media-fix.json") }

// LoadFix reads the state; none is an empty one.
func LoadFix(root string) FixState {
	var s FixState
	if data, err := os.ReadFile(fixPath(root)); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

// Save writes it whole.
func (s FixState) Save(root string) error {
	if err := os.MkdirAll(filepath.Dir(fixPath(root)), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return lockedfile.Write(fixPath(root), append(data, '\n'), 0o644)
}

// FixHere are the parts whose library is here to be looked at.
func FixHere(libs []TidyLibrary) []FixPart {
	return slices.DeleteFunc(slices.Clone(FixParts), func(p FixPart) bool {
		i := slices.IndexFunc(libs, func(l TidyLibrary) bool { return l.Kind == p.Kind })
		return i < 0 || !libs[i].Found || libs[i].Hidden || libs[i].NoCalibre
	})
}

// newer is a kind's run of an action, when it's newer than another's.
func newer(last map[string]media.Run, action, than string) bool {
	a, ok := last[action]
	return ok && a.OK && a.At.After(last[than].At)
}

// FixIDs are the things a part's last look found that it would set right, and whether it was ever looked at.
func FixIDs(root string, p FixPart, last map[string]media.Run) (ids []string, looked bool) {
	run, ok := last[p.Look[0]]
	if !ok || !run.OK {
		return nil, false
	}
	list := func(rows any) []string {
		out := []string{}
		for _, r := range anySlice(rows) {
			if m, ok := r.(map[string]any); ok {
				id, _ := m["id"].(string)
				out = append(out, id)
			}
		}
		return out
	}
	rows := func(key string) []string { return list(run.Result[key]) }
	switch p.ID {
	case "narrators", "pictures", "collections":
		parts, _ := run.Result["rows"].(map[string]any)
		return list(parts[p.ID]), true
	case "films-names", "episodes-names":
		return rows("rows"), true
	case "music-twice":
		return rows("twice"), true
	case "music-loose":
		return rows("loose"), true
	case "albums":
		if _, asked := run.Result["albums"]; !asked {
			return nil, false // a look from before album names were looked for
		}
		return rows("albums"), true
	case "books":
		ids = []string{}
		if newer(last, "apply", "review") && !newer(last, "undo", "apply") {
			return ids, true
		}
		books, _ := Review(root)
		for _, b := range books {
			if !b.Held {
				ids = append(ids, strconv.Itoa(b.ID))
			}
		}
		return ids, true
	}
	return nil, true
}

// FixCount is how many a part would set right. A look lists only so many rows, and counts them all.
func FixCount(root string, p FixPart, last map[string]media.Run) (n int, looked bool) {
	ids, looked := FixIDs(root, p, last)
	if !looked {
		return 0, false
	}
	res := last[p.Look[0]].Result
	switch p.ID {
	case "films-twice", "episodes-twice":
		if newer(last, "dedupe", "scan") {
			return 0, true
		}
		return whole(res["duplicates"]), true
	case "films-names", "episodes-names":
		return whole(res["count"]), true
	case "music-twice", "music-loose", "albums":
		counts, _ := res["counts"].(map[string]any)
		return whole(counts[map[string]string{"music-twice": "twice", "music-loose": "loose", "albums": "albums"}[p.ID]]), true
	}
	return len(ids), true
}

func whole(v any) int {
	f, _ := v.(float64)
	return int(f)
}

// ReadFix is Fix all from what's on record: nothing is run.
func ReadFix(root string, libs []TidyLibrary) *FixAll {
	parts := FixHere(libs)
	if len(parts) == 0 {
		return nil
	}
	out := &FixAll{Found: []FixFound{}, Needs: []FixFound{}}
	for _, p := range parts {
		last := libs[slices.IndexFunc(libs, func(l TidyLibrary) bool { return l.Kind == p.Kind })].Last
		n, looked := FixCount(root, p, last)
		out.Unlooked = out.Unlooked || !looked
		if n > 0 {
			out.Found = append(out.Found, FixFound{p.ID, p.Kind, n})
			out.Count += n
		}
		if p.ID == "albums" {
			if counts, ok := last["cleanup"].Result["counts"].(map[string]any); ok && whole(counts["artists"]) > 0 {
				out.Needs = append(out.Needs, FixFound{"artists", "music", whole(counts["artists"])})
			}
		}
		if p.ID == "books" && looked {
			if held := len(anySlice(last["review"].Result["held"])); held > 0 {
				out.Needs = append(out.Needs, FixFound{"books-held", "books", held})
			}
		}
	}
	st := LoadFix(root)
	out.Now = st.Running()
	if st.Last != nil {
		run := *st.Last
		run.Parts = slices.Clone(run.Parts)
		for i := range run.Parts {
			run.Parts[i].Undo = run.Parts[i].CanUndo(libs, media.LoadRecord(root))
		}
		out.Last = &run
	}
	return out
}

// CanUndo is whether what a part did can be put back now.
func (d FixDone) CanUndo(libs []TidyLibrary, rec media.Record) bool {
	if d.Undone || d.Done == 0 {
		return false
	}
	if d.Kind == "audiobooks" {
		return d.Run != "" // put back in Audiobookshelf itself, by its run
	}
	if d.ID == "books" {
		for _, l := range libs {
			if l.Kind == "books" {
				return d.Stamp != 0 && CalibreStamp(l.Folder) == d.Stamp
			}
		}
		return false
	}
	// Put back from its own line in Recently done: that line has no Undo any more.
	for _, a := range rec.Activity {
		if a.At.Equal(d.at()) && a.Kind == d.Kind && a.Undo == "" {
			return false
		}
	}
	return d.Run != ""
}

// at is when its run started, from the run's own id (media.Execute).
func (d FixDone) at() time.Time {
	i := len(d.Run) - 1
	for i >= 0 && d.Run[i] >= '0' && d.Run[i] <= '9' {
		i--
	}
	n, _ := strconv.ParseInt(d.Run[i+1:], 10, 64)
	return time.Unix(0, n)
}

// CalibreStamp says whether Calibre's database is the one seen before; 0 when it can't be read.
func CalibreStamp(folder string) int64 {
	fi, err := os.Stat(filepath.Join(folder, "metadata.db"))
	if err != nil {
		return 0
	}
	return fi.ModTime().UnixNano() ^ fi.Size()
}

// fixArgs is Fix all's command line: a look, all of it, or its Undo, whole or one part by name. Nothing else can be asked.
func fixArgs(action string, args []string) ([]string, error) {
	cli := []string{"media", "fix"}
	switch {
	case action == "look" && len(args) == 0:
	case action == "all" && len(args) == 0:
		cli = append(cli, "--apply")
	case action == "undo" && (len(args) == 0 || len(args) == 1 && slices.ContainsFunc(FixParts, func(p FixPart) bool { return p.ID == args[0] })):
		cli = append(append(cli, "undo"), args...)
	default:
		return nil, errors.New("Library doesn't fix that")
	}
	return append(cli, "--events", "json"), nil
}

// Folders are the libraries with their folders and last runs only: what homelab media fix needs, without asking this
// computer about its tools.
func Folders(root string, env map[string]string, home string) []TidyLibrary {
	rec, hidden := media.LoadRecord(root), hiddenSections(env["TIDY_HIDDEN"])
	out := []TidyLibrary{}
	for _, kind := range media.Kinds {
		l := TidyLibrary{Kind: kind, Folder: media.Library(env, home, kind), Last: rec.Last[kind], Hidden: slices.Contains(hidden, kind)}
		_, err := os.Stat(l.Folder)
		l.Found = err == nil
		l.NoCalibre = l.Found && kind == "books" && !media.IsCalibreLibrary(l.Folder)
		out = append(out, l)
	}
	return out
}
