package library

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// A book shows Calibre's own title and authors, not its folder's name; one Calibre's database doesn't know, or a
// library with none, has the folder's with its colons back.
func TestBooksHaveTheirOwnNames(t *testing.T) {
	root, home := collectionHome(t)
	lib := filepath.Join(home, "Books")
	long := "Timothy Zahn/Star Wars_ The Thrawn Trilogy III_ The (3)"
	touch(t, filepath.Join(lib, long, "a.epub"), time.Hour)
	touch(t, filepath.Join(lib, "Timothy Zahn/Thrawn_ Treason (4)", "b.epub"), time.Hour)
	titles := func() map[string]TidyItem {
		collections.Lock()
		collections.by = map[string]collected{}
		collections.Unlock()
		got, err := Items(root, "books", "", "", "", 0, 10)
		if err != nil || len(got.Items) != 2 {
			t.Fatalf("%+v %v", got, err)
		}
		out := map[string]TidyItem{}
		for _, it := range got.Items {
			out[it.ID] = it
		}
		return out
	}
	if got := titles(); got[long].Title != "Star Wars: The Thrawn Trilogy III: The" || got[long].Artist != "Timothy Zahn" {
		t.Errorf("with no database: %+v", got[long])
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(lib, "metadata.db")))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT, path TEXT)`,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE books_authors_link (id INTEGER PRIMARY KEY, book INTEGER, author INTEGER)`,
		`INSERT INTO books VALUES (3, 'Star Wars: The Thrawn Trilogy III: The Last Command', '` + long + `')`,
		`INSERT INTO authors VALUES (1, 'Timothy Zahn'), (2, 'Someone Else| Jr.')`,
		`INSERT INTO books_authors_link VALUES (1, 3, 1), (2, 3, 2)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	got := titles()
	if b := got[long]; b.Title != "Star Wars: The Thrawn Trilogy III: The Last Command" || b.Artist != "Timothy Zahn & Someone Else, Jr." {
		t.Errorf("Calibre's: %+v", b)
	}
	if b := got["Timothy Zahn/Thrawn_ Treason (4)"]; b.Title != "Thrawn: Treason" || b.Artist != "Timothy Zahn" {
		t.Errorf("not in the database: %+v", b)
	}
	if d, err := Item(root, "books", long); err != nil || d.Title != "Star Wars: The Thrawn Trilogy III: The Last Command" {
		t.Errorf("its page: %+v %v", d, err)
	}
	if d, err := Item(root, "books", "Timothy Zahn/Thrawn_ Treason (4)"); err != nil || d.Title != "Thrawn: Treason" {
		t.Errorf("its page: %+v %v", d, err)
	}
	// One that can't be read: the folders' names do.
	if err := os.WriteFile(filepath.Join(lib, "metadata.db"), []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := titles(); got[long].Title != "Star Wars: The Thrawn Trilogy III: The" {
		t.Errorf("a broken database: %+v", got[long])
	}
}

// A book that only gets a new cover has an empty list of changes, never null (the page couldn't show the review), and a
// note isn't a change.
func TestReviewOfOnlyACover(t *testing.T) {
	root, _ := collectionHome(t)
	dir := media.ReportsDir(root)
	covers := filepath.Join(dir, "calibre_covers", "new")
	if err := os.MkdirAll(covers, 0o755); err != nil {
		t.Fatal(err)
	}
	csv := "book_id,current_title,field,old,new,reason\n1,dune,title,dune,Dune,cleaned title\n2,Emma,(note),,,online match rejected\n"
	if err := os.WriteFile(filepath.Join(dir, "calibre_cleanup_preview.csv"), []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(covers, "7 - Thrawn.jpg"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Review(root)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(got)
	if want := `[{"id":1,"title":"dune","changes":[{"field":"title","old":"dune","new":"Dune","reason":"cleaned title"}],"cover":false,"held":false},{"id":7,"title":"Thrawn","changes":[],"cover":true,"held":false}]`; string(data) != want {
		t.Errorf("got %s", data)
	}
}
