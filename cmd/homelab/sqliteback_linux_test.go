package main

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// noteDB makes a real SQLite database of 200 notes, each saying note.
func noteDB(t *testing.T, path, note string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("create table notes (id integer primary key, body text)"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if _, err := db.Exec("insert into notes (body) values (?)", note+strings.Repeat(".", 200)); err != nil {
			t.Fatal(err)
		}
	}
}

func noteIn(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var body string
	var n int
	if err := db.QueryRow("select count(*), max(body) from notes").Scan(&n, &body); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return fmt.Sprintf("%d %s", n, strings.TrimRight(body, "."))
}

func gzipOf(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return b.Bytes()
}

// The scripts a rebuild runs on a SQLite database, run as they are by sh on
// real databases: which files count as damaged, that a good one isn't
// touched, and that nothing is lost whichever way putting a copy back goes.
func TestTheScriptsThatPutASQLiteCopyBack(t *testing.T) {
	bin := t.TempDir()
	clitest.InstallFake(t, bin, "sqlite3")
	dir := t.TempDir()
	run := func(stdin []byte, script string, args ...string) (string, int) {
		c := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
		c.Stdin = bytes.NewReader(stdin)
		out, err := c.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out)), c.ProcessState.ExitCode()
	}
	state := func(db string) string {
		t.Helper()
		out, code := run(nil, backup.SQLiteCheckScript, db)
		if code != 0 {
			t.Fatalf("checking %s: exit %d: %s", db, code, out)
		}
		return out
	}

	nights := filepath.Join(t.TempDir(), "night.db")
	noteDB(t, nights, "from the night")
	copyOf := gzipOf(t, nights)

	db := filepath.Join(dir, "app", "app.db")
	if got := state(db); got != "missing" {
		t.Errorf("no file: %q", got)
	}
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	noteDB(t, db, "newer")
	before := listing(t, dir)
	if got := state(db); got != "good" {
		t.Errorf("a good file: %q", got)
	}
	if listing(t, dir) != before {
		t.Error("checking a good file changed its folder")
	}
	empty := filepath.Join(dir, "empty.db")
	_ = os.WriteFile(empty, nil, 0o600)
	if got := state(empty); got != "missing" {
		t.Errorf("an empty file: %q", got)
	}
	_ = os.Remove(empty)

	// Torn: its end is gone, as a copy made while the app writes can be.
	whole, _ := os.ReadFile(db)
	torn := whole[:len(whole)/2]
	if err := os.WriteFile(db, torn, 0o640); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(db, 0o640)
	_ = os.WriteFile(db+"-wal", []byte("writes that belong to the torn file"), 0o640)
	if got := state(db); got != "damaged" {
		t.Errorf("a torn file: %q", got)
	}
	_ = os.WriteFile(filepath.Join(dir, "text.db"), []byte(strings.Repeat("not a database at all ", 100)), 0o600)
	if got := state(filepath.Join(dir, "text.db")); got != "damaged" {
		t.Errorf("a file that is no database: %q", got)
	}
	_ = os.Remove(filepath.Join(dir, "text.db"))

	// A copy that is no good leaves everything as it was.
	before = listing(t, dir)
	for name, bad := range map[string][]byte{"cut short": copyOf[:len(copyOf)/2], "of a torn database": gzipOf(t, db)} {
		if out, code := run(bad, backup.SQLitePutScript, db, "20261228-040000", "501:20"); code != 3 {
			t.Errorf("a copy %s: exit %d: %s", name, code, out)
		}
		if got := listing(t, dir); got != before {
			t.Errorf("a copy %s changed the folder", name)
		}
	}

	// A good one takes its place; the torn file and its waiting writes stay.
	if out, code := run(copyOf, backup.SQLitePutScript, db, "20261228-040000", "501:20"); code != 0 {
		t.Fatalf("a good copy: exit %d: %s", code, out)
	}
	if got := noteIn(t, db); got != "200 from the night" {
		t.Errorf("the database holds %q", got)
	}
	if data, _ := os.ReadFile(db + ".damaged-20261228-040000"); !bytes.Equal(data, torn) {
		t.Error("the damaged file was not kept")
	}
	if data, _ := os.ReadFile(db + ".damaged-20261228-040000-wal"); string(data) != "writes that belong to the torn file" {
		t.Error("the damaged file's waiting writes were not kept with it")
	}
	if _, err := os.Stat(db + "-wal"); err == nil {
		t.Error("the damaged file's waiting writes were left for the copy to read")
	}
	if info, _ := os.Stat(db); info.Mode().Perm() != 0o640 {
		t.Errorf("the mode became %v", info.Mode().Perm())
	}

	// In an empty folder, as a volume just made.
	fresh := filepath.Join(dir, "volume", "library.db")
	owner := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
	if os.Getuid() == 0 {
		owner = "501:20" // root made the volume; the app runs as the household's user
	}
	if out, code := run(copyOf, backup.SQLitePutScript, fresh, "20261228-040000", owner); code != 0 {
		t.Fatalf("an empty folder: exit %d: %s", code, out)
	}
	if got := noteIn(t, fresh); got != "200 from the night" {
		t.Errorf("the empty folder's database holds %q", got)
	}
	if out, _ := exec.Command("stat", "-c", "%u:%g", fresh).Output(); strings.TrimSpace(string(out)) != owner {
		t.Errorf("owned by %s, want %s", strings.TrimSpace(string(out)), owner)
	}
}
