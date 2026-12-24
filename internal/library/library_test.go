package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

func TestTidyStage(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 11, 3, h, 0, 0, 0, time.UTC) }
	ok := func(h int) media.Run { return media.Run{OK: true, At: at(h)} }
	for _, c := range []struct {
		last map[string]media.Run
		want string
	}{
		{nil, "new"},
		{map[string]media.Run{"scan": ok(1)}, "scanned"},
		{map[string]media.Run{"scan": ok(1), "run": ok(2)}, "built"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3)}, "swapped"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "undo": ok(4)}, "built"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "verify": ok(4)}, "verified"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "verify": ok(4), "free-space": ok(5)}, "freed"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "verify": {OK: false, At: at(4)}}, "swapped"},
		// Owner, Dec 23: the old library was gone already, so the check could never run and its number never went.
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "verify": {OK: false, At: at(4), Why: "There's no backup of your originals to compare with."}}, "freed"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(5), "verify": {OK: false, At: at(4), Why: "There's no backup of your originals to compare with."}}, "swapped"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "undo": ok(5), "verify": {OK: false, At: at(4), Why: "There's no backup of your originals to compare with."}}, "built"},
		{map[string]media.Run{"run": ok(2), "finalize": ok(3), "verify": {OK: false, At: at(4), Exit: 2, Result: map[string]any{"missing": 3.0}}}, "swapped"},
		// Owner, Nov 29: "finalize stopped: It's already swapped in" kept Swap in on screen.
		{map[string]media.Run{"run": ok(2), "finalize": {OK: false, At: at(3), Why: "It's already swapped in."}}, "swapped"},
		{map[string]media.Run{"run": ok(2), "finalize": {OK: false, At: at(3), Why: "The cleaned library isn't built yet."}}, "built"},
	} {
		if got := stage("music", c.last); got != c.want {
			t.Errorf("%v: %s, want %s", c.last, got, c.want)
		}
	}
	if stage("books", map[string]media.Run{"review": ok(1), "apply": ok(2)}) != "applied" || stage("books", map[string]media.Run{"review": ok(3), "apply": ok(2)}) != "reviewed" {
		t.Error("books")
	}
	// Comics: filed until an Undo after it (Recently done's Undo shows meanwhile); a failed filing files nothing.
	for _, c := range []struct {
		last map[string]media.Run
		want string
	}{
		{map[string]media.Run{"scan": ok(1)}, "scanned"},
		{map[string]media.Run{"scan": ok(1), "file": ok(2)}, "filed"},
		{map[string]media.Run{"scan": ok(1), "file": ok(2), "undo": ok(3)}, "scanned"},
		{map[string]media.Run{"scan": ok(1), "file": {OK: false, At: at(2)}}, "scanned"},
		{map[string]media.Run{"file": ok(2), "undo": ok(3), "scan": ok(4)}, "scanned"},
	} {
		if got := stage("comics", c.last); got != c.want {
			t.Errorf("comics %v: %s, want %s", c.last, got, c.want)
		}
	}
}

func TestReadEventsAndTail(t *testing.T) {
	var got []map[string]any
	readEvents(strings.NewReader("{\"type\":\"ok\",\"text\":\"Done\"}\n  ✓ Sonarr stops renaming files\n\n{not json\n"), func(e map[string]any) { got = append(got, e) })
	if len(got) != 3 || got[0]["text"] != "Done" || got[1]["text"] != "Sonarr stops renaming files" || got[2]["type"] != "info" {
		t.Errorf("%v", got)
	}
	var tl tailLines
	tl.Write([]byte("✗ Tdarr isn't answering at http://localhost:8265\nexit status 1\n"))
	if tl.last() != "Tdarr isn't answering at http://localhost:8265" {
		t.Errorf("%q", tl.last())
	}
}

