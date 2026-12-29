package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// fixHomelab has films, shows, music and a Calibre library, and engines that find something in each.
func fixHomelab(t *testing.T, by map[string][]string) (root, calls, lib string) {
	t.Helper()
	clitest.FakeDocker(t, nil)
	was := mediacmd.FixAgain
	again := mediacmd.ProveAgain
	mediacmd.FixAgain, mediacmd.ProveAgain = time.Millisecond, time.Millisecond
	t.Cleanup(func() { mediacmd.FixAgain, mediacmd.ProveAgain = was, again })
	lib = t.TempDir()
	for _, d := range []string{"movies", "tv", "music", "Books"} {
		_ = os.MkdirAll(filepath.Join(lib, d), 0o755)
	}
	_ = os.WriteFile(filepath.Join(lib, "Books", "metadata.db"), []byte("db"), 0o644)
	said := map[string][]string{
		"movies_organizer.py scan":   {`{"type":"result","action":"scan","ok":true,"duplicates":2}`, `{"type":"result","action":"scan","ok":true,"duplicates":0}`},
		"movies_organizer.py dedupe": {`{"type":"result","action":"dedupe","ok":true,"removed":2}`},
		"movies_organizer.py names": {`{"type":"result","action":"names","ok":true,"count":1,"rows":[{"id":"aaaaaaaaaaaa"}]}`,
			`{"type":"result","action":"names","ok":true,"done":1,"count":0,"rows":[]}`},
		"tv_organizer.py scan":  {`{"type":"result","action":"scan","ok":true,"duplicates":0}`},
		"tv_organizer.py names": {`{"type":"result","action":"names","ok":true,"count":0,"rows":[]}`},
		"music_tidy.py cleanup": {`{"type":"result","action":"cleanup","ok":true,"counts":{"twice":0,"artists":3,"albums":2,"missing":1,"loose":0},"twice":[],"loose":[],"names":[],"albums":[{"id":"b1b1b1b1b1b1"},{"id":"b2b2b2b2b2b2"}]}`,
			`{"type":"result","action":"cleanup","ok":true,"part":"albums","done":2,"counts":{"twice":0,"artists":3,"albums":0,"missing":1,"loose":0},"twice":[],"loose":[],"names":[],"albums":[]}`},
		"books_run.py review":        {`{"type":"result","action":"review","ok":true,"changes":0,"held":[]}`},
		"movies_organizer.py series": {`{"type":"result","action":"series","ok":true,"count":0,"rows":[]}`},
		"trash_restore.py restore":   {`{"type":"result","action":"restore","ok":true,"restored":1}`},
	}
	for k, v := range by {
		said[k] = v
	}
	root, calls = mediaHomelab(t, pythonFixture{By: said}, "MEDIA_ROOT="+lib)
	_ = os.WriteFile(filepath.Join(media.ToolsDir(root), "trash_restore.py"), []byte("# stub\n"), 0o644)
	return root, calls, lib
}

// ran is each engine's action and what it was told, in order.
func ran(t *testing.T, calls string) []string {
	t.Helper()
	var out []string
	for _, c := range pythonCalls(t, calls) {
		var words []string
		for i, a := range c["args"].([]any) {
			s := fmt.Sprint(a)
			if s == "--config" {
				break
			}
			if i == 0 {
				s = strings.TrimSuffix(filepath.Base(s), ".py")
			}
			words = append(words, s)
		}
		out = append(out, strings.Join(words, " "))
	}
	return out
}

func fixRead(root string) *library.FixAll {
	return library.ReadFix(root, library.Folders(root, map[string]string{"MEDIA_ROOT": filepath.Dir(media.Library(readEnv(root), "", "movies"))}, ""))
}

func readEnv(root string) map[string]string {
	env := map[string]string{}
	data, _ := os.ReadFile(filepath.Join(root, ".env"))
	for _, l := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			env[k] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return env
}

