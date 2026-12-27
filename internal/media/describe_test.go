package media

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Removing the extra copies leaves a line in Recently done; finding none leaves none.
func TestDescribeDedupe(t *testing.T) {
	text, sub := Describe("movies", Run{Action: "dedupe", OK: true, Result: map[string]any{"removed": float64(3), "freed": float64(13e9)}})
	if text != "Extra copies in the Trash" || sub != "3 copies" { // what it freed is the line's Freed (TestActivityKeepsWhatItFreed)
		t.Errorf("got %q, %q", text, sub)
	}
	if text, _ := Describe("tv", Run{Action: "dedupe", OK: true, Result: map[string]any{"removed": float64(0)}}); text != "" {
		t.Errorf("nothing removed: %q", text)
	}
	// Keeping the originals: the copies a step cut short left go to the Trash, and say so; none gone, no line.
	if text, sub := Describe("tv", Run{Action: "leftovers", OK: true, Result: map[string]any{"removed": float64(18)}}); text != "Unfinished copies in the Trash" || sub != "18 copies · the originals kept" {
		t.Errorf("leftovers: %q, %q", text, sub)
	}
	if text, _ := Describe("movies", Run{Action: "leftovers", OK: true, Result: map[string]any{"removed": float64(0)}}); text != "" {
		t.Errorf("no copies left: %q", text)
	}
	if text, sub := Describe("tv", Run{Action: "posters", OK: true, Result: map[string]any{"asked": float64(2)}}); text != "Posters asked of Jellyfin" || sub != "2 shows · they show as Jellyfin finds them" {
		t.Errorf("posters: %q, %q", text, sub)
	}
}

// A run notes what it put in the Trash under its id; its line offers Undo,
// which a Tdarr copy's original never does; putting it back takes Undo away.
func TestUndoFromTheTrash(t *testing.T) {
	j := fakeJob(t, "scrubber", "scan", []string{`{"type":"result","action":"scrub","ok":true,"applied":true,"files":3,"folders":0}`}, 0)
	_ = os.MkdirAll(j.Root+"/data", 0o755)
	t.Setenv("TIDY_FAKE_THROW", "3")
	run, err := Execute(context.Background(), j)
	if err != nil || !strings.HasPrefix(run.ID, "scrubber-scan-") || run.Back != 2 {
		t.Fatalf("%+v %v (two of three can be put back)", run, err)
	}
	if all, back := Thrown(j.Root, run.ID); all != 3 || back != 2 {
		t.Errorf("thrown %d, back %d", all, back)
	}
	if all, _ := Thrown(j.Root, "another"); all != 0 {
		t.Error("another run's")
	}
	var r Record
	r.Note("scrubber", run)
	if len(r.Activity) != 1 || r.Activity[0].Undo != run.ID {
		t.Fatalf("%+v", r.Activity)
	}
	r.Note("movies", Run{Action: "collect", OK: true, At: time.Now(), ID: "m", Back: 4, Result: map[string]any{"replaced": float64(4), "freed": float64(1e9)}})
	if r.Activity[1].Undo != "" {
		t.Error("a shrunk film's original can't go back: the copy has its name")
	}
	r.Note("trash", Run{Action: "restore", OK: true, At: time.Now(), Result: map[string]any{"run": run.ID, "restored": float64(2)}})
	if r.Activity[0].Undo != "" || r.Activity[2].Text != "Put back from the Trash" || r.Activity[2].Sub != "2 things where they were" {
		t.Errorf("%+v", r.Activity)
	}
}

