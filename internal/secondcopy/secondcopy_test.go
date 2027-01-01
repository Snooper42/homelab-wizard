package secondcopy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var night = time.Date(2027, 1, 2, 4, 30, 0, 0, time.UTC)

type home struct {
	t *testing.T
	j Job
}

func newHome(t *testing.T) *home {
	t.Helper()
	dir := t.TempDir()
	h := &home{t, Job{From: filepath.Join(dir, "media"), To: filepath.Join(dir, "other", Folder), Folders: []string{"music"}, Now: night}}
	h.put("media/music/A/one.flac", "one")
	h.put("media/music/A/two.flac", "two!")
	id, err := Start(h.j.To)
	if err != nil {
		t.Fatal(err)
	}
	h.j.ID = id
	return h
}

func (h *home) at(rel string) string {
	return filepath.Join(filepath.Dir(h.j.From), filepath.FromSlash(rel))
}

func (h *home) put(rel, body string) {
	h.t.Helper()
	p := h.at(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		h.t.Fatal(err)
	}
	when := night.Add(-time.Duration(len(body)) * time.Hour)
	if err := os.Chtimes(p, when, when); err != nil {
		h.t.Fatal(err)
	}
}

func (h *home) run() Result {
	h.t.Helper()
	r, err := Run(context.Background(), h.j)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

// has says what is at a path of the copy; "" for nothing.
func (h *home) has(rel string) string {
	b, err := os.ReadFile(filepath.Join(h.j.To, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return string(b)
}

func (h *home) want(rel, body string) {
	h.t.Helper()
	if got := h.has(rel); got != body {
		h.t.Errorf("%s is %q, want %q", rel, got, body)
	}
}

func TestCopiesOnceAndThenOnlyWhatChanged(t *testing.T) {
	h := newHome(t)
	h.put("media/music/.DS_Store", "hidden")
	h.put("media/films/big.mkv", "not picked")
	if r := h.run(); r.Copied != 2 || r.Files != 2 || r.Size != 7 || r.Failed != 0 {
		t.Errorf("first run: %+v", r)
	}
	h.want("music/A/one.flac", "one")
	h.want("music/.DS_Store", "")
	h.want("films/big.mkv", "")
	if r := h.run(); r.Copied+r.Moved+r.SetBy != 0 || r.Files != 2 || r.Size != 7 {
		t.Errorf("nothing changed: %+v", r)
	}
	h.put("media/music/A/one.flac", "one, better")
	if r := h.run(); r.Copied != 1 || r.SetBy != 1 || r.Files != 2 || r.Size != 15 {
		t.Errorf("one changed: %+v", r)
	}
	h.want("music/A/one.flac", "one, better")
	h.want(".replaced/2027-01-02/music/A/one.flac", "one")
}

func TestADeletedFileIsKeptAMonth(t *testing.T) {
	h := newHome(t)
	h.run()
	if err := os.Remove(h.at("media/music/A/two.flac")); err != nil {
		t.Fatal(err)
	}
	if r := h.run(); r.SetBy != 1 || r.Files != 1 {
		t.Errorf("%+v", r)
	}
	h.want("music/A/two.flac", "")
	h.want(".replaced/2027-01-02/music/A/two.flac", "two!")
	// A folder there it didn't name is never its to remove.
	h.put("other/"+Folder+"/.replaced/mine/keep.txt", "mine")
	h.j.Now = night.AddDate(0, 0, KeepDays)
	h.run()
	h.want(".replaced/2027-01-02/music/A/two.flac", "two!")
	h.j.Now = night.AddDate(0, 0, KeepDays+2)
	h.run()
	h.want(".replaced/2027-01-02/music/A/two.flac", "")
	h.want(".replaced/mine/keep.txt", "mine")
}

func TestARenamedFolderIsRenamedNotCopiedAgain(t *testing.T) {
	h := newHome(t)
	h.run()
	if err := os.Rename(h.at("media/music/A"), h.at("media/music/Artist")); err != nil {
		t.Fatal(err)
	}
	if r := h.run(); r.Moved != 2 || r.Copied != 0 || r.SetBy != 0 || r.Files != 2 {
		t.Errorf("%+v", r)
	}
	h.want("music/Artist/two.flac", "two!")
	if _, err := os.Stat(filepath.Join(h.j.To, "music", "A")); err == nil {
		t.Error("the empty folder stayed")
	}
}

// The library's drive comes back empty, or its folder isn't there: the copy
// is what is left, and nothing of it may go.
func TestAnEmptyLibraryNeverEmptiesTheCopy(t *testing.T) {
	h := newHome(t)
	h.run()
	if err := os.RemoveAll(h.at("media/music")); err != nil {
		t.Fatal(err)
	}
	if r := h.run(); len(r.Skipped) != 1 || r.SetBy != 0 {
		t.Errorf("%+v", r)
	}
	h.want("music/A/one.flac", "one")
	if err := os.RemoveAll(h.j.From); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), h.j); !errors.Is(err, ErrNotThere) {
		t.Errorf("no library: %v", err)
	}
	h.want("music/A/one.flac", "one")
}

func TestManyGoneAtOnceIsAskedAbout(t *testing.T) {
	h := newHome(t)
	for i := range 300 {
		h.put(fmt.Sprintf("media/music/B/%03d.flac", i), strings.Repeat("x", i+10))
	}
	h.run()
	if err := os.RemoveAll(h.at("media/music/B")); err != nil {
		t.Fatal(err)
	}
	h.put("media/music/A/new.flac", "new song")
	r := h.run()
	if len(r.Held) != 1 || r.Held[0] != (Gone{"music", 300}) || r.SetBy != 0 || r.Copied != 1 {
		t.Errorf("%+v", r)
	}
	h.want("music/B/000.flac", "xxxxxxxxxx")
	h.j.LetGo = true
	if r := h.run(); r.SetBy != 300 || len(r.Held) != 0 || r.Files != 3 {
		t.Errorf("let go: %+v", r)
	}
	h.want(".replaced/2027-01-02/music/B/000.flac", "xxxxxxxxxx")
}

func TestOnlyTheDrivePickedIsWrittenTo(t *testing.T) {
	h := newHome(t)
	for _, id := range []string{"", "another"} {
		j := h.j
		j.ID = id
		if _, err := Run(context.Background(), j); !errors.Is(err, ErrNotThere) {
			t.Errorf("ID %q: %v", id, err)
		}
	}
	if err := os.Remove(filepath.Join(h.j.To, marker)); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), h.j); !errors.Is(err, ErrNotThere) {
		t.Errorf("no mark: %v", err)
	}
	h.want("music/A/one.flac", "")

	// A folder of that name with someone's files in it isn't taken over; the copy's own is taken up again.
	h.put("other/theirs/photo.jpg", "theirs")
	if _, err := Start(h.at("other/theirs")); err == nil {
		t.Error("took over someone's folder")
	}
	a, err := Start(h.at("other/new"))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := Start(h.at("other/new")); err != nil || a != b || a == "" {
		t.Errorf("its own again: %q, %q, %v", a, b, err)
	}
}

