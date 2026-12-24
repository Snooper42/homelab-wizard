package library

// Books by their own names. Calibre's folders can't hold every title: a
// colon is an underscore there (Thrawn_ Alliances), and a long one is cut
// short. Its database has them whole.

import (
	"database/sql"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // the "sqlite" driver

	"github.com/Snooper42/homelab-wizard/internal/media"
)

type ownName struct{ title, authors string }

// calibreNames is each book's title and authors by its folder
// ("Author/Title (id)"), read from Calibre's database, which is only read;
// nil when it can't be, and the folders' names do.
func calibreNames(folder string) map[string]ownName {
	if !media.IsCalibreLibrary(folder) {
		return nil
	}
	db, err := sql.Open("sqlite", "file:"+uriPath(filepath.Join(folder, "metadata.db"))+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query(`SELECT b.path, b.title, COALESCE(a.name, '') FROM books b
		LEFT JOIN books_authors_link l ON l.book = b.id LEFT JOIN authors a ON a.id = l.author ORDER BY b.id, l.id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]ownName{}
	for rows.Next() {
		var path, title, author string
		if rows.Scan(&path, &title, &author) != nil {
			return nil
		}
		n, more := out[path]
		author = strings.ReplaceAll(author, "|", ",") // Calibre's own way to keep a comma
		if more && author != "" {
			author = n.authors + " & " + author
		}
		out[path] = ownName{withColons(title), author}
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

// uriPath is a path as a file: address has it.
func uriPath(p string) string {
	return strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(p))
}

// withColons is a title with the colons a file system couldn't keep: an
// underscore right after a word, with a space after it. A word set between
// two (_this_) stays.
func withColons(t string) string {
	words := strings.Split(t, " ")
	for i, w := range words[:len(words)-1] {
		if len(w) > 1 && strings.HasSuffix(w, "_") && !strings.HasPrefix(w, "_") && !strings.HasSuffix(w, "__") {
			words[i] = w[:len(w)-1] + ":"
		}
	}
	return strings.Join(words, " ")
}
