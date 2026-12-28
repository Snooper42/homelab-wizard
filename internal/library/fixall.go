// Fix all: what Library can set right with one press, counted from what its checks already found, and what the last one did.

package library

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
	// Before the copies: a song with no name isn't known to be one.
	{ID: "music-names", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "names", "--apply"}, New: true},
	{ID: "music-twice", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "twice", "--apply"}},
	{ID: "music-loose", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "loose", "--apply"}},
	{ID: "albums", Kind: "music", Look: []string{"cleanup"}, Apply: []string{"cleanup", "albums", "--apply"}, New: true},
	{ID: "narrators", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "narrators", "--apply"}, New: true},
	{ID: "pictures", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "pictures", "--apply"}, New: true},
	{ID: "series", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "series", "--apply"}, New: true},
	{ID: "collections", Kind: "audiobooks", Look: []string{"shelf"}, Apply: []string{"shelf", "collections", "--apply"}, New: true},
	{ID: "books", Kind: "books", Look: []string{"review"}, Apply: []string{"apply"}, New: true},
	// Last: a film just renamed is a new one to Jellyfin, which needs a moment to see it.
	{ID: "film-series", Kind: "movies", Look: []string{"series"}, Apply: []string{"series", "--apply"}, New: true},
}

// FixAll is Fix all as the screen shows it.
type FixAll struct {
	// Found is what it would set right now, only those with something.
	Found []FixFound `json:"found"`
	Count int        `json:"count"`
	// Stuck are those it tried and couldn't set right, each with why. They aren't in Found: only what's new or was
	// never tried is.
	Stuck []FixStuck `json:"stuck,omitempty"`
	// Cut: the last one was cut off (a restart, the power), and carries on by itself or with the next press.
	Cut bool `json:"cut,omitempty"`
	// Needs waits for the person: which name an artist keeps, a book that looks misfiled.
	Needs []FixFound `json:"needs"`
	// Unlooked: a library here was never looked at.
	Unlooked bool `json:"unlooked,omitempty"`
	// Last is the last Fix all; none before the first.
	Last *FixRun `json:"last,omitempty"`
	// Tried is what Try one did since, one a part, each with its own Undo.
	Tried []FixDone `json:"tried,omitempty"`
	// Now is the part being set right (or put back) by any window or device; "" when none is.
	Now string `json:"now,omitempty"`
	// Going is how far that one is, for a window that didn't start it.
	Going *FixGoing `json:"going,omitempty"`
}

// FixGoing is a Fix all under way: what was asked (look, all, try, untry, undo), or new for what arrived, set right by itself, what was there to do when it began, and each part.
type FixGoing struct {
	Action string             `json:"action"`
	Found  []FixFound         `json:"found,omitempty"`
	Parts  map[string]FixStep `json:"parts,omitempty"`
}

// FixStep is where one part has got to: looking, looked, waiting, running, checking (that it took), done, failed.
type FixStep struct {
	State string `json:"state"`
	Done  int    `json:"done"`
	Of    int    `json:"of,omitempty"`
	Why   string `json:"why,omitempty"`
	// Doing is which of its steps it's at, for a part that counts through its things more than once.
	Doing string `json:"doing,omitempty"`
}

// FixFound is how many of one part.
type FixFound struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	N    int    `json:"n"`
}

