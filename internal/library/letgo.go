// Keep or let go: the films and shows nobody here has watched, one at a time, the biggest first. An answer is only a
// mark in data/keep-or-let-go.json: nothing moves until someone at this computer puts what was let go in the Trash
// (the movies and tv engines' letgo, which Undo puts back).

package library

import (
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

const (
	// letGoAfter is how long something has been here before it is asked about: what came this month may be for the weekend.
	letGoAfter = 30 * 24 * time.Hour
	// keptFor is how long Keep holds before it is asked about again.
	keptFor = 365 * 24 * time.Hour
	// letGoMost is how many cards a page of them has.
	letGoMost = 12
)

// TidyLetGo is what there is to go through.
type TidyLetGo struct {
	// Cards are the next ones, biggest first; Left and Size are all of them, these included.
	Cards []TidyPick `json:"cards"`
	Left  int        `json:"left"`
	Size  int64      `json:"size"`
	// Going are those marked to let go, still here.
	Going []TidyGoing `json:"going"`
	// Reading: Jellyfin is being asked now; worth asking again in a moment.
	Reading bool `json:"reading,omitempty"`
}

// TidyGoing is a film or show marked to let go.
type TidyGoing struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	Size  int64  `json:"size"`
}

type letGoMark struct {
	Go bool  `json:"go"` // false: kept
	At int64 `json:"at"`
}

func letGoPath(root string) string { return filepath.Join(root, "data", "keep-or-let-go.json") }

func parseMarks(b []byte) map[string]letGoMark {
	m := map[string]letGoMark{}
	if json.Unmarshal(b, &m) != nil || m == nil {
		return map[string]letGoMark{}
	}
	return m
}

func letGoMarks(root string) map[string]letGoMark {
	b, _ := lockedfile.Read(letGoPath(root))
	return parseMarks(b)
}

// ours is whether an item is wholly files of this library: a folder with a link or a .strm stream in it belongs to
// what streams it, and is never offered.
func ours(folder string) bool {
	whole := true
	err := filepath.WalkDir(folder, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.Type()&os.ModeSymlink != 0 || strings.EqualFold(filepath.Ext(p), ".strm") {
			whole = false
			return filepath.SkipAll
		}
		return nil
	})
	return err == nil && whole
}

// letGoItem is the library's item of this kind and id, when it is one that can be let go: a folder of its own.
func letGoItem(root, kind, id string) (TidyItem, string, bool) {
	if kind != "movies" && kind != "tv" || id == "" || strings.ContainsAny(id, `/\`) {
		return TidyItem{}, "", false
	}
	folder, err := collectionFolder(root, kind)
	if err != nil {
		return TidyItem{}, "", false
	}
	items, err := collection(folder, kind)
	if err != nil {
		return TidyItem{}, "", false
	}
	i := slices.IndexFunc(items, func(it TidyItem) bool { return it.ID == id })
	if i < 0 {
		return TidyItem{}, "", false
	}
	at := filepath.Join(folder, id)
	fi, err := os.Lstat(at)
	return items[i], at, err == nil && fi.IsDir()
}

// going are the ones marked to let go that are still here. One somebody has watched since stays.
func going(root, only string) []TidyGoing {
	out := []TidyGoing{}
	marks := letGoMarks(root)
	if len(marks) == 0 {
		return out
	}
	watched := knownWatched(root)
	for key, m := range marks {
		kind, id, _ := strings.Cut(key, "/")
		if !m.Go || only != "" && kind != only || watched[strings.ToLower(id)] {
			continue
		}
		if it, _, ok := letGoItem(root, kind, id); ok {
			out = append(out, TidyGoing{Kind: kind, ID: id, Title: it.Title, Size: it.Size})
		}
	}
	slices.SortFunc(out, func(a, b TidyGoing) int { return cmp.Or(cmp.Compare(b.Size, a.Size), strings.Compare(a.ID, b.ID)) })
	return out
}

// LetGo is the next ones to go through, and what was let go so far.
func LetGo(root string) TidyLetGo {
	out := TidyLetGo{Cards: []TidyPick{}, Going: going(root, "")}
	if base, _ := jellyfinAt(root); base == "" {
		return out
	}
	watched := knownWatched(root)
	if watched == nil {
		out.Reading = true
		return out
	}
	about, marks, now := knownAbout(root), letGoMarks(root), time.Now()
	var all []TidyPick
	for _, kind := range []string{"movies", "tv"} {
		folder, err := collectionFolder(root, kind)
		if err != nil {
			continue
		}
		items, err := collection(folder, kind)
		if err != nil {
			continue
		}
		for _, it := range items {
			by, known := watched[strings.ToLower(it.ID)]
			if by || !known || it.Size == 0 || now.Sub(time.Unix(it.Added, 0)) < letGoAfter {
				continue
			}
			if m, ok := marks[kind+"/"+it.ID]; ok && (m.Go || now.Sub(time.Unix(m.At, 0)) < keptFor) {
				continue
			}
			a := about[strings.ToLower(it.ID)]
			p := TidyPick{Kind: kind, Item: it, Minutes: a.minutes}
			if len(a.genres) > 0 {
				p.Genre = a.genres[0]
			}
			all = append(all, p)
			out.Size += it.Size
		}
	}
	slices.SortStableFunc(all, func(a, b TidyPick) int { return cmp.Compare(b.Item.Size, a.Item.Size) })
	out.Left = len(all)
	for _, p := range all {
		if len(out.Cards) == letGoMost {
			break
		}
		if _, at, ok := letGoItem(root, p.Kind, p.Item.ID); !ok || !ours(at) {
			out.Left--
			out.Size -= p.Item.Size
			continue
		}
		p.Art = coverData(itemCover(root, p.Kind, p.Item.ID, newEdge))
		out.Cards = append(out.Cards, p)
	}
	return out
}

// Decide marks one: "keep", "go", or "" to ask again. It only marks: nothing is moved.
func Decide(root, kind, id, choice string) error {
	if choice != "keep" && choice != "go" && choice != "" {
		return errors.New("keep it, or let it go?")
	}
	_, at, ok := letGoItem(root, kind, id)
	if !ok {
		return errors.New("that isn't in the library any more")
	}
	if choice == "go" && !ours(at) {
		return errors.New("that one is streamed: it takes no space here")
	}
	if err := os.MkdirAll(filepath.Dir(letGoPath(root)), 0o755); err != nil {
		return err
	}
	return lockedfile.Update(letGoPath(root), 0o600, func(old []byte) ([]byte, bool) {
		marks := parseMarks(old)
		if choice == "" {
			delete(marks, kind+"/"+id)
		} else {
			marks[kind+"/"+id] = letGoMark{Go: choice == "go", At: time.Now().Unix()}
		}
		b, err := json.Marshal(marks)
		return b, err == nil
	})
}

// letGoArgs are the names a letgo job may take: each marked to let go, and still here.
func letGoArgs(root, kind string, names []string) error {
	if len(names) == 0 {
		return errors.New("nothing to let go")
	}
	now := going(root, kind)
	for _, name := range names {
		if !slices.ContainsFunc(now, func(g TidyGoing) bool { return g.ID == name }) {
			return errors.New("that list has changed: look again")
		}
	}
	return nil
}