func TestNoRoomCopiesNothing(t *testing.T) {
	h := newHome(t)
	h.j.Free = func(string) (uint64, error) { return 1 << 20, nil }
	var full *NoRoomError
	if _, err := Run(context.Background(), h.j); !errors.As(err, &full) || full.Needs != 7+1<<30 {
		t.Errorf("%v", err)
	}
	h.want("music/A/one.flac", "")
	h.j.Free = func(string) (uint64, error) { return 1 << 40, nil }
	h.run()
	h.want("music/A/one.flac", "one")
	h.j.Free = func(string) (uint64, error) { return 0, nil }
	h.run() // nothing to copy needs no room
}

func TestFoldersStayInTheLibrary(t *testing.T) {
	h := newHome(t)
	for _, name := range []string{"", "..", "../other", "music/A", ".hidden", "/etc"} {
		h.j.Folders = []string{name}
		if _, err := Run(context.Background(), h.j); err == nil {
			t.Errorf("%q was taken", name)
		}
	}
}

func TestStoppedItLeavesNoHalfFile(t *testing.T) {
	h := newHome(t)
	ctx, stop := context.WithCancel(context.Background())
	h.j.Progress = func(done, _ int64, _ string) {
		if done > 0 {
			stop()
		}
	}
	if _, err := Run(ctx, h.j); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	h.want("music/A/one.flac", "one")
	h.want("music/A/two.flac", "")
	h.want("music/A/two.flac"+partEnd, "")
	h.j.Progress = nil
	if r := h.run(); r.Copied != 1 || r.Files != 2 {
		t.Errorf("carried on: %+v", r)
	}
}

// One drive keeps é as a letter and another as e with an accent: the same name.
func TestAccentsSpelledAnotherWayAreTheSameFile(t *testing.T) {
	if key("Ce\u0301line") != key("C\u00e9line") {
		t.Error("they differ")
	}
}

func TestReplacedTwiceInADayKeepsBoth(t *testing.T) {
	h := newHome(t)
	h.run()
	h.put("media/music/A/one.flac", "second")
	h.run()
	h.put("media/music/A/one.flac", "the third")
	h.run()
	h.want(".replaced/2027-01-02/music/A/one.flac", "one")
	h.want(".replaced/2027-01-02/music/A/one (2).flac", "second")
	h.want("music/A/one.flac", "the third")
}
