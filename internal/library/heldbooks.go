package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// heldRows are the books the last review left alone, each with why. Nothing would change in one, so the review's own
// list hasn't them: "and 8 more" stood alone, with no book named (the owner, Dec 29). What it noted of each is beside
// the covers, and the names are Calibre's.
func heldRows(root string) []FixRow {
	out := []FixRow{}
	var noted struct {
		Checks map[string][]string `json:"checks"`
	}
	if data, err := os.ReadFile(filepath.Join(media.ReportsDir(root), "calibre_covers", "review.json")); err == nil {
		_ = json.Unmarshal(data, &noted) // unread, the books are named with no why
	}
	names := map[string]ownName{}
	if folder, err := collectionFolder(root, "books"); err == nil {
		for path, n := range calibreNames(folder) {
			names[strings.TrimSuffix(path[strings.LastIndex(path, "(")+1:], ")")] = n // "Author/Title (12)"
		}
	}
	for _, v := range anySlice(media.LoadRecord(root).Last["books"]["review"].Result["held"]) {
		id := strconv.Itoa(whole(v))
		n, here := names[id]
		if !here {
			continue // gone from Calibre since, or Calibre's list can't be read
		}
		r := FixRow{ID: id, Name: n.title, Sub: n.authors, Changes: []TidyChange{}}
		for _, why := range noted.Checks[id] {
			if w := heldWhy(why); w != "" {
				r.Changes = append(r.Changes, TidyChange{Field: "why", New: w})
			}
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b FixRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out[:min(len(out), fixRowsMax)]
}

var (
	heldFile  = regexp.MustCompile(`^the book file itself says "(.*)" by (.+)$`)
	heldAbout = regexp.MustCompile(`^the description is about (.+?) \("`)
)

// heldWhy is one of the engine's reasons (books_review.py) in a few words; "" for its plain notes, a double or a series
// number used twice, which don't hold a book back.
func heldWhy(s string) string {
	switch {
	case s == "" || s[0] >= '0' && s[0] <= '9' || strings.Contains(s, "is also used by"):
		return ""
	case s == "the title and author look swapped or wrong":
		return "Title and author look swapped"
	}
	if m := heldFile.FindStringSubmatch(s); m != nil {
		return "Its file says “" + m[1] + "” by " + m[2]
	}
	if m := heldAbout.FindStringSubmatch(s); m != nil {
		return "Its description is about " + m[1]
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
