package move

import (
	"archive/tar"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, root, rel, body string, when time.Time) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(p, when, when)
}

func TestPackUnpack(t *testing.T) {
	old, now := time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour)
	src := t.TempDir()
	write(t, src, ".env", "HOMELAB_DOMAIN=example.com\n", now)
	write(t, src, "data/appdata/mealie/mealie.db", "db", now)
	write(t, src, "data/people.json", "[]", now)
	write(t, src, "stacks/custom/compose.yaml", "services: {}\n", now)
	write(t, src, "recovery-staging/databases/paperless-db/paperless-db-old.sql.gz", "old", old)
	write(t, src, "recovery-staging/databases/paperless-db/paperless-db-new.sql.gz", "new", now)
	write(t, src, "recovery-staging/restore-test/x", "not moved", now)
	write(t, src, "scripts/logs/backup.log", "not moved", now)
	write(t, src, "export-2026-10-01/README.html", "not moved", now)
	_ = os.Symlink("mealie.db", filepath.Join(src, "data/appdata/mealie/link.db"))

	var b bytes.Buffer
	m := Manifest{Made: now, From: "Mac mini", Version: "0.1.0-alpha", Apps: []string{"mealie"}}
	r, err := Pack(src, m, &b)
	if err != nil || r.Files != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	bundle := filepath.Join(t.TempDir(), "move.tar")
	_ = os.WriteFile(bundle, b.Bytes(), 0o600)
	if got, err := ReadManifest(bundle); err != nil || got.From != "Mac mini" {
		t.Fatalf("%+v %v", got, err)
	}

	dst := t.TempDir()
	got, n, _, err := Unpack(bundle, dst)
	if err != nil || n != 5 || got.Apps[0] != "mealie" {
		t.Fatalf("n=%d %+v %v", n, got, err)
	}
	for rel, want := range map[string]string{".env": "HOMELAB_DOMAIN=example.com\n", "data/appdata/mealie/link.db": "db", "recovery-staging/databases/paperless-db/paperless-db-new.sql.gz": "new", "data/homelab-move.json": `"from": "Mac mini"`} {
		data, err := os.ReadFile(filepath.Join(dst, rel))
		if err != nil || !strings.Contains(string(data), want) {
			t.Errorf("%s: %q %v", rel, data, err)
		}
	}
	for _, rel := range []string{"recovery-staging/databases/paperless-db/paperless-db-old.sql.gz", "recovery-staging/restore-test/x", "scripts/logs/backup.log", "export-2026-10-01"} {
		if _, err := os.Stat(filepath.Join(dst, rel)); err == nil {
			t.Errorf("%s was moved", rel)
		}
	}
	if info, _ := os.Stat(filepath.Join(dst, ".env")); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 { // no permission bits on Windows
		t.Errorf(".env is %v", info.Mode())
	}
}

