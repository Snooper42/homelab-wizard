package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type fakeExec struct {
	out  string
	err  error
	args []string
}

func (f *fakeExec) ExecTo(_ context.Context, w io.Writer, container string, args ...string) error {
	f.args = append([]string{container}, args...)
	_, _ = io.WriteString(w, f.out)
	return f.err
}

func TestPostgresDump(t *testing.T) {
	dir := t.TempDir()
	ex := &fakeExec{out: "CREATE ROLE x;\n--\n-- PostgreSQL database cluster dump complete\n--\n"}
	now := time.Date(2026, 10, 9, 4, 30, 0, 0, time.UTC)
	path, err := PostgresDump(context.Background(), ex, "homelab_paperless-paperless-db-1", dir, "paperless-db", now)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "paperless-db-20261009-043000.sql.gz" {
		t.Fatalf("path %s", path)
	}
	if !strings.Contains(strings.Join(ex.args, " "), `pg_dumpall --clean --if-exists -U "$POSTGRES_USER"`) {
		t.Fatalf("command %v", ex.args)
	}
	f, _ := os.Open(path)
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(zr)
	if string(data) != ex.out {
		t.Fatalf("dump content %q", data)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 { // no permission bits on Windows
		t.Fatalf("dump mode %v", info.Mode())
	}
}

func TestIncompleteDumpIsRejected(t *testing.T) {
	dir := t.TempDir()
	for _, ex := range []*fakeExec{{out: "CREATE ROLE x;\n"}, {out: "partial", err: fmt.Errorf("connection lost")}} {
		if _, err := PostgresDump(context.Background(), ex, "db", dir, "db", time.Now()); err == nil {
			t.Fatalf("%+v should fail", ex)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Fatalf("failed dumps must not leave files: %v", left)
	}
}

func TestRotate(t *testing.T) {
	dir := t.TempDir()
	for i := 1; i <= 9; i++ {
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("db-2026100%d-043000.sql.gz", i)), nil, 0o600)
	}
	_ = os.WriteFile(filepath.Join(dir, "other-20261001-043000.sql.gz"), nil, 0o600)
	removed, err := Rotate(dir, "db", 7)
	if err != nil || len(removed) != 2 || !strings.Contains(removed[0], "20261001") {
		t.Fatalf("removed %v %v", removed, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.sql.gz")); len(left) != 8 {
		t.Fatalf("left %d files (other prefixes must be kept)", len(left))
	}
}

func TestCopyVerifiedAndRestoreCheck(t *testing.T) {
	orig, restored := t.TempDir(), t.TempDir()
	for i := 0; i < 10; i++ {
		name := filepath.Join("sub", fmt.Sprintf("f%d.txt", i))
		_ = os.MkdirAll(filepath.Join(orig, "sub"), 0o755)
		_ = os.WriteFile(filepath.Join(orig, name), []byte(fmt.Sprint(i)), 0o644)
		if _, err := CopyVerified(filepath.Join(orig, name), filepath.Join(restored, name)); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(restored, "sub", "f3.txt"), []byte("changed"), 0o644)
	_ = os.WriteFile(filepath.Join(restored, "extra.txt"), []byte("x"), 0o644)
	r, err := VerifyRestore(restored, orig, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Checked != 11 || r.Matched != 9 || len(r.Different) != 1 || len(r.Missing) != 1 {
		t.Fatalf("report %+v", r)
	}
	if r, _ := VerifyRestore(restored, orig, 4); r.Checked != 4 {
		t.Fatalf("sampling: %+v", r)
	}
}

func TestRestoreCheckLinesUpAndToleratesLiveFiles(t *testing.T) {
	orig, restored := t.TempDir(), t.TempDir()
	// Duplicati dropped the common "kuma/" folder from the restore.
	_ = os.MkdirAll(filepath.Join(orig, "kuma"), 0o755)
	for _, n := range []string{"config.json", "kuma.db"} {
		_ = os.WriteFile(filepath.Join(orig, "kuma", n), []byte("backed up"), 0o644)
		_ = os.WriteFile(filepath.Join(restored, n), []byte("backed up"), 0o644)
	}
	// The live database changed after the backup.
	backedUp := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(restored, "kuma.db"), backedUp, backedUp)
	_ = os.WriteFile(filepath.Join(orig, "kuma", "kuma.db"), []byte("newer rows"), 0o644)
	r, err := VerifyRestore(restored, orig, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Prefix != "kuma" || r.Matched != 1 || len(r.Changed) != 1 || len(r.Different) != 0 || len(r.Missing) != 0 {
		t.Fatalf("report %+v", r)
	}
}

type fakeRun struct{ out []byte }

func (f fakeRun) RunTo(_ context.Context, w io.Writer, _ ...string) error {
	_, err := w.Write(f.out)
	return err
}

func TestVolumeArchive(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, name := range []string{"a.pdf", "b.jpg"} {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: 1})
		_, _ = tw.Write([]byte("x"))
	}
	_ = tw.Close()
	_ = zw.Close()
	dir := t.TempDir()
	path, n, err := VolumeArchive(context.Background(), fakeRun{buf.Bytes()}, "homelab_budget_tracker_moneymatter-attachments", dir, "moneymatter-attachments", time.Now())
	if err != nil || n != 2 || !strings.HasSuffix(path, ".tar.gz") {
		t.Fatalf("archive: %s %d %v", path, n, err)
	}
	if _, _, err := VolumeArchive(context.Background(), fakeRun{[]byte("not a tarball")}, "v", dir, "broken", time.Now()); err == nil {
		t.Fatal("an unreadable archive must fail")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "broken*")); len(left) != 0 {
		t.Fatalf("failed archives must not be kept: %v", left)
	}
}