// FixStuck is one thing Fix all couldn't set right.
type FixStuck struct {
	Part string `json:"part"`
	Kind string `json:"kind"`
	// ID is the engine's own for it; a copy's is its path.
	ID   string `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// FixRun is one Fix all.
type FixRun struct {
	At      time.Time `json:"at"`
	Stopped bool      `json:"stopped,omitempty"`
	Parts   []FixDone `json:"parts"`
}

// Add takes in what a part came to: with the same part's earlier runs, so one Undo puts them all back.
func (r *FixRun) Add(d FixDone) {
	i := slices.IndexFunc(r.Parts, func(x FixDone) bool { return x.ID == d.ID })
	if i < 0 {
		r.Parts = append(r.Parts, d)
		return
	}
	was := &r.Parts[i]
	// The books' Undo puts back only what their last apply changed.
	if d.ID == "books" && d.Done > 0 {
		*was = d
		return
	}
	was.Done += d.Done
	was.Failed, was.Why, was.Checked, was.Undone = d.Failed, d.Why, d.Checked, false
	if d.Row != nil {
		was.Row = d.Row
	}
	was.Runs = append(was.Runs, d.Runs...)
	if d.Stamp != 0 {
		was.Stamp = d.Stamp
	}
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
	// Runs are its runs not put back yet, in the trash log or Audiobookshelf's own record. Stamp is Calibre's database as Fix all left it: Undo puts the whole database
	// back, so it's offered only while nothing has been added or edited since.
	Runs  []string `json:"runs,omitempty"`
	Stamp int64    `json:"stamp,omitempty"`
	// Checked: the library was read again after, and nothing it said it had set right was still there.
	Checked bool `json:"checked,omitempty"`
	// Row is the one thing Try one changed.
	Row *FixRow `json:"row,omitempty"`
}

// FixState is data/media-fix.json.
type FixState struct {
	Last *FixRun `json:"last,omitempty"`
	// Tried is what Try one did since the last Fix all, which takes it in.
	Tried []FixDone `json:"tried,omitempty"`
	// Known are the things found the first time each part was looked at (and since): they wait for Fix all. Anything
	// else is new, and set right by itself.
	Known  map[string][]string `json:"known,omitempty"`
	Looked time.Time           `json:"looked,omitzero"`
	// Stuck are what was tried and stayed as it was; Open, from a Fix all's start to its end: still there with none
	// running, it was cut off.
	Stuck []FixStuck `json:"stuck,omitempty"`
	Open  bool       `json:"open,omitempty"`
	// Began is when what arrived was last set right by itself.
	Began time.Time `json:"began,omitzero"`
	// Now is the Fix all under way, for every other window and device to follow.
	Now *FixNow `json:"now,omitempty"`
}

// FixNow is the process at it, since when, and the part it's on.
type FixNow struct {
	PID   int       `json:"pid"`
	Start time.Time `json:"start"`
	ID    string    `json:"id"`
	FixGoing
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
	case "narrators", "pictures", "series", "collections":
		parts, _ := run.Result["rows"].(map[string]any)
		if _, asked := parts[p.ID]; !asked && p.ID == "series" {
			return nil, false // a look from before series were looked for
		}
		return list(parts[p.ID]), true
	case "films-names", "episodes-names", "film-series":
		return rows("rows"), true
	case "music-names":
		if _, asked := run.Result["names"]; !asked {
			return nil, false // a look from before songs without a name were looked for
		}
		return rows("names"), true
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
	case "films-names", "episodes-names", "film-series":
		return whole(res["count"]), true
	case "music-names", "music-twice", "music-loose", "albums":
		counts, _ := res["counts"].(map[string]any)
		return whole(counts[map[string]string{"music-names": "names", "music-twice": "twice", "music-loose": "loose", "albums": "albums"}[p.ID]]), true
	}
	return len(ids), true
}

// FixNames are what the things a part's last look found are called, by id.
func FixNames(root string, p FixPart, last map[string]media.Run) map[string]string {
	out := map[string]string{}
	res := last[p.Look[0]].Result
	parts, _ := res["rows"].(map[string]any)
	for _, rows := range []any{res["rows"], parts[p.ID], res[strings.TrimPrefix(p.ID, "music-")]} {
		for _, r := range anySlice(rows) {
			m, _ := r.(map[string]any)
			id, _ := m["id"].(string)
			for _, k := range []string{"name", "album", "artist"} {
				if name, _ := m[k].(string); id != "" && name != "" && out[id] == "" {
					out[id] = name
				}
			}
		}
	}
	if p.ID == "books" {
		books, _ := Review(root)
		for _, b := range books {
			out[strconv.Itoa(b.ID)] = b.Title
		}
	}
	return out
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
	st := LoadFix(root)
	for _, p := range parts {
		last := libs[slices.IndexFunc(libs, func(l TidyLibrary) bool { return l.Kind == p.Kind })].Last
		n, looked := FixCount(root, p, last)
		out.Unlooked = out.Unlooked || !looked
		stuck := st.StuckHere(root, p, last)
		out.Stuck = append(out.Stuck, stuck...)
		n -= len(stuck)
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
	if out.Now = st.Running(); out.Now != "" && st.Now.Action != "" {
		out.Going = &st.Now.FixGoing
	}
	out.Cut = st.Open && out.Now == ""
	rec := media.LoadRecord(root)
	for _, d := range st.Tried {
		if !d.Undone {
			d.Undo = d.CanUndo(libs, rec)
			out.Tried = append(out.Tried, d)
		}
	}
	if st.Last != nil {
		run := *st.Last
		run.Parts = slices.Clone(run.Parts)
		for i := range run.Parts {
			run.Parts[i].Undo = run.Parts[i].CanUndo(libs, rec)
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
	if d.Kind == "audiobooks" || d.ID == "film-series" {
		return len(d.Runs) > 0 // put back in the app itself, by its run
	}
	if d.ID == "books" {
		for _, l := range libs {
			if l.Kind == "books" {
				return d.Stamp != 0 && CalibreStamp(l.Folder) == d.Stamp
			}
		}
		return false
	}
	return slices.ContainsFunc(d.Runs, func(run string) bool { return !PutBack(rec, d.Kind, run) })
}

// PutBack is whether a run was put back from its own line in Recently done: that line has no Undo any more.
func PutBack(rec media.Record, kind, run string) bool {
	at := RunAt(run)
	return slices.ContainsFunc(rec.Activity, func(a media.Activity) bool { return a.At.Equal(at) && a.Kind == kind && a.Undo == "" })
}

// RunAt is when a run started, from its own id (media.Execute).
func RunAt(run string) time.Time {
	i := len(run) - 1
	for i >= 0 && run[i] >= '0' && run[i] <= '9' {
		i--
	}
	n, _ := strconv.ParseInt(run[i+1:], 10, 64)
	return time.Unix(0, n)
}

// StuckHere are a part's stuck things its last look still found: one set right since, by hand or by another way, isn't.
func (s FixState) StuckHere(root string, p FixPart, last map[string]media.Run) []FixStuck {
	ids, looked := FixIDs(root, p, last)
	n, _ := FixCount(root, p, last)
	var out []FixStuck
	for _, x := range s.Stuck {
		if x.Part != p.ID || !looked || len(out) == n {
			continue
		}
		// A scan only counts the copies: which are left, it doesn't say.
		if p.Apply[0] == "dedupe" || slices.Contains(ids, x.ID) {
			out = append(out, x)
		}
	}
	return out
}

// CalibreStamp says whether Calibre's database is the one seen before; 0 when it can't be read.
func CalibreStamp(folder string) int64 {
	fi, err := os.Stat(filepath.Join(folder, "metadata.db"))
	if err != nil {
		return 0
	}
	return fi.ModTime().UnixNano() ^ fi.Size()
}

// fixArgs is Fix all's command line: a look, all of it, one thing of a part, or an Undo, whole or one part by name.
// Nothing else can be asked: which thing is tried is homelab's own choice, never the page's.
func fixArgs(action string, args []string) ([]string, error) {
	cli := []string{"media", "fix"}
	part := len(args) == 1 && slices.ContainsFunc(FixParts, func(p FixPart) bool { return p.ID == args[0] })
	switch {
	case action == "look" && len(args) == 0:
	case (action == "try" || action == "untry") && part:
		cli = append(cli, action, args[0])
	case action == "all" && len(args) == 0:
		cli = append(cli, "--apply")
	case action == "undo" && (len(args) == 0 || part):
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
