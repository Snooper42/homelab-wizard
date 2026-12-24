package library

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/envfile"

	_ "modernc.org/sqlite" // the "sqlite" driver
)

// Send a book: a file from the phone or this computer put where Calibre-Web Automated looks for
// new ones (calibre-web-ingest). It adds the book, converts and repairs it for Kindle, and mails it
// to the person whose name the folder it came in has. Nothing is ever replaced or taken away here.

// MaxBook is the largest book taken: Amazon's own limit for Send to Kindle.
const MaxBook = 200 << 20

// onlyLibrary is the folder for a book nobody is mailed: it is no person's name. One put beside the
// people's folders instead would go to everyone who has theirs sent by itself.
const onlyLibrary = "_library"

// uploading marks a book still coming; Calibre-Web Automated leaves it alone until it is renamed.
const uploading = ".uploading"

// Reader is someone in Calibre-Web a book can go to; Ready with a Kindle address and sending on.
type Reader struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
}

// SentBook is what became of a book sent: how much has come, or where it is now.
type SentBook struct {
	// State is coming, waiting (Calibre-Web hasn't taken it yet), taken or failed.
	State string `json:"state"`
	Name  string `json:"name"`
	// File is the book's place in the folder, to ask after it with BookState.
	File string `json:"file"`
	Got  int64  `json:"got"`
	// At is when it was handed over, by this computer's clock (Unix seconds).
	At int64 `json:"at"`
}

var (
	bookMu     sync.Mutex
	bookID     = regexp.MustCompile(`^[a-z0-9]{8,40}$`)
	bookFormat = []string{".epub", ".azw3", ".mobi", ".pdf"}
)

func calibreFolders(root string) (config, ingest string, err error) {
	f, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return "", "", err
	}
	base := appdata.Resolve(root, f.Map()[appdata.Key])
	config, ingest = filepath.Join(base, "calibre-web"), filepath.Join(base, "calibre-web-ingest")
	if fi, err := os.Stat(ingest); err != nil || !fi.IsDir() {
		return "", "", errors.New("Calibre-Web isn't set up for this yet: install or update it first")
	}
	return config, ingest, nil
}