type liteRun struct {
	out  string
	err  error
	args []string
}

func (f *liteRun) RunTo(_ context.Context, w io.Writer, args ...string) error {
	f.args = args
	_, _ = w.Write([]byte(f.out))
	return f.err
}

func TestSQLiteDump(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 10, 4, 30, 0, 0, time.UTC)
	ok := &liteRun{out: "SQLite format 3\x00rest of the database"}
	path, err := SQLiteDump(context.Background(), ok, "vaultwarden", "/data/db.sqlite3", dir, "vaultwarden", now)
	if err != nil || filepath.Base(path) != "vaultwarden-20261010-043000.sqlite.gz" {
		t.Fatalf("dump: %s %v", path, err)
	}
	if strings.Join(ok.args[:3], " ") != "--volumes-from vaultwarden "+SQLiteImage || ok.args[len(ok.args)-1] != "/data/db.sqlite3" {
		t.Errorf("args: %v", ok.args)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 { // no permission bits on Windows
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	if _, err := SQLiteDump(context.Background(), &liteRun{out: "<html>not a db"}, "x", "/d.db", dir, "x", now); err == nil {
		t.Error("output that is not a SQLite database must fail")
	}
	missing := &liteRun{err: fmt.Errorf("docker run --rm ... sh /d.db: no database at /d.db")}
	if _, err := SQLiteDump(context.Background(), missing, "x", "/d.db", dir, "x", now); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("missing database: %v", err)
	}
	// Rotation counts SQLite copies and never removes the newest.
	for i := 1; i <= 3; i++ {
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("vaultwarden-2026100%d-043000.sqlite.gz", i)), nil, 0o600)
	}
	if removed, _ := Rotate(dir, "vaultwarden", 0); len(removed) != 3 {
		t.Errorf("keep 0 should still keep the newest: removed %v", removed)
	}
}

// The restore test's line in words a household reads (usability task 5,
// item 23): what was checked and how it compares with now, never "sampled".
func TestRestoreSummaryInPlainWords(t *testing.T) {
	for _, c := range []struct {
		r    RestoreReport
		want string
	}{
		{RestoreReport{Checked: 12, Matched: 12}, "12 files checked, all the same as now"},
		{RestoreReport{Checked: 12, Matched: 10, Different: []string{"a"}, Changed: []string{"b"}}, "10 of 12 files checked are the same as now, 1 different, 1 changed since the backup"},
	} {
		if got := c.r.Summary(); got != c.want {
			t.Errorf("Summary() = %q, want %q", got, c.want)
		}
	}
}