func TestFixAllLooksThenSetsRightWhatItFoundAndUndoesIt(t *testing.T) {
	root, calls, _ := fixHomelab(t, nil)
	if out, code := homelabCmd(t, root, "", "media", "fix", "--events", "json"); code != 0 {
		t.Fatalf("look: %d\n%s", code, out)
	}
	for _, c := range ran(t, calls) {
		if strings.Contains(c, "--apply") || strings.Contains(c, "dedupe") || strings.Contains(c, "books_run apply") {
			t.Errorf("a look ran %q", c)
		}
	}
	f := fixRead(root)
	if f.Count != 5 || len(f.Found) != 3 || f.Unlooked || len(f.Needs) != 1 || f.Needs[0].ID != "artists" || f.Needs[0].N != 3 || f.Last != nil {
		t.Fatalf("found: %+v", f)
	}

	before := len(ran(t, calls))
	out, code := homelabCmd(t, root, "", "media", "fix", "--apply", "--events", "json")
	if code != 0 {
		t.Fatalf("fix: %d\n%s", code, out)
	}
	// Each library it changed is read again after, in a run of its own: nothing is right because its engine said so.
	want := []string{"movies_organizer dedupe", "movies_organizer names --apply", "music_tidy cleanup albums --apply", "movies_organizer scan", "movies_organizer names", "music_tidy cleanup"}
	if got := ran(t, calls)[before:]; strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("ran %q, want only what was found, copies before names: %q", got, want)
	}
	for _, line := range []string{`"id":"films-twice","kind":"movies","state":"done","done":2`, `"id":"albums","kind":"music","state":"done","done":2`, `"fixed":5`} {
		if !strings.Contains(out, line) {
			t.Errorf("missing %s in\n%s", line, out)
		}
	}
	if strings.Contains(out, `"counts"`) {
		t.Error("an engine's own result was passed on")
	}
	f = fixRead(root)
	if f.Count != 0 || f.Last == nil || len(f.Last.Parts) != 3 || !f.Last.Parts[0].Undo || f.Last.Stopped || slices.ContainsFunc(f.Last.Parts, func(d library.FixDone) bool { return !d.Checked }) {
		t.Fatalf("after: %+v %+v", f, f.Last)
	}

	// One part, then the rest; what's back is never put back twice.
	before = len(ran(t, calls))
	if out, code := homelabCmd(t, root, "", "media", "fix", "undo", "albums", "--events", "json"); code != 0 {
		t.Fatalf("undo albums: %d\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "undo", "--events", "json"); code != 0 {
		t.Fatalf("undo: %d\n%s", code, out)
	}
	got := ran(t, calls)[before:]
	if len(got) != 3 || !strings.HasPrefix(got[0], "trash_restore restore music-cleanup-") || !strings.HasPrefix(got[1], "trash_restore restore movies-names-") ||
		!strings.HasPrefix(got[2], "trash_restore restore movies-dedupe-") {
		t.Errorf("undo ran %q", got)
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "undo"); code == 0 || !strings.Contains(out, "nothing left to undo") {
		t.Errorf("undone again: %d\n%s", code, out)
	}
}

func TestFixAllGoesOnPastAPartThatCant(t *testing.T) {
	root, _, _ := fixHomelab(t, map[string][]string{"movies_organizer.py names": {
		`{"type":"result","action":"names","ok":true,"count":1,"rows":[{"id":"aaaaaaaaaaaa"}]}`,
		`{"type":"result","action":"names","ok":true,"done":0,"count":1,"held":"Radarr isn't running","rows":[{"id":"aaaaaaaaaaaa"}]}`}})
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply", "--events", "json"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	f := fixRead(root)
	if len(f.Last.Parts) != 3 || f.Last.Parts[1].Why != "Radarr isn't running" || f.Last.Parts[1].Undo || f.Last.Parts[2].Done != 2 || f.Count != 1 {
		t.Errorf("%+v %+v", f, f.Last)
	}
}