// Recent said "Movies: collect stopped · The log says
// why" every five minutes while Tdarr was paused on battery. A run that
// fails keeps the engine's own reason, and Recent shows it; the background
// collect that fails makes no line at all (the Movies and TV tabs say
// Tdarr isn't answering instead); Make a Calibre library is described.
func TestDescribeSaysWhy(t *testing.T) {
	if text, sub := Describe("books", Run{Action: "review", Exit: 1, Why: "Calibre is open"}); text != "Books: review stopped" || sub != "Calibre is open" {
		t.Errorf("with why: %q · %q", text, sub)
	}
	if _, sub := Describe("books", Run{Action: "review", Exit: 1}); sub != "The log says why" {
		t.Errorf("without: %q", sub)
	}
	// Music's check says songs are missing only when it found some short: one that couldn't look says why instead.
	if text, sub := Describe("music", Run{Action: "verify", Exit: 2, Why: "There is no backup of your originals", Result: map[string]any{"missing": 0.0}}); text != "Music: verify stopped" || sub != "There is no backup of your originals" {
		t.Errorf("a check with nothing to compare: %q · %q", text, sub)
	}
	if text, _ := Describe("music", Run{Action: "verify", Exit: 1, Result: map[string]any{"missing": 3.0}}); text != "Some songs are missing" {
		t.Errorf("three short: %q", text)
	}
	for _, kind := range []string{"movies", "tv"} {
		if text, _ := Describe(kind, Run{Action: "collect", Exit: 1, Why: "Tdarr isn't answering"}); text != "" {
			t.Errorf("%s collect stopped: %q", kind, text)
		}
	}
	if text, sub := Describe("books", Run{Action: "build", OK: true, Result: map[string]any{"applied": true, "added": 301.0, "books": 301.0}}); text != "Calibre library made" || sub != "301 books" {
		t.Errorf("build: %q · %q", text, sub)
	}
	if text, _ := Describe("books", Run{Action: "build", OK: true, Result: map[string]any{"applied": false, "books": 301.0}}); text != "" {
		t.Errorf("a look is no line: %q", text)
	}
}

// What I did today reads the inbox's record (data/media-filed.jsonl): the
// day's lines, newest first, each marked once Undo put it back; an older
// day's and a line that isn't JSON are passed over. An inbox undo runs
// inbox.py undo <id>, with the record's place in its environment.
func TestFiledToday(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "data"), 0o755)
	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.Local)
	lines := []string{
		`{"id":"a","kind":"movies","title":"Heat (1995)","where":"Movies › Heat (1995)","did":["renamed and filed"],"from":"/d/Heat.mkv","files":["/m/Heat (1995).mkv"],"undo":true,"run":"r1","at":"2026-11-07T21:00:00"}`,
		`{"id":"b","kind":"music","title":"Album · Artist","where":"Music › Artist › Album","did":["2 songs, tags cleaned"],"from":"/d/Album","files":["/l/1.m4a"],"undo":true,"run":"r2","at":"2026-11-08T09:41:00"}`,
		`not json`,
		`{"id":"c","kind":"tv","title":"Show · 2 episodes","where":"TV › Show › Season 03","did":["renamed and filed"],"from":"/d/Show","files":["/t/1.mkv"],"undo":true,"run":"r3","at":"2026-11-08T10:30:00"}`,
		`{"undone":"b","title":"Album · Artist","run":"r4","at":"2026-11-08T11:00:00"}`,
	}
	if err := os.WriteFile(FiledLogPath(root), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FiledToday(root, now)
	if len(got) != 2 || got[0].ID != "c" || got[1].ID != "b" || got[0].Undone || !got[1].Undone || got[0].Where != "TV › Show › Season 03" || got[1].Did[0] != "2 songs, tags cleaned" {
		t.Errorf("today: %+v", got)
	}
	if len(FiledToday(t.TempDir(), now)) != 0 {
		t.Error("no record, nothing")
	}
	if text, _ := Describe("inbox", Run{Action: "undo", OK: true}); text != "Put back where it came from" {
		t.Errorf("undo's line: %q", text)
	}
	a, err := Lookup("inbox", "undo")
	if err != nil || !a.Lock || a.Script != "inbox.py" {
		t.Fatalf("inbox undo: %+v %v", a, err)
	}
	_ = os.MkdirAll(ToolsDir(root), 0o755)
	_ = os.WriteFile(filepath.Join(ToolsDir(root), "inbox.py"), nil, 0o644)
	argv, err := Job{Root: root, Kind: "inbox", Action: "undo", Args: []string{"c"}, Python: []string{"py"}}.Command()
	if err != nil || !strings.Contains(strings.Join(argv, " "), "inbox.py undo c --config") {
		t.Errorf("undo argv: %v %v", argv, err)
	}
}