func TestUnpackRefusesEscapes(t *testing.T) {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	data := []byte(`{"made":"2026-10-01T00:00:00Z","from":"x"}`)
	_ = tw.WriteHeader(&tar.Header{Name: ManifestName, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(data)
	_ = tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o600, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	bundle := filepath.Join(t.TempDir(), "bad.tar")
	_ = os.WriteFile(bundle, b.Bytes(), 0o600)
	if _, _, _, err := Unpack(bundle, filepath.Join(t.TempDir(), "root")); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("%v", err)
	}
	notOurs := filepath.Join(t.TempDir(), "other.tar")
	_ = os.WriteFile(notOurs, []byte("not a tar"), 0o600)
	if _, err := ReadManifest(notOurs); err == nil {
		t.Error("read a manifest from a file that is not a move file")
	}
}

// A move file holding a link to another folder, then a file inside the
// link, must not write into that folder.
func TestUnpackRefusesWritingThroughLinks(t *testing.T) {
	outside := t.TempDir()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	data := []byte(`{"made":"2026-10-01T00:00:00Z","from":"x"}`)
	_ = tw.WriteHeader(&tar.Header{Name: ManifestName, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(data)
	_ = tw.WriteHeader(&tar.Header{Name: "data/elsewhere", Linkname: outside, Typeflag: tar.TypeSymlink})
	_ = tw.WriteHeader(&tar.Header{Name: "data/elsewhere/evil", Mode: 0o600, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	bundle := filepath.Join(t.TempDir(), "bad.tar")
	_ = os.WriteFile(bundle, b.Bytes(), 0o600)
	if _, _, _, err := Unpack(bundle, filepath.Join(t.TempDir(), "root")); err == nil {
		t.Error("unpacked a file through a link to outside the homelab folder")
	}
	if _, err := os.Stat(filepath.Join(outside, "evil")); err == nil {
		t.Error("wrote a file outside the homelab folder")
	}
}

// A move file made by hand can hold what Pack never packs: a second name for
// a file outside the folder, a device, a pipe, a program that runs as its
// owner. None of them is made here, and a file keeps only its plain modes.
func TestUnpackMakesOnlyPlainFiles(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "theirs")
	if err := os.WriteFile(outside, []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	add := func(h *tar.Header, body string) {
		t.Helper()
		h.Size = int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	add(&tar.Header{Name: ManifestName, Mode: 0o600, Typeflag: tar.TypeReg}, `{"made":"2026-10-01T00:00:00Z","from":"x"}`)
	add(&tar.Header{Name: "data/appdata/app/hard", Linkname: outside, Typeflag: tar.TypeLink}, "")
	add(&tar.Header{Name: "data/appdata/app/hard", Mode: 0o644, Typeflag: tar.TypeReg}, "mine")
	add(&tar.Header{Name: "data/appdata/app/disk", Mode: 0o666, Typeflag: tar.TypeBlock, Devmajor: 8}, "")
	add(&tar.Header{Name: "data/appdata/app/null", Mode: 0o666, Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3}, "")
	add(&tar.Header{Name: "data/appdata/app/pipe", Mode: 0o666, Typeflag: tar.TypeFifo}, "")
	add(&tar.Header{Name: "data/appdata/app/run", Mode: 0o6755, Typeflag: tar.TypeReg}, "#!/bin/sh")
	add(&tar.Header{Name: "data/appdata/app/dir/", Mode: 0o7755, Typeflag: tar.TypeDir}, "")
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	bundle, root := filepath.Join(t.TempDir(), "made.tar"), filepath.Join(t.TempDir(), "root")
	if err := os.WriteFile(bundle, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := Unpack(bundle, root); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(root, "data", "appdata", "app")
	for _, n := range []string{"disk", "null", "pipe"} {
		if _, err := os.Lstat(filepath.Join(app, n)); !os.IsNotExist(err) {
			t.Errorf("%s was made (%v)", n, err)
		}
	}
	for _, n := range []string{"run", "dir"} {
		fi, err := os.Lstat(filepath.Join(app, n))
		if err != nil {
			t.Fatal(err)
		}
		if odd := fi.Mode() & (os.ModeSetuid | os.ModeSetgid | os.ModeSticky); odd != 0 {
			t.Errorf("%s kept %v", n, odd)
		}
	}
	if got, _ := os.ReadFile(outside); string(got) != "theirs" {
		t.Errorf("a file outside the homelab folder now holds %q", got)
	}
}

// A bundle leaves out what stands for a job running on this machine: a
// job's place in the queue, a record's lock, a save half made. On the new
// machine they would stand for a job that is not there, and hold its jobs up.
func TestPackLeavesThisMachinesJobsBehind(t *testing.T) {
	src := t.TempDir()
	now := time.Now()
	write(t, src, ".env", "TZ=UTC\n", now)
	write(t, src, "data/stopped.json", "{}\n", now)
	write(t, src, "data/turns/00000000000000000001-4242.json", `{"pid":4242}`, now)
	write(t, src, "data/stopped.json.lock", "", now)
	write(t, src, "data/homelab.media.lock", `{"pid":4242}`, now)
	write(t, src, "data/started.json.tmp123", "{", now)
	var b bytes.Buffer
	if _, err := Pack(src, Manifest{Made: now}, &b); err != nil {
		t.Fatal(err)
	}
	var names []string
	tr := tar.NewReader(&b)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, filepath.ToSlash(h.Name))
	}
	all := strings.Join(names, " ")
	if !strings.Contains(all, "data/stopped.json") {
		t.Fatalf("the record itself was left out: %v", names)
	}
	for _, gone := range []string{"data/turns", ".lock", ".tmp"} {
		if strings.Contains(all, gone) {
			t.Errorf("%s went in the bundle: %v", gone, names)
		}
	}
}

// A move file someone else made can hold what Pack leaves out: a ticket
// for PID 1 (always running) dated in the future would stand first in the
// queue for good, and every change (the nightly backup, updates, a phone's
// Restart) would wait behind it; a lock would hold its record or Tidy Up.
// Unpack leaves them out as Pack does.
func TestUnpackLeavesOutAnotherMachinesJobs(t *testing.T) {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	add := func(name, body string) {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	add(ManifestName, `{"made":"2026-10-01T00:00:00Z","from":"x"}`)
	add("data/stopped.json", "{}\n")
	_ = tw.WriteHeader(&tar.Header{Name: "data/turns/", Mode: 0o700, Typeflag: tar.TypeDir})
	add("data/turns/00000000000000000000-1.json", `{"pid":1,"what":"a job","at":"2099-01-01T00:00:00Z"}`)
	add("data/homelab.media.lock", `{"pid":1}`)
	add("data/stopped.json.lock", "")
	add("data/started.json.tmp123", "{")
	_ = tw.Close()
	bundle := filepath.Join(t.TempDir(), "crafted.tar")
	_ = os.WriteFile(bundle, b.Bytes(), 0o600)
	root := filepath.Join(t.TempDir(), "root")
	if _, _, _, err := Unpack(bundle, root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "stopped.json")); err != nil {
		t.Fatalf("the record itself was left out: %v", err)
	}
	for _, gone := range []string{"data/turns", "data/homelab.media.lock", "data/stopped.json.lock", "data/started.json.tmp123"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s was unpacked: %v", gone, err)
		}
	}
}

// Tidy Up's records name paths on the computer they were made on: what its
// Trash holds, what it filed today and from where, and the downloads in its
// own Downloads waiting to be named. On another computer they mean nothing,
// and one someone else made could have Undo or Needs a look act on any file
// here (N58, N59, N62). Neither end of a move carries them.
func TestTidyUpsRecordsStayOnTheirComputer(t *testing.T) {
	records := []string{"data/media-trash.jsonl", "data/media-filed.jsonl", "data/media-needs.json"}
	src := t.TempDir()
	now := time.Now()
	write(t, src, "data/stopped.json", "{}\n", now)
	for _, r := range records {
		write(t, src, r, "{}\n", now)
	}
	var b bytes.Buffer
	if _, err := Pack(src, Manifest{Made: now}, &b); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(b.Bytes()))
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		for _, r := range records {
			if filepath.ToSlash(h.Name) == r {
				t.Errorf("%s went in the bundle", r)
			}
		}
	}

	var c bytes.Buffer
	tw := tar.NewWriter(&c)
	add := func(name, body string) {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	add(ManifestName, `{"made":"2026-10-01T00:00:00Z","from":"x"}`)
	add("data/stopped.json", "{}\n")
	for _, r := range records {
		add(r, `{"run":"x","from":"/home/someone/.config/autostart/evil.desktop","to":"/tmp/x"}`+"\n")
	}
	_ = tw.Close()
	bundle := filepath.Join(t.TempDir(), "crafted.tar")
	_ = os.WriteFile(bundle, c.Bytes(), 0o600)
	root := filepath.Join(t.TempDir(), "root")
	if _, _, _, err := Unpack(bundle, root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "stopped.json")); err != nil {
		t.Fatalf("the rest of data/ was left out: %v", err)
	}
	for _, r := range records {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(r))); !os.IsNotExist(err) {
			t.Errorf("%s was unpacked: %v", r, err)
		}
	}
}

// A file this account may not read (one an app wrote as root for itself
// alone) stops the packing and is named; one gone meanwhile doesn't.
func TestPackLeavesNoFileOutSilently(t *testing.T) {
	src, now := t.TempDir(), time.Now()
	for _, rel := range []string{".env", "data/appdata/npm/keys.json", "data/appdata/npm/gone.log"} {
		write(t, src, rel, "x", now)
	}
	answer := map[string]error{"gone.log": fs.ErrNotExist}
	open = func(name string) (*os.File, error) {
		if err := answer[filepath.Base(name)]; err != nil {
			return nil, err
		}
		return os.Open(name)
	}
	t.Cleanup(func() { open = os.Open })
	if r, err := Pack(src, Manifest{Made: now}, io.Discard); err != nil || r.Files != 2 {
		t.Errorf("with a file gone meanwhile: %+v %v", r, err)
	}
	answer["keys.json"] = fs.ErrPermission
	if _, err := Pack(src, Manifest{Made: now}, io.Discard); err == nil || !strings.Contains(err.Error(), "data/appdata/npm/keys.json") {
		t.Errorf("with a file it may not read: %v", err)
	}
}
