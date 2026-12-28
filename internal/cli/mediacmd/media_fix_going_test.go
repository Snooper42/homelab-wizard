package mediacmd

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// How far Fix all is can be read by a window or device that didn't start it.
func TestFixAllWritesDownHowFarItIs(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := newCmd(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	x := &fixer{h: h, out: io.Discard, events: true}
	x.going.Action = "all"
	x.going.Found = []library.FixFound{{ID: "films-names", Kind: "movies", N: 3}, {ID: "albums", Kind: "music", N: 9}}
	going := func() library.FixGoing {
		t.Helper()
		st := library.LoadFix(root)
		if st.Now == nil {
			t.Fatal("nothing was written down")
		}
		return st.Now.FixGoing
	}
	x.say(fixEvent{ID: "films-names", Kind: "movies", State: "looking"})
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running"})
	if g := going(); g.Action != "all" || len(g.Found) != 2 || g.Parts["films-names"].State != "looked" || g.Parts["albums"].State != "running" {
		t.Errorf("%+v", g)
	}
	// A count is written now and then, not each time; the end of a part at once.
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running", Done: 1, Of: 9})
	if g := going(); g.Parts["albums"].Done != 0 {
		t.Errorf("each count was written: %+v", g)
	}
	x.kept = time.Now().Add(-fixKeep)
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running", Done: 5, Of: 9})
	if g := going(); g.Parts["albums"].Done != 5 || g.Parts["albums"].Of != 9 {
		t.Errorf("its count: %+v", g)
	}
	// The owner (Dec 28): the books stood at 358 of 362 on the iPad while their new covers were being fetched.
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running", Done: 9, Of: 9})
	if g := going(); g.Parts["albums"].Done != 9 {
		t.Errorf("the end of the count wasn't written: %+v", g)
	}
	for _, e := range []fixEvent{counted(library.FixPart{ID: "books", Kind: "books"}, "looking", "Covers", 358, 362), counted(library.FixPart{ID: "books", Kind: "books"}, "looking", "New covers", 0, 40)} {
		x.say(e)
		if s := going().Parts["books"]; s.Doing != e.Doing || s.Done != e.Done || s.Of != e.Of || s.Doing == "" {
			t.Errorf("a step's start wasn't written: %+v, want %+v", s, e)
		}
	}
	x.say(fixEvent{ID: "albums", Kind: "music", State: "done", Done: 9})
	if g := going(); g.Parts["albums"].State != "done" {
		t.Errorf("its end: %+v", g)
	}
	x.now("")
	if st := library.LoadFix(root); st.Now != nil {
		t.Errorf("it is over: %+v", st.Now)
	}
}

// One look at the audiobooks covers their narrators, pictures and series: each row counts its own, and one that ended at
// "143 of 143" doesn't stand for the ones after it.
func TestALookAtTheAudiobooksSaysWhichPartItIsOn(t *testing.T) {
	p := library.FixPart{ID: "narrators", Kind: "audiobooks"}
	for label, want := range map[string]string{"Narrator names": "narrators", "Author pictures": "pictures", "Audiobook series": "series", "Something else": "narrators"} {
		if e := counted(p, "looking", label, 3, 143); e.ID != want || e.Kind != "audiobooks" || e.Done != 3 || e.Of != 143 {
			t.Errorf("%s: %+v", label, e)
		}
	}
	if e := counted(p, "running", "Audiobook series", 3, 143); e.ID != "narrators" || e.State != "running" || e.Of != 0 {
		t.Errorf("setting the narrators right took the series' count for its own: %+v", e)
	}
	if e := counted(library.FixPart{ID: "series", Kind: "audiobooks"}, "running", "Audiobook series", 3, 143); e.ID != "series" || e.Of != 143 {
		t.Errorf("its own count: %+v", e)
	}
	for label := range shelfParts {
		if i := slices.IndexFunc(library.FixParts, func(q library.FixPart) bool { return q.ID == shelfParts[label] && q.Look[0] == "shelf" }); i < 0 {
			t.Errorf("%s is no part of the audiobooks' look", label)
		}
	}
}

// The daily run says only what arrived is under way: not what waits for Fix all, which the owner saw at 0% (Dec 28).
func TestTheDailyRunCountsOnlyWhatArrived(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := func(ids ...string) []any {
		out := []any{}
		for _, id := range ids {
			out = append(out, map[string]any{"id": id})
		}
		return out
	}
	run := func(result map[string]any) media.Run { return media.Run{At: time.Now(), OK: true, Result: result} }
	rec := media.Record{Last: map[string]map[string]media.Run{
		"movies": {"names": run(map[string]any{"count": 3, "rows": rows("a", "b", "c")}), "scan": run(map[string]any{"duplicates": 4}), "series": run(map[string]any{"count": 1, "rows": rows("s")})},
		"music":  {"cleanup": run(map[string]any{"counts": map[string]any{"names": 900, "albums": 1}, "names": rows("n"), "albums": rows("m")})},
	}}
	if err := rec.Save(root); err != nil {
		t.Fatal(err)
	}
	st := library.FixState{Known: map[string][]string{"films-names": {"a"}, "music-names": {}, "albums": {"m"}}}
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}
	h, err := newCmd(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	x := &fixer{h: h, libs: []library.TidyLibrary{{Kind: "movies", Found: true}, {Kind: "music", Found: true}}}
	// Copies never go by themselves, more songs than the look lists can't be told apart, and the film series were never looked at.
	if got := x.arriving(); len(got) != 1 || got[0] != (library.FixFound{ID: "films-names", Kind: "movies", N: 2}) {
		t.Errorf("%+v", got)
	}
}