// Needs a look lists what the inbox couldn't place, without what was moved
// or deleted by hand since; naming one and leaving one are inbox jobs.
func TestNeedsLook(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "data"), 0o755)
	if got := NeedsLook(root); got == nil || len(got) != 0 {
		t.Errorf("no list: %+v", got)
	}
	here := filepath.Join(root, "vid_0042.mkv")
	_ = os.WriteFile(here, nil, 0o644)
	list := `[{"path":` + strconv.Quote(here) + `,"name":"vid_0042.mkv","kind":"movies","why":"Couldn't tell which film it is from its name.","since":"2026-11-08T10:00:00"},` +
		`{"path":"/gone/Show.mkv","name":"Show.mkv","kind":"tv","why":"x"},{"name":"no path"}]`
	if err := os.WriteFile(NeedsPath(root), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	got := NeedsLook(root)
	if len(got) != 1 || got[0].Name != "vid_0042.mkv" || got[0].Kind != "movies" || got[0].Why == "" {
		t.Errorf("needs: %+v", got)
	}
	// What the sweep waits on comes with its reason and the waiting mark ("2 waiting" went unseen).
	song := filepath.Join(root, "Song.mp3")
	_ = os.WriteFile(song, []byte("x"), 0o644)
	list = `[{"path":` + strconv.Quote(song) + `,"name":"Song.mp3","kind":"music","why":"It still looks unfinished.","waiting":true}]`
	_ = os.WriteFile(NeedsPath(root), []byte(list), 0o644)
	if got := NeedsLook(root); len(got) != 1 || !got[0].Waiting || got[0].Why == "" || got[0].Kind != "music" {
		t.Errorf("waiting: %+v", got)
	}
	_ = os.WriteFile(NeedsPath(root), []byte("not json"), 0o644)
	if len(NeedsLook(root)) != 0 {
		t.Error("a damaged list, nothing")
	}
	for _, act := range []string{"name", "leave"} {
		if a, err := Lookup("inbox", act); err != nil || !a.Lock || a.Script != "inbox.py" {
			t.Errorf("inbox %s: %+v %v", act, a, err)
		}
	}
	_ = os.MkdirAll(ToolsDir(root), 0o755)
	_ = os.WriteFile(filepath.Join(ToolsDir(root), "inbox.py"), nil, 0o644)
	argv, _ := Job{Root: root, Kind: "inbox", Action: "name", Args: []string{here, "movie", "Heat", "1995"}, Python: []string{"py"}}.Command()
	if !strings.Contains(strings.Join(argv, " "), "inbox.py name "+here+" movie Heat 1995 --config") {
		t.Errorf("name argv: %v", argv)
	}
	if text, _ := Describe("inbox", Run{Action: "name", OK: true}); text != "Filed as you named it" {
		t.Errorf("name's line: %q", text)
	}
	if text, why := Describe("inbox", Run{Action: "name", Why: "Still couldn't place it"}); text != "Couldn't file it as you named it" || why == "" {
		t.Errorf("a name that failed: %q %q", text, why)
	}
	if text, _ := Describe("inbox", Run{Action: "leave", OK: true}); text != "Left where it is" {
		t.Errorf("leave's line: %q", text)
	}
}

// A books review leaves a line in Books' Recently done: how many it read and how many
// could look tidier, or that none could. It puts nothing in the Trash, so it offers no Undo.
func TestDescribeBooksReview(t *testing.T) {
	text, sub := Describe("books", Run{Action: "review", OK: true, Result: map[string]any{"books": float64(412), "changes": float64(3)}})
	if text != "Books looked over" || sub != "412 books · 3 could look tidier" {
		t.Errorf("got %q, %q", text, sub)
	}
	if text, sub := Describe("books", Run{Action: "review", OK: true, Result: map[string]any{"books": float64(1), "changes": float64(0)}}); text != "Books looked over" || sub != "1 book · nothing to change" {
		t.Errorf("nothing to change: %q, %q", text, sub)
	}
	var r Record
	r.Note("books", Run{Action: "review", OK: true, At: time.Now(), ID: "b", Result: map[string]any{"books": float64(412), "changes": float64(3)}})
	if len(r.Activity) != 1 || r.Activity[0].Kind != "books" || r.Activity[0].Undo != "" {
		t.Errorf("its line: %+v", r.Activity)
	}
}