func TestOneFixAllAtATime(t *testing.T) {
	root, calls, _ := fixHomelab(t, nil)
	st := library.FixState{Now: &library.FixNow{PID: os.Getppid(), Start: time.Now(), ID: "albums"}}
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply"); code == 0 || !strings.Contains(out, "tidied already") || len(ran(t, calls)) != 0 {
		t.Errorf("a second one: %d\n%s", code, out)
	}
	if fixRead(root).Now != "albums" {
		t.Error("the one that was refused cleared the other's place")
	}
	// Its process is gone: the next one runs, and leaves nothing behind.
	st.Now.PID = 1 << 30
	_ = st.Save(root)
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply"); code != 0 || fixRead(root).Now != "" {
		t.Errorf("after a crash: %d %q\n%s", code, fixRead(root).Now, out)
	}
}

// Books' Undo puts Calibre's whole database back, so it goes once anything has been added or edited since.
func TestBooksUndoOnlyWhileNothingWasAddedSince(t *testing.T) {
	root, calls, lib := fixHomelab(t, map[string][]string{
		"books_run.py review": {`{"type":"result","action":"review","ok":true,"changes":3,"held":[9]}`},
		"books_run.py apply":  {`{"type":"result","action":"apply","ok":true,"changed":2,"covers":0}`},
	})
	reports := media.ReportsDir(root)
	_ = os.MkdirAll(reports, 0o755)
	_ = os.WriteFile(filepath.Join(reports, "calibre_cleanup_preview.csv"), []byte("id,title,field,old,new,reason\n4,A,title,a,A,x\n5,B,title,b,B,x\n9,C,title,c,C,x\n"), 0o644)
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	if got := strings.Join(ran(t, calls), "; "); !strings.Contains(got, "books_run apply --skip 9") {
		t.Errorf("the misfiled one wasn't left alone: %s", got)
	}
	last := func() library.FixDone { p := fixRead(root).Last.Parts; return p[len(p)-1] }
	// Applied once, as its Undo goes back to before the last apply; what its review still lists is stuck, not to fix.
	if d := last(); d.ID != "books" || d.Done != 2 || !d.Undo {
		t.Fatalf("%+v", d)
	}
	if f := fixRead(root); f.Count != 0 || len(f.Stuck) != 2 || f.Stuck[0].Name != "A" {
		t.Errorf("%+v", f)
	}
	_ = os.WriteFile(filepath.Join(lib, "Books", "metadata.db"), []byte("db and a new book"), 0o644)
	if last().Undo {
		t.Error("Undo is still offered with a book added since: it would be lost")
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "undo", "books"); code == 0 {
		t.Errorf("undone all the same:\n%s", out)
	}
}

