package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func writeFile(t *testing.T, p string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Dropped on Library (the owner, Nov 29): each file or folder waits by an ID,
// with its name, its size and the library it looks like it belongs in; a
// path dropped twice waits once; × takes one off.
func TestDroppedFilesWaitByID(t *testing.T) {
	t.Cleanup(func() { (&App{}).TidyUnstage("") })
	(&App{}).TidyUnstage("")
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Artist - Album", "01 Song.flac"), 300)
	writeFile(t, filepath.Join(dir, "Artist - Album", "02 Song.flac"), 200)
	writeFile(t, filepath.Join(dir, "cover.jpg"), 10)
	writeFile(t, filepath.Join(dir, "Show.S01E02.mkv"), 40)
	writeFile(t, filepath.Join(dir, "Heat.1995.mkv"), 40)
	writeFile(t, filepath.Join(dir, "Dune.epub"), 5)
	writeFile(t, filepath.Join(dir, "Book.m4b"), 5)
	a := &App{}
	got := a.stage([]string{
		filepath.Join(dir, "Artist - Album"), filepath.Join(dir, "Show.S01E02.mkv"), filepath.Join(dir, "Heat.1995.mkv"),
		filepath.Join(dir, "Dune.epub"), filepath.Join(dir, "Book.m4b"), filepath.Join(dir, "cover.jpg"),
		filepath.Join(dir, "Heat.1995.mkv"), filepath.Join(dir, "gone.mp3"),
	})
	var kinds []string
	for _, s := range got {
		kinds = append(kinds, s.Name+"="+s.Kind)
	}
	want := []string{"Artist - Album=music", "Show.S01E02.mkv=tv", "Heat.1995.mkv=movies", "Dune.epub=books", "Book.m4b=audiobooks", "cover.jpg="}
	if strings.Join(kinds, " ") != strings.Join(want, " ") {
		t.Fatalf("staged %v, want %v", kinds, want)
	}
	if !got[0].Dir || got[0].Size != 500 {
		t.Fatalf("a folder's size is its files': %+v", got[0])
	}
	if left := a.TidyUnstage(got[5].ID); len(left) != 5 || slices.ContainsFunc(left, func(s TidyStaged) bool { return s.Name == "cover.jpg" }) {
		t.Fatalf("× took off: %+v", left)
	}
}

// Organize names IDs, never paths: the page can't make Library move a file
// nobody dropped or chose; an ID no longer waiting is refused, as is a
// library that isn't one.
func TestOrganizeTakesOnlyWhatWaits(t *testing.T) {
	t.Cleanup(func() { (&App{}).TidyUnstage("") })
	(&App{}).TidyUnstage("")
	dir := t.TempDir()
	song := filepath.Join(dir, "01 Song.mp3")
	writeFile(t, song, 3)
	got := (&App{}).stage([]string{song})
	cli, err := tidyArgs("inbox", "organize", []string{"music", got[0].ID, "--apply"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"media", "inbox", "organize", "music", song, "--apply", "--events", "json"}; !slices.Equal(cli, want) {
		t.Fatalf("cli %q, want %q", cli, want)
	}
	for _, c := range [][]string{
		{"music", "/etc/passwd"}, // a path of the page's own
		{"music", "s999999"},     // an ID not waiting
		{"music"},                // nothing
		{"photos", got[0].ID},    // not a library
		{"music; rm", got[0].ID}, // not one either
	} {
		if cli, err := tidyArgs("inbox", "organize", c, false); err == nil {
			t.Errorf("%q ran %q", c, cli)
		}
	}
}

// Choose files… stages what the system's picker chose.
func TestChooseFilesStagesThem(t *testing.T) {
	t.Cleanup(func() { (&App{}).TidyUnstage("") })
	(&App{}).TidyUnstage("")
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.mp3"), filepath.Join(dir, "b.mkv")
	writeFile(t, a, 1)
	writeFile(t, b, 1)
	prev := multipleFilesDialog
	t.Cleanup(func() { multipleFilesDialog = prev })
	multipleFilesDialog = func(context.Context, runtime.OpenDialogOptions) ([]string, error) { return []string{a, b}, nil }
	prevEmit := emitEvent
	t.Cleanup(func() { emitEvent = prevEmit })
	var told []any
	emitEvent = func(_ context.Context, name string, data ...interface{}) {
		if name == "tidy:staged" {
			told = append(told, data...)
		}
	}
	got, err := (&App{ctx: context.Background()}).TidyChooseFiles()
	if err != nil || len(got) != 2 || got[0].Kind != "music" || got[1].Kind != "movies" {
		t.Fatalf("%+v %v", got, err)
	}
	if len(told) != 1 {
		t.Fatalf("the window was told %d times", len(told))
	}
}

// On a mirror (Homelab Wizard on another computer), a drop is this computer's files, which the
// host can't organize: nothing waits, and Library says nothing of them (only on the Mac).
func TestADropOnTheMirrorWaitsForNothing(t *testing.T) {
	t.Cleanup(func() { (&App{}).TidyUnstage(""); hostMirror.set(nil) })
	(&App{}).TidyUnstage("")
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Book.m4b"), 5)
	hostMirror.set(&mirrorConf{URL: "https://x", Token: "t", Host: "Mac mini", OS: "darwin"})
	a := &App{}
	a.dropped([]string{filepath.Join(dir, "Book.m4b")})
	if got := a.TidyStaged(); len(got) != 0 {
		t.Fatalf("a drop on the mirror waits: %+v, want nothing", got)
	}
	hostMirror.set(nil)
	a.dropped([]string{filepath.Join(dir, "Book.m4b")})
	if got := a.TidyStaged(); len(got) != 1 {
		t.Fatalf("a drop on the host's own window: %+v, want it waiting", got)
	}
}
