package library

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// The books the review left alone change nothing, so its list of changes hasn't them: they were counted and never named.
func TestHeldBooksAreNamedWithWhy(t *testing.T) {
	root, home := collectionHome(t)
	lib, covers := filepath.Join(home, "Books"), filepath.Join(media.ReportsDir(root), "calibre_covers")
	for _, d := range []string{lib, covers} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(lib, "metadata.db")))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT, path TEXT)`,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE books_authors_link (id INTEGER PRIMARY KEY, book INTEGER, author INTEGER)`,
		`INSERT INTO books VALUES (3, 'Salt (Part 1)', 'Ann Harbor/Salt (Part 1) (3)'), (4, 'high Water', 'Bo Quill/high Water (4)'), (5, 'Left Out', 'Bo Quill/Left Out (5)')`,
		`INSERT INTO authors VALUES (1, 'Ann Harbor'), (2, 'Bo Quill')`,
		`INSERT INTO books_authors_link VALUES (1, 3, 1), (2, 4, 2), (3, 5, 2)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	rec := media.LoadRecord(root)
	rec.Note("books", media.Run{Action: "review", OK: true, Result: map[string]any{"held": []any{3.0, 4.0, 99.0}}}) // 99 was deleted since
	if err := rec.Save(root); err != nil {
		t.Fatal(err)
	}
	why := func(s ...string) []TidyChange {
		out := []TidyChange{}
		for _, w := range s {
			out = append(out, TidyChange{Field: "why", New: w})
		}
		return out
	}
	// With what it noted unreadable, they are named all the same.
	if got, want := FixRows(root, "books-held"), []FixRow{{"4", "high Water", "Bo Quill", why()}, {"3", "Salt (Part 1)", "Ann Harbor", why()}}; !reflect.DeepEqual(got, want) {
		t.Errorf("with no reasons: %+v", got)
	}
	// Each reason as books_review.py writes it; a double or a number used twice holds none back.
	checks := `{"checks":{"3":["2 books share this exact title and author: duplicates, or some are a different book","the book file itself says \"Low \"Tide\"\" by Cy Marsh","Tales #2 is also used by: \"Ebb\""],
		"4":["the title and author look swapped or wrong","the description is about Ann Harbor (\"Salt\"), not Bo Quill","something new"],"5":["3 books share this exact title and author"]}}`
	if err := os.WriteFile(filepath.Join(covers, "review.json"), []byte(checks), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []FixRow{{"4", "high Water", "Bo Quill", why("Title and author look swapped", "Its description is about Ann Harbor", "Something new")},
		{"3", "Salt (Part 1)", "Ann Harbor", why(`Its file says “Low "Tide"” by Cy Marsh`)}}
	if got := FixRows(root, "books-held"); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := FixRows(root, "books"); len(got) != 0 {
		t.Errorf("as ones that would change: %+v", got)
	}
}
