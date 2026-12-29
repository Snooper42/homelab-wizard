package calibre

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func base(t *testing.T) (root, config, books string) {
	t.Helper()
	root, media := t.TempDir(), t.TempDir()
	config, books = filepath.Join(root, "data", "appdata", Service), filepath.Join(media, "Books")
	for _, d := range []string{config, books} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, ".env"), "MEDIA_ROOT="+media+"\n")
	return root, config, books
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, path string, lines ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, l := range lines {
		if _, err := db.Exec(l); err != nil {
			t.Fatal(err)
		}
	}
}

func value(t *testing.T, path, query string) string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var s string
	if err := db.QueryRow(query).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Calibre-Web to Calibre-Web Automated: both databases are kept, checked,
// before its first start, and the copy stays as it was from then on.
func TestBothDatabasesAreKeptBeforeItsFirstStart(t *testing.T) {
	root, config, books := base(t)
	env, dir := filepath.Join(root, ".env"), filepath.Join(root, "recovery-staging", KeptFolder)
	app, lib := filepath.Join(config, "app.db"), filepath.Join(books, "metadata.db")
	run(t, app, "CREATE TABLE settings (config_calibre_dir TEXT)", "INSERT INTO settings VALUES ('/books')")
	run(t, lib, "CREATE TABLE books (title TEXT)", "INSERT INTO books VALUES ('Dune')")
	write(t, filepath.Join(config, ".key"), "k")

	if err := KeepBefore(root, env); err != nil {
		t.Fatal(err)
	}
	if v := value(t, filepath.Join(dir, "app.db"), "SELECT config_calibre_dir FROM settings"); v != "/books" {
		t.Errorf("app.db's copy: %q", v)
	}
	if v := value(t, filepath.Join(dir, "metadata.db"), "SELECT title FROM books"); v != "Dune" {
		t.Errorf("metadata.db's copy: %q", v)
	}
	if !isFile(filepath.Join(dir, ".key")) {
		t.Error("the key its mail password opens with is not kept")
	}
	if st, err := os.Stat(dir); err != nil {
		t.Error(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 { // Windows has no such bits
		t.Errorf("the copy is open to others: %v", st.Mode())
	}

	// It has run: what it changed is never copied over what was before.
	run(t, app, "UPDATE settings SET config_calibre_dir = '/calibre-library'")
	write(t, filepath.Join(config, "cwa.db"), "")
	if err := KeepBefore(root, env); err != nil {
		t.Fatal(err)
	}
	if v := value(t, filepath.Join(dir, "app.db"), "SELECT config_calibre_dir FROM settings"); v != "/books" {
		t.Errorf("the copy from before was replaced: %q", v)
	}
}

func TestADamagedDatabaseStopsTheStartAndKeepsTheEarlierCopy(t *testing.T) {
	root, config, books := base(t)
	env, dir := filepath.Join(root, ".env"), filepath.Join(root, "recovery-staging", KeptFolder)
	run(t, filepath.Join(config, "app.db"), "CREATE TABLE settings (x TEXT)")
	run(t, filepath.Join(books, "metadata.db"), "CREATE TABLE books (title TEXT)", "INSERT INTO books VALUES ('Dune')")
	if err := KeepBefore(root, env); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(books, "metadata.db"), strings.Repeat("not a database ", 100))
	if err := KeepBefore(root, env); err == nil || !strings.Contains(err.Error(), "metadata.db") {
		t.Fatalf("a damaged library must stop the start: %v", err)
	}
	if v := value(t, filepath.Join(dir, "metadata.db"), "SELECT title FROM books"); v != "Dune" {
		t.Errorf("the good copy went: %q", v)
	}
	if _, err := os.Stat(dir + ".new"); !os.IsNotExist(err) {
		t.Errorf("a half-made copy is left: %v", err)
	}
}

func TestNothingToKeepOnANewInstall(t *testing.T) {
	root, _, _ := base(t)
	if err := KeepBefore(root, filepath.Join(root, ".env")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging")); !os.IsNotExist(err) {
		t.Error("a copy was made of nothing")
	}
}

func TestStarts(t *testing.T) {
	for _, c := range []struct {
		project, args string
		want          bool
	}{
		{"homelab_media", "up --detach calibre-web", true},
		{"homelab_media", "up --detach --no-deps --force-recreate komga calibre-web", true},
		{"homelab_media", "up --detach", true},
		{"homelab_media", "up --detach komga", false},
		{"homelab_media", "stop calibre-web", false},
		{"homelab_documents", "up --detach", false},
	} {
		if got := Starts(c.project, strings.Fields(c.args)); got != c.want {
			t.Errorf("%s %s: %v", c.project, c.args, got)
		}
	}
}

// A token made by Python's cryptography (Fernet), which the app uses.
func TestThePasswordIsSealedAsTheAppDoes(t *testing.T) {
	key, _ := base64.URLEncoding.DecodeString("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
	const token = "gAAAAABlU_EAAAAAAAAAAAAAAAAAAAAAAFccjUjU9maMOygYRJa7I2LCRzOYONd_Gsa72heUjb9RVxrFARsFdy78w7FiGUvU-g=="
	if got, err := unseal(key, []byte(token)); err != nil || string(got) != "app password" {
		t.Fatalf("unseal: %q %v", got, err)
	}
	for _, plain := range []string{"", "short", "exactly 16 bytes", strings.Repeat("long ", 20)} {
		sealed, err := seal(key, []byte(plain), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if got, err := unseal(key, sealed); err != nil || string(got) != plain {
			t.Errorf("%q came back as %q (%v)", plain, got, err)
		}
		if _, err := unseal(bytes.Repeat([]byte{1}, 32), sealed); err == nil {
			t.Error("another key opened it")
		}
	}
}

func TestMailFrom(t *testing.T) {
	full := map[string]string{"KINDLE_SMTP_HOST": "smtp.example.test", "KINDLE_SMTP_USER": "books@example.test", "KINDLE_SMTP_PASSWORD": "pw"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range full {
			m[a] = b
		}
		m[k] = v
		return m
	}
	if m, set, err := MailFrom(full); err != nil || !set || m.Port != 587 || m.From != "books@example.test" || m.encryption() != 1 {
		t.Errorf("%+v %v %v", m, set, err)
	}
	if m, _, err := MailFrom(with("KINDLE_SMTP_PORT", "465")); err != nil || m.encryption() != 2 {
		t.Errorf("465: %+v %v", m, err)
	}
	if _, set, err := MailFrom(map[string]string{"KINDLE_SMTP_PORT": "587"}); set || err != nil {
		t.Errorf("the example's port alone is not an account: %v %v", set, err)
	}
	for _, bad := range []map[string]string{with("KINDLE_SMTP_PASSWORD", ""), with("KINDLE_SMTP_PORT", "smtp"), with("KINDLE_SMTP_HOST", "smtp.example.test:465"), with("KINDLE_SMTP_USER", "books")} {
		if _, set, err := MailFrom(bad); !set || err == nil || strings.Contains(err.Error(), "pw") {
			t.Errorf("%v: %v %v", bad, set, err)
		}
	}
}

func TestSetMail(t *testing.T) {
	dir := t.TempDir()
	m := Mail{Host: "smtp.example.test", Port: 587, User: "books@example.test", From: "books@example.test", Password: "app password"}
	if _, err := HasMail(dir, m); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("never run: %v", err)
	}
	write(t, filepath.Join(dir, ".key"), "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
	path := filepath.Join(dir, "app.db")
	run(t, path, "CREATE TABLE settings (mail_server TEXT, mail_port INTEGER, mail_use_ssl SMALLINT, mail_login TEXT, mail_from TEXT, mail_server_type SMALLINT, mail_password_e TEXT, mail_password TEXT)")
	if err := SetMail(dir, m); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("no settings yet: %v", err)
	}
	run(t, path, "INSERT INTO settings (mail_server, mail_port) VALUES ('mail.example.org', 25)")
	if has, err := HasMail(dir, m); err != nil || has {
		t.Fatalf("before: %v %v", has, err)
	}
	if err := SetMail(dir, m); err != nil {
		t.Fatal(err)
	}
	if has, err := HasMail(dir, m); err != nil || !has {
		t.Fatalf("after: %v %v", has, err)
	}
	if data, _ := os.ReadFile(path); bytes.Contains(data, []byte(m.Password)) {
		t.Error("the password is in its database unsealed")
	}
	m.Password = "a new one"
	if has, err := HasMail(dir, m); err != nil || has {
		t.Errorf("a changed password must be given again: %v %v", has, err)
	}
}

// Its settings are changed in its own folder only: an app.db or .key that is
// a link to a file elsewhere is left alone.
func TestSetMailStaysInItsFolder(t *testing.T) {
	m := Mail{Host: "smtp.example.test", Port: 587, User: "books@example.test", From: "books@example.test", Password: "app password"}
	for _, linked := range []string{"app.db", ".key"} {
		dir, outside := t.TempDir(), t.TempDir()
		at := func(name string) string {
			if name == linked {
				return filepath.Join(outside, name)
			}
			return filepath.Join(dir, name)
		}
		write(t, at(".key"), "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
		run(t, at("app.db"), "CREATE TABLE settings (mail_server TEXT, mail_port INTEGER, mail_use_ssl SMALLINT, mail_login TEXT, mail_from TEXT, mail_server_type SMALLINT, mail_password_e TEXT, mail_password TEXT)")
		run(t, at("app.db"), "INSERT INTO settings (mail_server, mail_port) VALUES ('mail.example.org', 25)")
		if err := os.Symlink(at(linked), filepath.Join(dir, linked)); err != nil {
			t.Skipf("no links here: %v", err)
		}
		before, err := os.ReadFile(at("app.db"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := HasMail(dir, m); err == nil {
			t.Errorf("%s: read through a link", linked)
		}
		if err := SetMail(dir, m); err == nil {
			t.Errorf("%s: set through a link", linked)
		}
		if after, _ := os.ReadFile(at("app.db")); !bytes.Equal(before, after) {
			t.Errorf("%s: the database changed", linked)
		}
	}
}

// The copies are of files in the app's and the library's own folders: one that
// is a link to a file elsewhere is not copied, and the app isn't started.
func TestKeepBeforeStaysInItsFolders(t *testing.T) {
	was := pause
	pause = 0
	t.Cleanup(func() { pause = was })
	for _, linked := range []string{"app.db", "app.db-wal", ".key", "metadata.db"} {
		root, media, outside := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "theirs")
		config, books := filepath.Join(root, "data", "appdata", Service), filepath.Join(media, "Books")
		for _, d := range []string{config, books} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		env := filepath.Join(root, ".env")
		write(t, env, "MEDIA_ROOT="+media+"\n")
		at := map[string]string{"app.db": filepath.Join(config, "app.db"), "app.db-wal": filepath.Join(config, "app.db-wal"), ".key": filepath.Join(config, ".key"), "metadata.db": filepath.Join(books, "metadata.db")}
		run(t, at["app.db"], "CREATE TABLE user (name TEXT)")
		run(t, at["metadata.db"], "CREATE TABLE books (title TEXT)")
		write(t, at[".key"], "its key")
		if err := os.Rename(at[linked], outside); err != nil {
			write(t, outside, "theirs") // no journal of its own
		}
		if err := os.Symlink(outside, at[linked]); err != nil {
			t.Skipf("no links here: %v", err)
		}
		err := KeepBefore(root, env)
		if err == nil || !strings.Contains(err.Error(), linked) {
			t.Errorf("%s: %v", linked, err)
		}
		if _, err := os.Stat(filepath.Join(root, "recovery-staging", KeptFolder)); !os.IsNotExist(err) {
			t.Errorf("%s: a copy was kept (%v)", linked, err)
		}
	}
}
