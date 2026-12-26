// The books' review: what each book would change, and its covers.

package library

import (
	"encoding/base64"
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// TidyBook is one book in the books review: what would change, and its covers.
type TidyBook struct {
	ID      int          `json:"id"`
	Title   string       `json:"title"`
	Changes []TidyChange `json:"changes"`
	// Cover: a new cover is proposed (TidyCover shows both).
	Cover bool `json:"cover"`
	// Held: the review left it alone (it looks misfiled).
	Held bool `json:"held"`
}

// TidyChange is one field of a book: before and after, and why.
type TidyChange struct {
	Field  string `json:"field"`
	Old    string `json:"old"`
	New    string `json:"new"`
	Reason string `json:"reason,omitempty"`
}

// Review is the last books review, read from its reports: each book
// that would change, for the screen's own review (before and after, and a
// Leave alone switch for each).
func Review(root string) ([]TidyBook, error) {
	dir := media.ReportsDir(root)
	f, err := os.Open(filepath.Join(dir, "calibre_cleanup_preview.csv"))
	if err != nil {
		return []TidyBook{}, nil
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	byID := map[int]*TidyBook{}
	for i, r := range rows {
		if i == 0 || len(r) < 6 || r[2] == "(note)" { // a note changes nothing
			continue
		}
		id, err := strconv.Atoi(r[0])
		if err != nil {
			continue
		}
		b := byID[id]
		if b == nil {
			b = &TidyBook{ID: id, Title: r[1], Changes: []TidyChange{}}
			byID[id] = b
		}
		b.Changes = append(b.Changes, TidyChange{Field: r[2], Old: r[3], New: r[4], Reason: r[5]})
	}
	newCovers, _ := filepath.Glob(filepath.Join(dir, "calibre_covers", "new", "*.jpg"))
	for _, p := range newCovers {
		id, err := strconv.Atoi(strings.SplitN(filepath.Base(p), " - ", 2)[0])
		if err != nil {
			continue
		}
		b := byID[id]
		if b == nil {
			title := strings.TrimSuffix(strings.SplitN(filepath.Base(p), " - ", 2)[len(strings.SplitN(filepath.Base(p), " - ", 2))-1], ".jpg")
			b = &TidyBook{ID: id, Title: title, Changes: []TidyChange{}}
			byID[id] = b
		}
		b.Cover = true
	}
	held := map[int]bool{}
	if r, ok := media.LoadRecord(root).Last["books"]["review"]; ok {
		for _, v := range anySlice(r.Result["held"]) {
			if n, ok := v.(float64); ok {
				held[int(n)] = true
			}
		}
	}
	out := []TidyBook{}
	for _, b := range byID {
		b.Held = held[b.ID]
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out, nil
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// Cover is a book's cover from the review as a data: URL: which is
// "current" (as it is) or "new" (the one proposed); "" when there is none.
func Cover(root string, id int, which string) string {
	if !slices.Contains([]string{"current", "new"}, which) {
		return ""
	}
	hits, _ := filepath.Glob(filepath.Join(media.ReportsDir(root), "calibre_covers", which, strconv.Itoa(id)+" - *.jpg"))
	if len(hits) == 0 {
		return ""
	}
	data, err := os.ReadFile(hits[0])
	if err != nil || len(data) > 4<<20 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
}