func TestDriveName(t *testing.T) {
	cases := []struct{ path, user, want string }{
		{"/Volumes/Hobbies/music", "you", "Hobbies"},
		{"/media/you/Hobbies/Movies", "you", "Hobbies"},
		{"/media/Hobbies/Movies", "you", "Hobbies"},
		{"/run/media/deck/Hobbies/tv", "deck", "Hobbies"},
		{"/mnt/media/Music", "you", "media"},
		{"/Users/you/Music", "you", ""},
		{"/home/you/Music", "you", ""},
	}
	if goruntime.GOOS == "windows" {
		cases = append(cases, struct{ path, user, want string }{`M:\Music`, "you", "M:"})
	}
	for _, c := range cases {
		if got := driveName(c.path, c.user); got != c.want {
			t.Errorf("driveName(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

// Movies and TV show what Tdarr is shrinking, as Collect last saw it (the
// engine's "shrinking", read from a real Tdarr's workers, Dec 3); never a
// look too old to be true, nor one for a library with nothing left.
func TestEngineShrinking(t *testing.T) {
	home := t.TempDir()
	_ = os.MkdirAll(filepath.Join(home, ".homelab-media"), 0o755)
	now := time.Unix(2_000_000_000, 0)
	write := func(kind, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, ".homelab-media", kind+".json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tv", `{"files":{},"shrinking":{"at":1999999700,"left":431,"each":14040,"done_at":2006000000,
		"on":[{"name":"Show - S01E01","percent":40,"done_at":2000014040},{"name":"Odd","percent":140,"done_at":null}]}}`)
	got := engineShrinking(home, "tv", now)
	if got == nil || got.Left != 431 || got.DoneAt == nil || *got.DoneAt != 2006000000 || got.Each == nil || *got.Each != 14040 {
		t.Fatalf("tv: %+v", got)
	}
	if len(got.On) != 2 || got.On[0].Name != "Show - S01E01" || got.On[0].Percent != 40 || got.On[0].DoneAt == nil || *got.On[0].DoneAt != 2000014040 {
		t.Errorf("on: %+v", got.On)
	}
	if got.On[1].Percent != 100 || got.On[1].DoneAt != nil {
		t.Errorf("a percent past 100 is 100, and no ETA says none: %+v", got.On[1])
	}
	if got := engineShrinking(home, "tv", now.Add(shrinkingFresh+time.Minute)); got != nil {
		t.Errorf("a look over half an hour old is not shown: %+v", got)
	}
	write("movies", `{"files":{},"shrinking":{"at":1999999700,"left":0,"on":[]}}`)
	if got := engineShrinking(home, "movies", now); got != nil {
		t.Errorf("nothing left: %+v", got)
	}
	write("movies", `{"files":{}}`)
	if got := engineShrinking(home, "movies", now); got != nil {
		t.Errorf("never looked: %+v", got)
	}
	write("movies", `{"files":{},"shrinking":{"at":1999999700,"left":2,"each":null,"done_at":null,"on":[]}}`)
	if got := engineShrinking(home, "movies", now); got == nil || got.DoneAt != nil || got.Each != nil || got.On == nil || len(got.On) != 0 {
		t.Errorf("between videos, pace unknown: %+v", got)
	}
	if got := engineShrinking(home, "music", now); got != nil {
		t.Errorf("music: %+v", got)
	}
}

// Library's Comics tab knows whether Settings has a Comic Vine key, to ask for one, and never carries the key.
func TestReadSaysWhetherComicsHasAKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, c := range []struct {
		env  string
		want bool
	}{{"COMICVINE_API_KEY=cv-real-key-31\n", true}, {"COMICVINE_API_KEY=__REPLACE_ME__\n", false}, {"", false}} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(c.env), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Read(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		var comics *TidyLibrary
		for i := range got.Libraries {
			if got.Libraries[i].Kind == "comics" {
				comics = &got.Libraries[i]
			}
		}
		if comics == nil || comics.ComicVineKey != c.want {
			t.Errorf("%q: comics %+v, want key %v", c.env, comics, c.want)
		}
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), "cv-real-key-31") {
			t.Error("the Comic Vine key is in Library's data")
		}
	}
}

// Clean albums are offered only with slskd set up: its key and a Soulseek
// sign-in, neither the example's own, and neither ever in Library's data.
func TestReadSaysWhetherSoulseekIsSetUp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, c := range []struct {
		env  string
		want bool
	}{
		{"SLSKD_API_KEY=slskd-real-key-31\nSOULSEEK_USER=soul-user-31\n", true},
		{"SLSKD_API_KEY=slskd-real-key-31\nSOULSEEK_USER=__REPLACE_ME__\n", false},
		{"SLSKD_API_KEY=slskd-real-key-31\n", false}, {"", false},
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(c.env), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Read(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range got.Libraries {
			if l.Soulseek != (c.want && l.Kind == "music") {
				t.Errorf("%q: %s says %v", c.env, l.Kind, l.Soulseek)
			}
		}
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), "real-key-31") || strings.Contains(string(raw), "soul-user-31") {
			t.Error("the Soulseek sign-in is in Library's data")
		}
	}
}