// L5: Recently done's rows put what a run freed on the right, as Finances
// puts an amount, so the line keeps it as a number of its own (Freed), and
// its words no longer repeat it. A run that freed nothing, or failed, keeps
// none; the command line still says it after the words.
func TestActivityKeepsWhatItFreed(t *testing.T) {
	var r Record
	now := time.Now()
	r.Note("movies", Run{Action: "collect", OK: true, At: now, Result: map[string]any{"replaced": 12.0, "freed": 412e9}})
	r.Note("tv", Run{Action: "dedupe", OK: true, At: now, Result: map[string]any{"removed": 3.0, "freed": 13e9}})
	r.Note("audiobooks", Run{Action: "run", OK: true, At: now, Result: map[string]any{"merged": 4.0, "freed": 2e9}})
	r.Note("music", Run{Action: "free-space", OK: true, At: now, Result: map[string]any{"freed": 100e9}})
	r.Note("music", Run{Action: "navidrome-cleanup", OK: true, At: now, Result: map[string]any{"removed": 558.0}})
	r.Note("music", Run{Action: "free-space", OK: false, Exit: 2, At: now, Result: map[string]any{"freed": 5e9}})
	type line struct {
		text, sub string
		freed     int64
		said      string
	}
	want := []line{
		{"Movies shrunk", "12 files replaced", 412e9, "12 files replaced · 412 GB freed"},
		{"Extra copies in the Trash", "3 copies", 13e9, "3 copies · 13 GB freed"},
		{"Audiobooks merged", "4 books into one .m4b each", 2e9, "4 books into one .m4b each · 2 GB freed"},
		{"Old library in the Trash", "", 100e9, "100 GB freed"},
		{"Navidrome tidied", "558 missing entries removed, full scan", 0, "558 missing entries removed, full scan"},
		{"The old library was kept", "Not every song is accounted for", 0, "Not every song is accounted for"},
	}
	if len(r.Activity) != len(want) {
		t.Fatalf("%d lines: %+v", len(r.Activity), r.Activity)
	}
	for i, w := range want {
		a := r.Activity[i]
		if a.Text != w.text || a.Sub != w.sub || a.Freed != w.freed || a.Said() != w.said {
			t.Errorf("line %d: %q, %q, freed %d, said %q; want %+v", i, a.Text, a.Sub, a.Freed, a.Said(), w)
		}
	}
	// A line from before kept its size in its words, and no Freed: it reads as it did.
	old := Activity{Text: "Movies shrunk", Sub: "12 files replaced · 412 GB freed"}
	if old.Said() != "12 files replaced · 412 GB freed" {
		t.Errorf("an old line: %q", old.Said())
	}
}

