package library

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// FixRow is one thing Fix all would set right, in words: what it is, and what changes.
type FixRow struct {
	// ID is the engine's own for it (an extra copy's: the copy that is kept), what Try one is told.
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
	// Sub is whose or where it is.
	Sub     string       `json:"sub,omitempty"`
	Changes []TidyChange `json:"changes"`
}

// fixRowsMax is how many are sent: a list for a person to look over, not all of a large library.
const fixRowsMax = 400

// FixRows are what a part of Fix all would change, from what its last look found ("books-held": the books left alone).
// Nothing is run or read again.
func FixRows(root, id string) []FixRow {
	out := []FixRow{}
	if id == "books-held" {
		return heldRows(root)
	}
	if id == "books" {
		books, _ := Review(root)
		for _, b := range books {
			if b.Held {
				continue
			}
			r := FixRow{ID: strconv.Itoa(b.ID), Name: b.Title, Changes: slices.Clone(b.Changes)}
			if b.Cover {
				r.Changes = append(r.Changes, TidyChange{Field: "cover", New: "A sharper cover"})
			}
			out = append(out, r)
		}
		return out[:min(len(out), fixRowsMax)]
	}
	i := slices.IndexFunc(FixParts, func(p FixPart) bool { return p.ID == id })
	if i < 0 {
		return out
	}
	p := FixParts[i]
	res := media.LoadRecord(root).Last[p.Kind][p.Look[0]].Result
	rows := res["rows"]
	switch id {
	case "films-twice", "episodes-twice":
		rows = res["duplicate_list"]
	case "music-names", "music-twice", "music-loose":
		rows = res[id[len("music-"):]]
	case "albums":
		rows = res["albums"]
	case "narrators", "pictures", "series", "collections":
		parts, _ := res["rows"].(map[string]any)
		rows = parts[id]
	}
	for _, v := range anySlice(rows) {
		m, _ := v.(map[string]any)
		of, _ := m["id"].(string)
		if keep, _ := m["keep"].(string); strings.HasSuffix(id, "-twice") && of == "" {
			of = keep
		}
		for _, r := range fixRow(id, m) {
			r.ID = of
			out = append(out, r)
		}
	}
	return out[:min(len(out), fixRowsMax)]
}

const toTrash = "To the Trash"

func fixRow(id string, m map[string]any) []FixRow {
	word := func(k string) string { s, _ := m[k].(string); return s }
	one := func(name, sub, old, now string) []FixRow {
		r := FixRow{Name: name, Sub: sub, Changes: []TidyChange{}}
		if old != "" || now != "" {
			r.Changes = append(r.Changes, TidyChange{Old: old, New: now})
		}
		return []FixRow{r}
	}
	switch id {
	case "films-twice", "episodes-twice":
		var out []FixRow
		for _, x := range anySlice(m["extra"]) {
			p, _ := x.(string)
			out = append(out, FixRow{Name: filepath.Base(p), Changes: []TidyChange{{New: toTrash}, {Field: "kept", New: filepath.Base(word("keep"))}}})
		}
		return out
	case "films-names", "episodes-names":
		return one(word("to"), word("at"), word("name"), word("to"))
	case "music-names":
		return one(word("name"), word("artist"), word("was"), join(word("name"), word("artist"), word("album")))
	case "music-twice":
		sub := word("artist")
		if n := whole(m["songs"]); n > 1 {
			sub = join(sub, strconv.Itoa(n)+" songs")
		}
		return []FixRow{{Name: word("name"), Sub: sub, Changes: []TidyChange{{Old: word("drop"), New: toTrash}, {Field: "kept", New: word("keep")}}}}
	case "music-loose":
		if word("kind") == "song" {
			return one(word("name"), "", "", word("sub"))
		}
		return one(word("name"), word("sub"), "", toTrash)
	case "albums":
		return one(word("to"), word("artist"), word("name"), word("to"))
	case "series":
		return []FixRow{{Name: word("name"), Sub: word("author"), Changes: []TidyChange{{Field: "series", Old: word("was"), New: word("to")}}}}
	case "narrators":
		return one(word("name"), "", word("id"), word("name"))
	}
	return one(word("name"), "", "", "")
}

// FixFirst is the one thing of a part that Try one changes: the first of its list that wasn't tried and left before.
func FixFirst(root string, p FixPart, stuck []FixStuck) (FixRow, bool) {
	rows := FixRows(root, p.ID)
	i := slices.IndexFunc(rows, func(r FixRow) bool {
		return r.ID != "" && !slices.ContainsFunc(stuck, func(k FixStuck) bool { return k.Part == p.ID && k.ID == r.ID })
	})
	if i < 0 {
		return FixRow{}, false
	}
	return rows[i], true
}

// FixHas is whether a part's last look still lists a thing.
func FixHas(root string, p FixPart, id string) bool {
	return slices.ContainsFunc(FixRows(root, p.ID), func(r FixRow) bool { return r.ID == id })
}
