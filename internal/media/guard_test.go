package media

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A song whose bytes change while its size and date stay is said, until it reads as it did, is replaced,
// or somebody says it plays. An edited one, a drive that's away, and a job wanting the drive say nothing.
func TestGuardMusic(t *testing.T) {
	root, lib := t.TempDir(), filepath.Join(t.TempDir(), "music")
	then := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	put := func(p, body string, at time.Time) {
		t.Helper()
		p = filepath.Join(lib, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	now, no := time.Now(), func() bool { return false }
	look := func(want ...string) {
		t.Helper()
		if err := GuardMusic(context.Background(), root, lib, now, time.Minute, no); err != nil {
			t.Fatal(err)
		}
		if got := DamagedSongs(root); !slices.Equal(got, want) {
			t.Errorf("damaged: %q, want %q", got, want)
		}
	}
	a, b := filepath.Join("A", "1.flac"), filepath.Join("A", "2.flac")
	put(a, "aaaa", then)
	put(b, "bbbb", then)
	put("cover.jpg", "cccc", then)
	put(".old/3.flac", "dddd", then)
	look()
	if n := len(loadGuard(root).Songs); n != 2 || !GuardLast(root).Equal(now) {
		t.Fatalf("%d songs read, last %s", n, GuardLast(root))
	}

	put(a, "aaXa", then)
	look() // read well yesterday: not due again
	now = now.Add(guardEvery)
	look(a)
	put(a, "aaaa", then) // brought back from a backup: looked at the next day, not a month on
	look()

	put(a, "aaXa", then)
	now = now.Add(guardEvery)
	look(a)
	if err := SongsFine(root); err != nil {
		t.Fatal(err)
	}
	look()
	now = now.Add(guardEvery)
	look() // taken as it is, for good

	put(b, "BBBB", then.Add(time.Hour)) // its tags were edited
	now = now.Add(guardEvery)
	look()

	// Away: an empty folder, or none, forgets nothing.
	if err := os.Rename(lib, lib+"2"); err != nil {
		t.Fatal(err)
	}
	look()
	if err := os.Mkdir(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	look()
	if n := len(loadGuard(root).Songs); n != 2 {
		t.Errorf("away: %d songs kept", n)
	}
	if err := os.Remove(lib); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(lib+"2", lib); err != nil {
		t.Fatal(err)
	}

	// A job wants the drive: nothing more is read. A song that went is forgotten.
	put(a, "aaYa", then)
	if err := os.Remove(filepath.Join(lib, b)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(guardEvery)
	if err := GuardMusic(context.Background(), root, lib, now, time.Minute, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	if got, n := DamagedSongs(root), len(loadGuard(root).Songs); got != nil || n != 1 {
		t.Errorf("stopped: %q, %d songs", got, n)
	}
}

// A song the drive can't read is said too; one that isn't there, or that nobody may open, isn't.
func TestReadSongThatCannotBeRead(t *testing.T) {
	dir := t.TempDir() // opens, and fails to read, as a song on a failing drive does
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := readSong(context.Background(), dir, guarded{Size: fi.Size(), Date: fi.ModTime().Unix(), Sum: "x"}); !ok || s.Bad != unreadable || s.Sum != "x" {
		t.Errorf("can't be read: %+v %v", s, ok)
	}
	if _, ok := readSong(context.Background(), filepath.Join(dir, "gone.flac"), guarded{}); ok {
		t.Error("a song that went was judged")
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, ok := readSong(stopped, dir, guarded{}); ok {
		t.Error("a look cut off was judged")
	}
}