// M1: a finished dump is on the disk under its name, and nothing is left
// under its temporary one; a file that can't be synced (closed already)
// fails rather than being kept.
func TestSyncCloseAndKeep(t *testing.T) {
	dir := t.TempDir()
	f, err := os.CreateTemp(dir, ".dump-*.partial")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("-- PostgreSQL database cluster dump complete\n")
	if err := syncClose(f); err != nil {
		t.Fatal(err)
	}
	final := filepath.Join(dir, "app-20261128-010000.sql.gz")
	if err := keep(f.Name(), final); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(final); err != nil || len(data) == 0 {
		t.Errorf("kept: %q %v", data, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".dump-*")); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	if err := syncClose(f); err == nil {
		t.Error("a closed file synced")
	}
	if err := keep(filepath.Join(dir, "missing"), final); err == nil {
		t.Error("a missing file kept")
	}
}

// What the check prints is the state; anything else, or a check that could
// not be made, is an error, never a reason to replace the file.
func TestCheckSQLite(t *testing.T) {
	for said, want := range map[string]SQLiteState{"good\n": SQLiteGood, "missing\n": SQLiteMissing, "damaged\n": SQLiteDamaged, "": "", "hello\n": ""} {
		got, err := CheckSQLite(context.Background(), &liteRun{out: said}, "/apps/vaultwarden", "/data", "/data/db.sqlite3")
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", said, got, err)
		}
	}
	if got, err := CheckSQLite(context.Background(), &liteRun{err: errors.New("no space left")}, "v", "/data", "/data/a.db"); err == nil || got != "" {
		t.Errorf("a check that failed: %q, %v", got, err)
	}
}

func TestSQLiteCopiesNewestFirst(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a-20261226-033000.sqlite.gz", "a-20261228-033000.sqlite.gz", "a-20261227-033000.sqlite.gz", ".a-1.partial", "a-20261229-033000.sql.gz"} {
		_ = os.WriteFile(filepath.Join(dir, n), nil, 0o600)
	}
	var got []string
	for _, f := range SQLiteCopies(dir, "a") {
		got = append(got, filepath.Base(f))
	}
	if strings.Join(got, " ") != "a-20261228-033000.sqlite.gz a-20261227-033000.sqlite.gz a-20261226-033000.sqlite.gz" {
		t.Errorf("%v", got)
	}
}

// A copy that can't be finished (a full drive, the power gone) leaves the one before it whole: written over it in place,
// the only copy of .env was cut short.
func TestCopyVerifiedKeepsTheCopyBeforeIt(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), ".env"), filepath.Join(t.TempDir(), "secrets", "homelab.env")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(src, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(want string) {
		t.Helper()
		if got, err := os.ReadFile(dst); err != nil || string(got) != want {
			t.Errorf("the copy holds %q, %v; want %q", got, err, want)
		}
		if left, _ := os.ReadDir(filepath.Dir(dst)); len(left) != 1 {
			t.Errorf("left beside it: %v", left)
		}
	}
	write("night one")
	if _, err := CopyVerified(src, dst); err != nil {
		t.Fatal(err)
	}
	holds("night one")
	write("night two")
	was := copyInPlace
	copyInPlace = func(string, string) error { return errors.New("no space left on device") }
	_, err := CopyVerified(src, dst)
	copyInPlace = was
	if err == nil {
		t.Error("said to be copied")
	}
	holds("night one")
	// One the power cut short is in nobody's way.
	if err := os.WriteFile(dst+".new", []byte("nig"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyVerified(src, dst); err != nil {
		t.Fatal(err)
	}
	holds("night two")
	if fi, err := os.Stat(dst); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("its mode: %v %v", fi, err)
	}
}