func TestWhatArrivesIsSetRightAndWhatWasThereWaits(t *testing.T) {
	names := func(ids ...string) string {
		var rows []string
		for _, id := range ids {
			rows = append(rows, `{"id":"`+id+`"}`)
		}
		return fmt.Sprintf(`{"type":"result","action":"names","ok":true,"count":%d,"rows":[%s]}`, len(ids), strings.Join(rows, ","))
	}
	root, calls, _ := fixHomelab(t, map[string][]string{"movies_organizer.py names": {
		names("aaaaaaaaaaaa"), names("aaaaaaaaaaaa", "cccccccccccc"), names("aaaaaaaaaaaa")},
		"music_tidy.py cleanup": {`{"type":"result","action":"cleanup","ok":true,"counts":{"twice":4,"albums":1},"twice":[],"names":[],"albums":[{"id":"b1b1b1b1b1b1"}]}`}})
	changed := func() (out []string) {
		for _, c := range ran(t, calls) {
			if strings.Contains(c, "--apply") || strings.Contains(c, "dedupe") {
				out = append(out, c)
			}
		}
		return out
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "--new"); code != 0 || len(changed()) != 0 {
		t.Fatalf("the first look changed something: %d %q\n%s", code, changed(), out)
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "--new"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	if got := changed(); len(got) != 1 || got[0] != "movies_organizer names --apply cccccccccccc" {
		t.Errorf("only the new film is named, no copy goes: %q", got)
	}
	if fixRead(root).Last != nil {
		t.Error("what it did by itself isn't a Fix all")
	}
}

// The first Fix all is where the library starts from (the owner, Dec 28): what comes the same day is set right that night,
// with no second press. What it couldn't set right isn't tried again every night.
func TestAfterAFixAllTheFirstNightSetsRightWhatCame(t *testing.T) {
	names := func(more string, ids ...string) string {
		var rows []string
		for _, id := range ids {
			rows = append(rows, `{"id":"`+id+`","name":"`+id+`.mkv"}`)
		}
		return fmt.Sprintf(`{"type":"result","action":"names","ok":true%s,"count":%d,"rows":[%s]}`, more, len(ids), strings.Join(rows, ","))
	}
	taken := `,"done":%d,"failed":1,"stuck":[{"id":"b","name":"b.mkv","why":"another file has that name"}]`
	root, calls, _ := fixHomelab(t, map[string][]string{
		"movies_organizer.py scan": {`{"type":"result","action":"scan","ok":true,"duplicates":0}`},
		"movies_organizer.py names": {names("", "a", "b"), names(fmt.Sprintf(taken, 1), "b"), names(fmt.Sprintf(taken, 0), "b"), names(fmt.Sprintf(taken, 0), "b"), names("", "b"),
			names("", "b", "new"), names(`,"done":1`, "b")},
		"music_tidy.py cleanup": {`{"type":"result","action":"cleanup","ok":true,"counts":{"albums":0},"names":[],"albums":[]}`},
	})
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	before := len(ran(t, calls))
	for range 2 {
		if out, code := homelabCmd(t, root, "", "media", "fix", "--new"); code != 0 {
			t.Fatalf("%d\n%s", code, out)
		}
	}
	got := strings.Join(ran(t, calls)[before:], "; ")
	if strings.Count(got, "names --apply") != 1 || !strings.Contains(got, "movies_organizer names --apply new") {
		t.Errorf("only what came is set right, once: %s", got)
	}
}

// Audiobookshelf's pictures, names and collections are three parts of one look; Undo is Audiobookshelf's own, by the run.
func TestFixAllFillsInAudiobookshelf(t *testing.T) {
	shelf := func(more string, pictures, collections string) string {
		n := func(rows string) int { return strings.Count(rows, `"id"`) }
		return fmt.Sprintf(`{"type":"result","action":"shelf","ok":true%s,"counts":{"pictures":%d,"narrators":0,"collections":%d},"rows":{"pictures":[%s],"narrators":[],"series":[],"collections":[%s]}}`,
			more, n(pictures), n(collections), pictures, collections)
	}
	king, horror := `{"id":"L1/author:stephen king"}`, `{"id":"L1/genre:horror"}`
	by := map[string][]string{
		"audiobook_organizer.py shelf":      {shelf("", `{"id":"a1"}`, king), shelf(`,"part":"pictures","done":1`, "", king), shelf(`,"part":"collections","done":1`, "", "")},
		"audiobook_organizer.py shelf-undo": {`{"type":"result","action":"shelf-undo","ok":true,"restored":1}`},
	}
	root, calls, lib := fixHomelab(t, by)
	_ = os.MkdirAll(filepath.Join(lib, "audiobooks"), 0o755)
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	var got []string
	for _, c := range ran(t, calls) {
		if strings.HasPrefix(c, "audiobook") {
			got = append(got, c)
		}
	}
	if want := "audiobook_organizer shelf; audiobook_organizer shelf pictures --apply; audiobook_organizer shelf collections --apply; audiobook_organizer shelf"; strings.Join(got, "; ") != want {
		t.Errorf("ran %q", got)
	}
	before := len(ran(t, calls))
	if out, code := homelabCmd(t, root, "", "media", "fix", "undo", "collections"); code != 0 {
		t.Fatalf("undo: %d\n%s", code, out)
	}
	if got := ran(t, calls)[before:]; len(got) != 1 || !strings.HasPrefix(got[0], "audiobook_organizer shelf-undo audiobooks-shelf-") {
		t.Errorf("undo ran %q", got)
	}
	if f := fixRead(root); !f.Unlooked {
		t.Error("what was put back isn't looked for again")
	}

	// By itself, only what arrived: its id, spaces and all, is the engine's one argument.
	by["audiobook_organizer.py shelf"] = []string{shelf("", "", king), shelf("", "", king+","+horror), shelf(`,"part":"collections","done":1`, "", king)}
	root, calls, lib = fixHomelab(t, by)
	_ = os.MkdirAll(filepath.Join(lib, "audiobooks"), 0o755)
	for range 2 {
		if out, code := homelabCmd(t, root, "", "media", "fix", "--new"); code != 0 {
			t.Fatalf("%d\n%s", code, out)
		}
	}
	all := strings.Join(ran(t, calls), "; ")
	if !strings.Contains(all, "audiobook_organizer shelf collections --apply L1/genre:horror") || strings.Contains(all, "--apply L1/author") {
		t.Errorf("ran %s", all)
	}
}

// A series put back is found again by the next look. It waits for a press: the daily run doesn't take it for new.
func TestWhatWasPutBackIsNotSetRightAgainOvernight(t *testing.T) {
	shelf := func(more, series string) string {
		return fmt.Sprintf(`{"type":"result","action":"shelf","ok":true%s,"counts":{"series":%d},"rows":{"pictures":[],"narrators":[],"series":[%s],"collections":[]}}`, more, strings.Count(series, `"id"`), series)
	}
	one := `{"id":"b1","name":"Low Water"}`
	root, calls, lib := fixHomelab(t, map[string][]string{
		// Fix all's look and its fix, the next day's look, and those after its Undo.
		"audiobook_organizer.py shelf":      {shelf("", one), shelf(`,"part":"series","done":1`, ""), shelf("", ""), shelf("", one)},
		"audiobook_organizer.py shelf-undo": {`{"type":"result","action":"shelf-undo","ok":true,"restored":1}`},
	})
	_ = os.MkdirAll(filepath.Join(lib, "audiobooks"), 0o755)
	for _, args := range [][]string{{"--apply"}, {"--new"}, {"undo", "series"}, {"--new"}, {"--new"}} {
		if out, code := homelabCmd(t, root, "", append([]string{"media", "fix"}, args...)...); code != 0 {
			t.Fatalf("%v: %d\n%s", args, code, out)
		}
	}
	if all := strings.Join(ran(t, calls), "; "); strings.Count(all, "shelf series --apply") != 1 {
		t.Errorf("ran %s", all)
	}
}

// Left to run overnight: what got in the way for a moment is tried again, what can't be set right is kept apart with
// why, and the next look lists only what's new.
func TestFixAllTriesAgainAndKeepsWhatIsStuckApart(t *testing.T) {
	names := func(done int, stuck string, ids ...string) string {
		var rows []string
		for _, id := range ids {
			rows = append(rows, `{"id":"`+id+`","name":"`+id+`.mkv"}`)
		}
		return fmt.Sprintf(`{"type":"result","action":"names","ok":true,"done":%d,"failed":%d,"stuck":[%s],"count":%d,"rows":[%s]}`, done, strings.Count(stuck, `"id"`), stuck, len(ids), strings.Join(rows, ","))
	}
	taken, busy := `{"id":"b","name":"b.mkv","why":"another file has that name"}`, `{"id":"c","name":"c.mkv","why":"Tdarr is working on it"}`
	root, calls, _ := fixHomelab(t, map[string][]string{
		"movies_organizer.py scan": {`{"type":"result","action":"scan","ok":true,"duplicates":0}`},
		"movies_organizer.py names": {names(0, "", "a", "b", "c", "d"), names(1, taken+","+busy, "b", "c", "d"), names(1, taken, "b", "d"), names(0, taken, "b", "d"),
			names(0, "", "b", "d"), names(0, "", "b", "d", "new")},
		"music_tidy.py cleanup": {`{"type":"result","action":"cleanup","ok":true,"counts":{"albums":0},"names":[],"albums":[]}`},
	})
	if out, code := homelabCmd(t, root, "", "media", "fix", "--apply", "--events", "json"); code != 0 || !strings.Contains(out, `"stuck":2`) {
		t.Fatalf("%d\n%s", code, out)
	}
	f := fixRead(root)
	if f.Count != 0 || len(f.Found) != 0 || len(f.Stuck) != 2 || f.Stuck[0].Name != "b.mkv" || f.Stuck[0].Why != "another file has that name" ||
		f.Stuck[1].ID != "d" || f.Stuck[1].Why != "Fixed, but it came back" {
		t.Fatalf("%+v", f)
	}
	if d := f.Last.Parts[0]; d.Done != 2 || len(d.Runs) != 2 || !d.Undo {
		t.Errorf("both runs are one part with one Undo: %+v", d)
	}
	// The next morning's look: only what's new is to fix.
	if out, code := homelabCmd(t, root, "", "media", "fix", "--events", "json"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	if f := fixRead(root); f.Count != 1 || len(f.Stuck) != 2 {
		t.Errorf("%+v", f)
	}
	before := len(ran(t, calls))
	if out, code := homelabCmd(t, root, "", "media", "fix", "undo", "films-names"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	if got := ran(t, calls)[before:]; len(got) != 2 || got[0] <= got[1] {
		t.Errorf("each run is put back, the newest first: %q", got)
	}
}

func TestAFixAllCutOffCarriesOnByItself(t *testing.T) {
	root, calls, _ := fixHomelab(t, nil)
	st := library.FixState{Open: true, Last: &library.FixRun{At: time.Now().Add(-30 * time.Hour), Parts: []library.FixDone{{ID: "music-twice", Kind: "music", Done: 4, Runs: []string{"music-cleanup-5"}}}}}
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}
	if !fixRead(root).Cut {
		t.Error("it doesn't say it was cut off")
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "--new"); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	f := fixRead(root)
	if f.Cut || f.Last.Parts[0].ID != "music-twice" || len(f.Last.Parts) != 4 {
		t.Errorf("it went on from where it was: %+v", f.Last)
	}
	if !strings.Contains(strings.Join(ran(t, calls), "; "), "movies_organizer dedupe") {
		t.Error("the rest wasn't done")
	}
}

// The agent's minute: once a day for what arrived, at once for a Fix all cut off, and never before the first check,
// while Library is off, or beside one that runs.
func TestTheAgentSetsWhatArrivedRight(t *testing.T) {
	root, _, _ := fixHomelab(t, nil)
	// At midday, whatever the hour here: before 03:00 nothing is due, and this failed each night on GitHub.
	d := time.Now()
	noon := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, d.Location())
	clock := mediacmd.TickNow
	mediacmd.TickNow = func() time.Time { return noon }
	t.Cleanup(func() { mediacmd.TickNow = clock })
	n := 0
	was := mediacmd.FixByItself
	mediacmd.FixByItself = func(*mediacmd.Cmd) error { n++; return nil }
	t.Cleanup(func() { mediacmd.FixByItself = was })
	tick := func(why string, want int, change func(*library.FixState)) {
		t.Helper()
		st := library.LoadFix(root)
		change(&st)
		if err := st.Save(root); err != nil {
			t.Fatal(err)
		}
		n = 0
		if out, code := homelabCmd(t, root, "", "media", "tick"); code != 0 {
			t.Fatalf("%s: %d\n%s", why, code, out)
		}
		if n != want {
			t.Errorf("%s: started %d times, want %d", why, n, want)
		}
	}
	tick("never checked", 0, func(*library.FixState) {})
	tick("checked", 1, func(s *library.FixState) { s.Looked = noon; s.Began = noon.Add(-49 * time.Hour) })
	tick("done today", 0, func(*library.FixState) {})
	tick("cut off, tried a moment ago", 0, func(s *library.FixState) { s.Open = true })
	tick("cut off", 1, func(s *library.FixState) { s.Began = noon.Add(-61 * time.Minute) })
	midday := noon
	noon = time.Date(d.Year(), d.Month(), d.Day(), 2, 59, 0, 0, d.Location())
	tick("done yesterday, before 03:00", 0, func(s *library.FixState) { s.Open, s.Began = false, noon.Add(-23*time.Hour) })
	noon = midday
	tick("one runs", 0, func(s *library.FixState) {
		s.Began = noon.Add(-49 * time.Hour)
		s.Now = &library.FixNow{PID: os.Getpid(), Start: time.Now(), ID: "albums"}
	})
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, "\nSHOW_LIBRARY=false")
	f.Close()
	tick("Library is off", 0, func(s *library.FixState) { s.Now = nil })
}