// Readers is who a book can be sent to, from Calibre-Web's own people. No address leaves this function.
func Readers(root string) ([]Reader, error) {
	config, _, err := calibreFolders(root)
	if err != nil {
		return nil, err
	}
	p := filepath.Join(config, "app.db")
	if _, err := os.Stat(p); err != nil {
		return []Reader{}, nil
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: "/" + strings.TrimLeft(filepath.ToSlash(p), "/"), RawQuery: "mode=ro&_pragma=busy_timeout(3000)"}).String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name, COALESCE(kindle_mail, '') <> '' AND COALESCE(auto_send_enabled, 0) = 1 FROM user WHERE name <> 'Guest' ORDER BY id`)
	if err != nil {
		return nil, errors.New("couldn't read Calibre-Web's people: open Calibre-Web once, then try again")
	}
	defer rows.Close()
	out := []Reader{}
	for rows.Next() {
		var r Reader
		if err := rows.Scan(&r.Name, &r.Ready); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// bookName is the file's own name made safe on any disk: no folder, no hidden or reserved name.
func bookName(name string) (string, error) {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	ext := strings.ToLower(filepath.Ext(name))
	if !slices.Contains(bookFormat, ext) {
		return "", errors.New("only EPUB, AZW3, MOBI and PDF books can be sent")
	}
	base := strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name[:len(name)-len(ext)])
	base = strings.Trim(base, " .")
	for len(base) > 150 {
		_, n := utf8.DecodeLastRuneInString(base)
		base = strings.TrimRight(base[:len(base)-n], " .")
	}
	if base == "" {
		base = "Book"
	}
	return base + ext, nil
}

// looksLike says whether a book's first bytes are its format's: a renamed file isn't handed on.
func looksLike(ext string, head []byte) bool {
	switch ext {
	case ".epub":
		return bytes.HasPrefix(head, []byte("PK\x03\x04"))
	case ".pdf":
		return bytes.Contains(head[:min(len(head), 1024)], []byte("%PDF-"))
	default: // .mobi, .azw3
		return len(head) >= 68 && string(head[60:68]) == "BOOKMOBI"
	}
}

// BookPart takes the next piece of a book: id is the sender's own for this one, to who it is for
// ("" for the library only), at where the piece starts and size the whole book's. The last piece
// hands it to Calibre-Web, whole, under a name nothing there has.
func BookPart(root, id, name, to string, at, size int64, part []byte) (SentBook, error) {
	if !bookID.MatchString(id) {
		return SentBook{}, errors.New("that book has no proper id")
	}
	safe, err := bookName(name)
	if err != nil {
		return SentBook{}, err
	}
	if size <= 0 || size > MaxBook {
		return SentBook{}, errors.New("a book can be 200 MB at most")
	}
	if at < 0 || len(part) == 0 || at+int64(len(part)) > size {
		return SentBook{}, errors.New("that piece doesn't fit the book: send it again")
	}
	if at == 0 && !looksLike(filepath.Ext(safe), part) {
		return SentBook{}, fmt.Errorf("%s isn't a %s file inside", safe, strings.ToUpper(filepath.Ext(safe)[1:]))
	}
	_, ingest, err := calibreFolders(root)
	if err != nil {
		return SentBook{}, err
	}
	folder, err := bookFolder(root, to)
	if err != nil {
		return SentBook{}, err
	}
	bookMu.Lock()
	defer bookMu.Unlock()
	in, err := os.OpenRoot(ingest) // nothing below leaves this folder, by a name or by a link
	if err != nil {
		return SentBook{}, err
	}
	defer in.Close()
	if err := in.Mkdir(folder, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return SentBook{}, err
	}
	partial := folder + "/" + id + uploading
	flags := os.O_WRONLY
	if at == 0 {
		flags |= os.O_CREATE | os.O_TRUNC // this id's own beginning, sent once more
	}
	f, err := in.OpenFile(partial, flags, 0o644)
	if errors.Is(err, fs.ErrNotExist) {
		return SentBook{}, errors.New("the start of that book is missing: send it again")
	}
	if err != nil {
		return SentBook{}, err
	}
	if fi, err := f.Stat(); err != nil || fi.Size() < at {
		f.Close()
		return SentBook{}, errors.New("a piece of that book is missing: send it again")
	}
	_, err = f.WriteAt(part, at) // a piece whose answer was lost comes again: the same bytes, the same place
	got := at + int64(len(part))
	if err == nil && got == size {
		if err = f.Truncate(size); err == nil {
			err = f.Sync()
		}
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return SentBook{}, fmt.Errorf("couldn't save the book: %w", err)
	}
	if got < size {
		return SentBook{State: "coming", Name: safe, Got: got}, nil
	}
	for n := 1; n < 1000; n++ {
		final := folder + "/" + safe
		if n > 1 {
			ext := filepath.Ext(safe)
			final = fmt.Sprintf("%s/%s (%d)%s", folder, strings.TrimSuffix(safe, ext), n, ext)
		}
		if _, err := in.Lstat(final); err == nil {
			continue
		}
		if err := in.Rename(partial, final); err != nil {
			return SentBook{}, fmt.Errorf("couldn't hand the book to Calibre-Web: %w", err)
		}
		return SentBook{State: "waiting", Name: safe, File: final, Got: size, At: time.Now().Unix()}, nil
	}
	return SentBook{}, errors.New("too many books of that name are waiting")
}

// BookPiece is BookPart for a page, whose pieces come as base64.
func BookPiece(root, id, name, to string, at, size int64, piece string) (SentBook, error) {
	part, err := base64.StdEncoding.DecodeString(piece)
	if err != nil {
		return SentBook{}, errors.New("that piece of the book didn't arrive whole: send it again")
	}
	return BookPart(root, id, name, to, at, size, part)
}

// SentWords is a book handed over, for the record of what was done.
func SentWords(b SentBook, to string) string {
	if to == "" {
		return fmt.Sprintf("Sent %s to Calibre-Web", b.Name)
	}
	return fmt.Sprintf("Sent %s to Calibre-Web, for %s", b.Name, to)
}

// bookFolder is the folder that sends a book to one person, or to nobody.
func bookFolder(root, to string) (string, error) {
	people, err := Readers(root)
	if err != nil {
		return "", err
	}
	if to == "" {
		if slices.ContainsFunc(people, func(r Reader) bool { return strings.EqualFold(r.Name, onlyLibrary) }) {
			return "", fmt.Errorf("rename the person called %s in Calibre-Web first", onlyLibrary)
		}
		return onlyLibrary, nil
	}
	for _, r := range people {
		if r.Name != to {
			continue
		}
		if !r.Ready {
			return "", fmt.Errorf("%s has no Kindle address in Calibre-Web, or sending is off there", to)
		}
		if strings.ContainsAny(to, `/\:*?"<>|`) || strings.Trim(to, " .") != to {
			return "", fmt.Errorf("%s's name in Calibre-Web can't be a folder's: change it there first", to)
		}
		return to, nil
	}
	return "", fmt.Errorf("%s isn't in Calibre-Web", to)
}

// BookState is where a book sent is now: waiting in the folder, taken by Calibre-Web, or among those
// it couldn't add, which it keeps. since is SentBook's At.
func BookState(root, file string, since int64) (SentBook, error) {
	config, ingest, err := calibreFolders(root)
	if err != nil {
		return SentBook{}, err
	}
	if !filepath.IsLocal(filepath.FromSlash(file)) || strings.Count(file, "/") != 1 {
		return SentBook{}, errors.New("no such book")
	}
	name := file[strings.Index(file, "/")+1:]
	out := SentBook{State: "taken", Name: name, File: file, At: since}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	failed, _ := os.ReadDir(filepath.Join(config, "processed_books", "failed"))
	for _, e := range failed {
		if fi, err := e.Info(); err == nil && strings.Contains(e.Name(), stem) && fi.ModTime().Unix() >= since {
			out.State = "failed" // even where it couldn't clear the folder after it gave up
			return out, nil
		}
	}
	if _, err := os.Lstat(filepath.Join(ingest, filepath.FromSlash(file))); err == nil {
		out.State = "waiting"
	}
	return out, nil
}

// calibreNumber is the number Calibre's library gives the book in this folder of it, 0 when it has none: read
// only, from its own database beside the books.
func calibreNumber(books, id string) int {
	p := filepath.Join(books, "metadata.db")
	if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
		return 0
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: "/" + strings.TrimLeft(filepath.ToSlash(p), "/"), RawQuery: "mode=ro&_pragma=busy_timeout(1000)"}).String())
	if err != nil {
		return 0
	}
	defer db.Close()
	var n int
	if db.QueryRow(`SELECT id FROM books WHERE path = ?`, filepath.ToSlash(id)).Scan(&n) != nil {
		return 0
	}
	return n
}