// Podcasts tended: a line when episodes were asked for or auto-download put
// back; none for a look that found nothing, and none for one that couldn't
// reach Audiobookshelf (it runs every half hour; the Podcasts card says it).
func TestDescribePodcasts(t *testing.T) {
	fetched := []any{map[string]any{"title": "Daily", "episodes": []any{"A", "B"}}, map[string]any{"title": "Weekly", "episodes": []any{"C"}},
		map[string]any{"title": "Monthly", "episodes": []any{"D"}}}
	if text, sub := Describe("podcasts", Run{Action: "tend", OK: true, Result: map[string]any{"fetched": fetched}}); text != "Podcast episodes caught up" || sub != "4 episodes · Daily, Weekly and 1 more" {
		t.Errorf("caught up: %q, %q", text, sub)
	}
	if text, sub := Describe("podcasts", Run{Action: "tend", OK: true, Result: map[string]any{"fetched": []any{}, "put_back": []any{"Daily"}}}); text != "Podcasts' auto-download back on" || sub != "1 podcast" {
		t.Errorf("put back: %q, %q", text, sub)
	}
	for _, r := range []Run{{Action: "tend", OK: true, Result: map[string]any{"fetched": []any{}}}, {Action: "tend", Exit: 1, Why: "Audiobookshelf isn't answering"},
		{Action: "status", OK: true, Result: map[string]any{"fetched": fetched}}} {
		if text, _ := Describe("podcasts", r); text != "" {
			t.Errorf("%+v: %q", r, text)
		}
	}
	if a, err := Lookup("podcasts", "tend"); err != nil || a.Lock || !a.Own() || a.Script != "" {
		t.Errorf("tend: %+v %v", a, err)
	}
}

// Games filed: a line only when one moved, and Undo's when one went back. Both move games, so they hold the lock and
// ask first; the scan does neither.
func TestDescribeGames(t *testing.T) {
	if text, sub := Describe("games", Run{Action: "file", OK: true, Result: map[string]any{"filed": 12.0}}); text != "Games filed for RomM" || sub != "12 games · Undo puts them back" {
		t.Errorf("filed: %q, %q", text, sub)
	}
	if text, sub := Describe("games", Run{Action: "undo", OK: true, Result: map[string]any{"restored": 1.0}}); text != "Games put back" || sub != "1 game where they were" {
		t.Errorf("undone: %q, %q", text, sub)
	}
	if text, sub := Describe("games", Run{Action: "bios", OK: true, Result: map[string]any{"added": 5.0}}); text != "BIOS files added" || sub != "5 files" {
		t.Errorf("BIOS: %q, %q", text, sub)
	}
	for _, r := range []Run{{Action: "bios", OK: true, Result: map[string]any{"added": 0.0}}, {Action: "file", OK: true, Result: map[string]any{"filed": 0.0}}, {Action: "undo", OK: true, Result: map[string]any{"restored": 0.0}},
		{Action: "scan", OK: true, Result: map[string]any{"to_file": 9.0}}, {Action: "scan", OK: true, Result: map[string]any{"away": true}}} {
		if text, _ := Describe("games", r); text != "" {
			t.Errorf("%+v: %q", r, text)
		}
	}
	if text, sub := Describe("games", Run{Action: "file", Exit: 1, Why: "The games' drive isn't plugged in."}); text != "Games: file stopped" || sub != "The games' drive isn't plugged in." {
		t.Errorf("stopped: %q, %q", text, sub)
	}
	for action, moves := range map[string]bool{"status": false, "scan": false, "file": true, "undo": true} {
		if a, err := Lookup("games", action); err != nil || a.Lock != moves || a.Confirm != moves || a.Power {
			t.Errorf("%s: %+v %v", action, a, err)
		}
	}
	if a, err := Lookup("games", "bios"); err != nil || !a.Lock || a.Confirm {
		t.Errorf("bios: %+v %v", a, err)
	}
	if slices.Contains(Kinds, "games") {
		t.Error("Games is not one of Kinds: it has none of what the screens draw for those")
	}
}

// Audiobooks matched through Audiobookshelf: a line only when a book changed, Undo's when one was put back; the
// match writes no files, so it takes no lock, and Undo asks first.
func TestDescribeAudiobookMatch(t *testing.T) {
	if text, sub := Describe("audiobooks", Run{Action: "match", OK: true, Result: map[string]any{"matched": 3.0, "waiting": 2.0}}); text != "Audiobooks matched" || sub != "3 books through Audiobookshelf" {
		t.Errorf("matched: %q, %q", text, sub)
	}
	if text, sub := Describe("audiobooks", Run{Action: "undo", OK: true, Result: map[string]any{"restored": 1.0}}); text != "Audiobook match undone" || sub != "1 book put back" {
		t.Errorf("undone: %q, %q", text, sub)
	}
	for _, r := range []Run{{Action: "match", OK: true, Result: map[string]any{"matched": 0.0, "skipped": true}}, {Action: "undo", OK: true, Result: map[string]any{"restored": 0.0}}} {
		if text, _ := Describe("audiobooks", r); text != "" {
			t.Errorf("%+v: %q", r, text)
		}
	}
	if a, err := Lookup("audiobooks", "match"); err != nil || a.Lock || a.Confirm || a.Script != "audiobook_organizer.py" {
		t.Errorf("match: %+v %v", a, err)
	}
	if a, err := Lookup("audiobooks", "undo"); err != nil || !a.Confirm || a.Script != "audiobook_organizer.py" {
		t.Errorf("undo: %+v %v", a, err)
	}
}