// New films, shows and books have their genre the next day with nothing pressed: each library is read once,
// and not again that night, even when a read failed.
func TestTheAgentReadsGenresOnceANight(t *testing.T) {
	root, calls, lib := fixHomelab(t, map[string][]string{
		"movies_organizer.py genre-counts": {`{"type":"result","action":"genre-counts","ok":true,"items":1,"genres":{"Crime":1},"each":true}`},
		"tv_organizer.py genre-counts":     {`{"type":"result","action":"genre-counts","ok":false,"error":"the drive went away"}`},
		"books_tidy.py genre-counts":       {`{"type":"result","action":"genre-counts","ok":true,"items":1,"genres":{"Fantasy":1},"each":true}`},
	})
	for _, d := range []string{filepath.Join("movies", "Heat (1995)"), filepath.Join("tv", "A Show")} {
		if err := os.MkdirAll(filepath.Join(lib, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := time.Now()
	now := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, d.Location())
	clock, fix := mediacmd.TickNow, mediacmd.FixByItself
	mediacmd.TickNow = func() time.Time { return now }
	mediacmd.FixByItself = func(*mediacmd.Cmd) error { return nil }
	t.Cleanup(func() { mediacmd.TickNow, mediacmd.FixByItself = clock, fix })
	// How many times each library was read, after another minute of the agent's.
	tick := func() map[string]int {
		t.Helper()
		homelabCmd(t, root, "", "media", "tick")
		n := map[string]int{}
		for _, c := range ran(t, calls) {
			if engine, ok := strings.CutSuffix(c, " genre-counts"); ok {
				n[engine]++
			}
		}
		return n
	}
	once := map[string]int{"movies_organizer": 1, "tv_organizer": 1, "books_tidy": 1}
	if got := tick(); !maps.Equal(got, once) {
		t.Fatalf("the first minute read %v", got)
	}
	// The runs are dated by the real clock, so the rest of the day is measured from there.
	now = time.Now()
	if got := tick(); !maps.Equal(got, once) {
		t.Fatalf("a minute later they were read again: %v", got)
	}
	now = time.Date(d.Year(), d.Month(), d.Day()+1, 12, 0, 0, 0, d.Location()) // midday: before 03:00 nothing is due
	if got := tick(); !maps.Equal(got, map[string]int{"movies_organizer": 2, "tv_organizer": 2, "books_tidy": 2}) {
		t.Fatalf("the next night: %v", got)
	}
}

// One thing of a part, chosen from its list, then read again: its Undo is its own, and the next Fix all takes it in.
func TestTryOneChangesOneThingAndProvesIt(t *testing.T) {
	names := func(done int, ids ...string) string {
		var rows []string
		for _, id := range ids {
			rows = append(rows, `{"id":"`+id+`","name":"`+id+`.mkv","to":"`+id+` (1999).mkv"}`)
		}
		return fmt.Sprintf(`{"type":"result","action":"names","ok":true,"done":%d,"count":%d,"rows":[%s]}`, done, len(ids), strings.Join(rows, ","))
	}
	twice := `{"type":"result","action":"scan","ok":true,"duplicates":%d,"duplicate_list":[%s]}`
	pair := func(n string) string { return `{"keep":"/m/` + n + `.mkv","extra":["/m/` + n + ` copy.mkv"]}` }
	root, calls, _ := fixHomelab(t, map[string][]string{
		"movies_organizer.py scan":   {fmt.Sprintf(twice, 2, pair("One")+","+pair("Two")), fmt.Sprintf(twice, 1, pair("Two")), fmt.Sprintf(twice, 0, "")},
		"movies_organizer.py dedupe": {`{"type":"result","action":"dedupe","ok":true,"removed":1}`},
		"movies_organizer.py names":  {names(0, "a", "b"), names(1, "b"), names(0, "a", "b"), names(0, "a", "b")},
	})
	run := func(args ...string) string {
		t.Helper()
		out, code := homelabCmd(t, root, "", append([]string{"media", "fix"}, args...)...)
		if code != 0 {
			t.Fatalf("%q: %d\n%s", args, code, out)
		}
		return out
	}
	run()
	before := len(ran(t, calls))
	run("try", "films-twice")
	if got, want := strings.Join(ran(t, calls)[before:], "; "), "movies_organizer dedupe /m/One.mkv; movies_organizer scan"; got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
	f := fixRead(root)
	if len(f.Tried) != 1 || !f.Tried[0].Checked || !f.Tried[0].Undo || f.Tried[0].Row == nil || f.Tried[0].Row.Name != "One copy.mkv" || f.Last != nil {
		t.Fatalf("%+v", f)
	}
	// The engine says it was named; the library still has it as it was. It isn't called done.
	before = len(ran(t, calls))
	run("try", "films-names")
	if got, want := strings.Join(ran(t, calls)[before:], "; "), "movies_organizer names --apply a; movies_organizer names"; got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
	if f = fixRead(root); len(f.Tried) != 2 || f.Tried[1].Checked || f.Tried[1].Why != "Fixed, but it came back" || !f.Tried[1].Undo {
		t.Errorf("%+v", f.Tried)
	}
	before = len(ran(t, calls))
	run("untry", "films-names")
	if got := ran(t, calls)[before:]; len(got) != 1 || !strings.HasPrefix(got[0], "trash_restore restore movies-names-") {
		t.Errorf("undo ran %q", got)
	}
	if f = fixRead(root); len(f.Tried) != 1 || f.Tried[0].ID != "films-twice" {
		t.Errorf("%+v", f.Tried)
	}
	if out, code := homelabCmd(t, root, "", "media", "fix", "try", "books"); code == 0 {
		t.Errorf("tried a part with nothing found\n%s", out)
	}
	run("--apply")
	f = fixRead(root)
	i := slices.IndexFunc(f.Last.Parts, func(d library.FixDone) bool { return d.ID == "films-twice" })
	if len(f.Tried) != 0 || i < 0 || f.Last.Parts[i].Done != 2 || len(f.Last.Parts[i].Runs) != 2 || f.Last.Parts[i].Row != nil {
		t.Errorf("what was tried isn't in Fix all's Undo: %+v %+v", f.Tried, f.Last)
	}
}

func TestTheScreenCanTryAPartButNotSayWhich(t *testing.T) {
	for action, want := range map[string]string{"try": "media fix try albums --events json", "untry": "media fix untry albums --events json"} {
		cli, err := library.Args("fix", action, []string{"albums"}, true, nil)
		if err != nil || strings.Join(cli, " ") != want {
			t.Errorf("%s: %q %v", action, cli, err)
		}
		for _, bad := range [][]string{nil, {"albums", "/etc/hosts"}, {"--apply"}, {"books-held"}} {
			if cli, err := library.Args("fix", action, bad, true, nil); err == nil {
				t.Errorf("%s %q runs %q", action, bad, cli)
			}
		}
	}
}
