package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// fixHomelab has films, shows, music and a Calibre library, and engines that find something in each.
func fixHomelab(t *testing.T, by map[string][]string) (root, calls, lib string) {
	t.Helper()
	clitest.FakeDocker(t, nil)
	lib = t.TempDir()
	for _, d := range []string{"movies", "tv", "music", "Books"} {
		_ = os.MkdirAll(filepath.Join(lib, d), 0o755)
	}
	_ = os.WriteFile(filepath.Join(lib, "Books", "metadata.db"), []byte("db"), 0o644)
	said := map[string][]string{
		"movies_organizer.py scan":   {`{"type":"result","action":"scan","ok":true,"duplicates":2}`},
		"movies_organizer.py dedupe": {`{"type":"result","action":"dedupe","ok":true,"removed":2}`},
		"movies_organizer.py names": {`{"type":"result","action":"names","ok":true,"count":1,"rows":[{"id":"aaaaaaaaaaaa"}]}`,
			`{"type":"result","action":"names","ok":true,"done":1,"count":0,"rows":[]}`},
		"tv_organizer.py scan":  {`{"type":"result","action":"scan","ok":true,"duplicates":0}`},
		"tv_organizer.py names": {`{"type":"result","action":"names","ok":true,"count":0,"rows":[]}`},
		"music_tidy.py cleanup": {`{"type":"result","action":"cleanup","ok":true,"counts":{"twice":0,"artists":3,"albums":2,"missing":1,"loose":0},"twice":[],"loose":[],"albums":[{"id":"b1b1b1b1b1b1"},{"id":"b2b2b2b2b2b2"}]}`,
			`{"type":"result","action":"cleanup","ok":true,"part":"albums","done":2,"counts":{"twice":0,"artists":3,"albums":0,"missing":1,"loose":0},"twice":[],"loose":[],"albums":[]}`},
		"books_run.py review":      {`{"type":"result","action":"review","ok":true,"changes":0,"held":[]}`},
		"trash_restore.py restore": {`{"type":"result","action":"restore","ok":true,"restored":1}`},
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
	want := []string{"movies_organizer dedupe", "movies_organizer names --apply", "music_tidy cleanup albums --apply"}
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
	if f.Count != 0 || f.Last == nil || len(f.Last.Parts) != 3 || !f.Last.Parts[0].Undo || f.Last.Stopped {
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
	if d := last(); d.ID != "books" || d.Done != 2 || !d.Undo {
		t.Fatalf("%+v", d)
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
		"music_tidy.py cleanup": {`{"type":"result","action":"cleanup","ok":true,"counts":{"twice":4,"albums":1},"twice":[],"albums":[{"id":"b1b1b1b1b1b1"}]}`}})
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

// Audiobookshelf's pictures, names and collections are three parts of one look; Undo is Audiobookshelf's own, by the run.
func TestFixAllFillsInAudiobookshelf(t *testing.T) {
	shelf := func(more string, pictures, collections string) string {
		n := func(rows string) int { return strings.Count(rows, `"id"`) }
		return fmt.Sprintf(`{"type":"result","action":"shelf","ok":true%s,"counts":{"pictures":%d,"narrators":0,"collections":%d},"rows":{"pictures":[%s],"narrators":[],"collections":[%s]}}`,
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
	if want := "audiobook_organizer shelf; audiobook_organizer shelf pictures --apply; audiobook_organizer shelf collections --apply"; strings.Join(got, "; ") != want {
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