// Comics checked against Comic Vine: a line once a scan matched or set aside something, none for a scan with
// no key or no comics; the scan writes no comic, so it takes no lock and asks nothing.
func TestDescribeComicsScan(t *testing.T) {
	if text, sub := Describe("comics", Run{Action: "scan", OK: true, Result: map[string]any{"matched": 12.0, "waiting": 3.0}}); text != "Comics checked against Comic Vine" || sub != "12 comics matched · 3 need a look" {
		t.Errorf("scan: %q, %q", text, sub)
	}
	if _, sub := Describe("comics", Run{Action: "scan", OK: true, Result: map[string]any{"matched": 1.0, "waiting": 0.0}}); sub != "1 comic matched" {
		t.Errorf("nothing waiting: %q", sub)
	}
	if text, _ := Describe("comics", Run{Action: "scan", OK: true, Result: map[string]any{"matched": 0.0, "skipped": true}}); text != "" {
		t.Errorf("no key: %q", text)
	}
	if a, err := Lookup("comics", "scan"); err != nil || a.Lock || a.Confirm || a.Power || a.Script != "comics_organizer.py" {
		t.Errorf("scan: %+v %v", a, err)
	}
	// With Library's Comics tab, comics is a library: last, after the five before it.
	if Kinds[len(Kinds)-1] != "comics" || slices.Index(Kinds, "comics") != len(Kinds)-1 {
		t.Errorf("comics is Library's last library: %v", Kinds)
	}
}

// Comics filed and put back: a line saying how many, none when nothing moved (a preview, or nothing to file).
func TestDescribeComicsFileAndUndo(t *testing.T) {
	if text, sub := Describe("comics", Run{Action: "file", OK: true, Result: map[string]any{"filed": 40.0}}); text != "Comics filed" || sub != "40 comics · Undo puts them back" {
		t.Errorf("file: %q, %q", text, sub)
	}
	if text, _ := Describe("comics", Run{Action: "file", OK: true, Result: map[string]any{"filed": 0.0, "would_file": 40.0}}); text != "" {
		t.Errorf("a preview files nothing: %q", text)
	}
	if text, sub := Describe("comics", Run{Action: "undo", OK: true, Result: map[string]any{"restored": 1.0}}); text != "Comics put back" || sub != "1 comic where they were" {
		t.Errorf("undo: %q, %q", text, sub)
	}
}

// A swept Trash says only what there was, and what went wrong is told from what was done.
func TestHistorySaysWhatWasAndWhatWentWrongApart(t *testing.T) {
	var r Record
	r.Note("scrubber", Run{Action: "scan", OK: true, Result: map[string]any{"applied": true, "files": 19.0, "folders": 0.0}})
	r.Note("inbox", Run{Action: "scan", Why: "the drive went away"})
	r.Did("downloads", "A stuck download was replaced", "", time.Now())
	r.Wrong("downloads", "Sonarr can't reach Prowlarr", time.Now())
	var got []string
	for _, a := range r.Activity {
		got = append(got, fmt.Sprint(a.Text, "|", a.Sub, "|", a.Warn))
	}
	want := []string{"Leftovers swept|19 leftovers in the Trash|false", "Inbox: scan stopped|the drive went away|true", "A stuck download was replaced||false", "Sonarr can't reach Prowlarr||true"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q", got)
	}
}
