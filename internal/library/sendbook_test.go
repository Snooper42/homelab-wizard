package library

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// bookHome is a homelab with Calibre-Web's people: Alex and Sam with a Kindle, Pat without one,
// Kim with an address but sending off. Its folder has characters a database's address must escape.
func bookHome(t *testing.T) (root, ingest string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "home lab #1 100%")
	config := filepath.Join(root, "data", "appdata", "calibre-web")
	ingest = filepath.Join(root, "data", "appdata", "calibre-web-ingest")
	for _, d := range []string{config, ingest} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", made)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE user (id INTEGER PRIMARY KEY, name TEXT, kindle_mail TEXT, auto_send_enabled INTEGER)`,
		`INSERT INTO user (name, kindle_mail, auto_send_enabled) VALUES ('Alex','alex@kindle.example',1),('Sam','sam@kindle.example',1),('Pat','',1),('Kim','kim@kindle.example',0),('Guest',NULL,0),('../up','x@kindle.example',1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(made)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "app.db"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return root, ingest
}

func epub(n int) []byte { return append([]byte("PK\x03\x04"), bytes.Repeat([]byte("b"), n)...) }

func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Who a book can go to, with no address in what is answered.
func TestReaders(t *testing.T) {
	root, _ := bookHome(t)
	got, err := Readers(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Reader{{"Alex", true}, {"Sam", true}, {"Pat", false}, {"Kim", false}, {"../up", true}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A book comes in pieces, is nowhere Calibre-Web would take it until whole, and then is in the
// chosen person's folder alone. A piece sent twice (its answer was lost) changes nothing.
func TestABookComesInPiecesToOnePerson(t *testing.T) {
	root, ingest := bookHome(t)
	book := epub(9000)
	size := int64(len(book))
	send := func(from, to int) SentBook {
		t.Helper()
		got, err := BookPart(root, "abcdef123456", "My Book.epub", "Sam", int64(from), size, book[from:to])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	send(0, 4000)
	send(4000, 8000)
	if got := send(4000, 8000); got.State != "coming" || got.Got != 8000 {
		t.Fatalf("again: %+v", got)
	}
	if f := files(t, ingest); len(f) != 1 || !strings.HasSuffix(f[0], ".uploading") {
		t.Fatalf("while coming: %v", f)
	}
	got := send(8000, len(book))
	if got.State != "waiting" || got.File != "Sam/My Book.epub" {
		t.Fatalf("whole: %+v", got)
	}
	if f := files(t, ingest); len(f) != 1 || f[0] != "Sam/My Book.epub" {
		t.Fatalf("handed over: %v", f)
	}
	data, _ := os.ReadFile(filepath.Join(ingest, "Sam", "My Book.epub"))
	if !bytes.Equal(data, book) {
		t.Error("the book changed on the way")
	}
}

// A second book of the same name goes beside the first, never over it.
func TestABookNeverReplacesOneWaiting(t *testing.T) {
	root, ingest := bookHome(t)
	first, second := epub(10), epub(20)
	for i, b := range [][]byte{first, second} {
		if _, err := BookPart(root, "aaaaaaaa"+string(rune('0'+i)), "Same.epub", "", 0, int64(len(b)), b); err != nil {
			t.Fatal(err)
		}
	}
	if f := strings.Join(files(t, ingest), "|"); f != "_library/Same (2).epub|_library/Same.epub" {
		t.Fatalf("got %s", f)
	}
	if data, _ := os.ReadFile(filepath.Join(ingest, "_library", "Same.epub")); !bytes.Equal(data, first) {
		t.Error("the first was replaced")
	}
}

// What is refused leaves nothing behind, in the folder or outside it.
func TestABookRefused(t *testing.T) {
	good := epub(10)
	for what, c := range map[string]struct {
		id, name, to string
		at, size     int64
		part         []byte
	}{
		"another kind of file":       {"aaaaaaaa", "run.sh", "", 0, 14, good},
		"no kind at all":             {"aaaaaaaa", "epub", "", 0, 14, good},
		"a renamed file":             {"aaaaaaaa", "a.epub", "", 0, 5, []byte("#!/bi")},
		"a renamed mobi":             {"aaaaaaaa", "a.mobi", "", 0, 14, good},
		"too large":                  {"aaaaaaaa", "a.epub", "", 0, MaxBook + 1, good},
		"more than it said":          {"aaaaaaaa", "a.epub", "", 0, 5, good},
		"before the start":           {"aaaaaaaa", "a.epub", "", -1, 14, good},
		"nothing in it":              {"aaaaaaaa", "a.epub", "", 0, 14, nil},
		"an id that is a path":       {"../../aaaa", "a.epub", "", 0, 14, good},
		"no start":                   {"aaaaaaaa", "a.epub", "", 100, 200, good},
		"someone not there":          {"aaaaaaaa", "a.epub", "Nobody", 0, 14, good},
		"a person with no Kindle":    {"aaaaaaaa", "a.epub", "Pat", 0, 14, good},
		"a person with sending off":  {"aaaaaaaa", "a.epub", "Kim", 0, 14, good},
		"a person named like a path": {"aaaaaaaa", "a.epub", "../up", 0, 14, good},
	} {
		root, ingest := bookHome(t)
		if got, err := BookPart(root, c.id, c.name, c.to, c.at, c.size, c.part); err == nil {
			t.Errorf("%s: taken as %+v", what, got)
		}
		if f := files(t, ingest); len(f) != 0 {
			t.Errorf("%s: left %v", what, f)
		}
	}
}

// A name can't lead out of the folder, hide the file or break a disk.
func TestBookNames(t *testing.T) {
	for in, want := range map[string]string{
		"../../.env.epub":                  "env.epub",
		`C:\Users\me\Dune.EPUB`:            "Dune.epub",
		"a:b?c*.pdf":                       "a_b_c_.pdf",
		"line\nbreak.mobi":                 "line_break.mobi",
		"  .epub":                          "Book.epub",
		"Émile Zola – Germinal.azw3":       "Émile Zola – Germinal.azw3",
		strings.Repeat("é", 200) + ".epub": strings.Repeat("é", 75) + ".epub",
	} {
		if got, err := bookName(in); err != nil || got != want {
			t.Errorf("%q: %q (%v), want %q", in, got, err, want)
		}
	}
}

// A folder that is a link out of the ingest folder isn't followed.
func TestABookNeverFollowsALink(t *testing.T) {
	root, ingest := bookHome(t)
	out := t.TempDir()
	if err := os.Symlink(out, filepath.Join(ingest, "Alex")); err != nil {
		t.Skip("no links here:", err)
	}
	b := epub(10)
	if _, err := BookPart(root, "aaaaaaaa", "a.epub", "Alex", 0, int64(len(b)), b); err == nil {
		t.Error("followed the link")
	}
	if f := files(t, out); len(f) != 0 {
		t.Errorf("wrote outside: %v", f)
	}
}

// Where a book sent is: waiting while it is in the folder, then taken, or failed when Calibre-Web
// kept it among those; an older failure of the same name isn't this one's.
func TestBookState(t *testing.T) {
	root, ingest := bookHome(t)
	b := epub(10)
	sent, err := BookPart(root, "aaaaaaaa", "Dune.epub", "Alex", 0, int64(len(b)), b)
	if err != nil {
		t.Fatal(err)
	}
	at := sent.At
	is := func(want string) {
		t.Helper()
		if got, err := BookState(root, sent.File, at); err != nil || got.State != want {
			t.Errorf("%+v (%v), want %s", got, err, want)
		}
	}
	is("waiting")
	failed := filepath.Join(root, "data", "appdata", "calibre-web", "processed_books", "failed", "Dune.epub")
	touch(t, failed, 0)
	is("failed") // though the book is still in the folder: Calibre-Web gave up and couldn't clear it
	touch(t, failed, 24*time.Hour)
	if err := os.Remove(filepath.Join(ingest, "Alex", "Dune.epub")); err != nil { // Calibre-Web takes it
		t.Fatal(err)
	}
	is("taken")
	touch(t, failed, 0)
	is("failed")
	for _, bad := range []string{"../../.env", "/etc/passwd", "a", "a/b/c"} {
		if _, err := BookState(root, bad, at); err == nil {
			t.Errorf("%s was looked for", bad)
		}
	}
}

// Without Calibre-Web Automated's folder nothing is taken, and it says why.
func TestNoCalibreWebNoBook(t *testing.T) {
	root, ingest := bookHome(t)
	if err := os.Remove(ingest); err != nil {
		t.Fatal(err)
	}
	b := epub(10)
	if _, err := BookPart(root, "aaaaaaaa", "a.epub", "", 0, int64(len(b)), b); err == nil || !strings.Contains(err.Error(), "Calibre-Web") {
		t.Errorf("got %v", err)
	}
}

// A book in Calibre's library is found by its folder, whatever is in its name; one that isn't has no number.
func TestCalibreNumber(t *testing.T) {
	books := t.TempDir()
	if n := calibreNumber(books, "A/B (1)"); n != 0 {
		t.Fatal("a number without a library:", n)
	}
	db, err := sql.Open("sqlite", filepath.Join(books, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE books (id INTEGER PRIMARY KEY, path TEXT)`, `INSERT INTO books VALUES (7,'Frank Herbert/Dune (7)'),(9,'X/It''s % here (9)')`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{"Frank Herbert/Dune (7)": 7, "X/It's % here (9)": 9, "Frank Herbert/Dune (8)": 0, "": 0} {
		if n := calibreNumber(books, id); n != want {
			t.Fatalf("%q: %d, want %d", id, n, want)
		}
	}
}
