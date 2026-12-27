package library

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// What each number would change is said from the last look: old to new, and which copy is kept.
func TestFixRowsSayWhatWouldChange(t *testing.T) {
	root := t.TempDir()
	keep := func(kind, action string, res map[string]any) {
		t.Helper()
		rec := media.LoadRecord(root)
		rec.Note(kind, media.Run{Action: action, OK: true, Result: res})
		if err := rec.Save(root); err != nil {
			t.Fatal(err)
		}
	}
	looks := map[string]string{}
	for _, p := range FixParts {
		looks[p.ID] = p.Look[0]
	}
	row := func(m map[string]any) []any { return []any{m} }
	keep("movies", looks["films-twice"], map[string]any{"duplicate_list": row(map[string]any{"keep": "/f/Night Ferry/good.mkv", "extra": []any{"/f/Night Ferry/small.mkv", "/f/Night Ferry/old.avi"}})})
	keep("audiobooks", looks["narrators"], map[string]any{"rows": map[string]any{"narrators": row(map[string]any{"id": "Jon Exmaple", "name": "Jon Example"}), "series": []any{
		map[string]any{"id": "b1", "name": "High Water", "author": "Ann Harbor", "was": "River Saga #3", "to": "River Saga #2"},
		map[string]any{"id": "b2", "name": "Neap Tide", "author": "Ann Harbor", "was": "", "to": "River Saga #4"},
		map[string]any{"id": "b3", "name": "Night Train", "author": "Bo Quill", "was": "Unabridged", "to": ""}}}})
	keep("music", looks["music-twice"], map[string]any{
		"names":  row(map[string]any{"id": "1", "artist": "The Example Band", "name": "First Song", "album": "Debut", "was": "Track 1"}),
		"twice":  row(map[string]any{"id": "2", "artist": "The Example Band", "name": "Second Song", "keep": "a.flac", "drop": "b.mp3", "songs": 1.0}),
		"albums": row(map[string]any{"id": "3", "artist": "The Example Band", "name": "Debut (clean)", "to": "Debut"}),
	})
	for id, want := range map[string]string{
		"films-twice": "small.mkv [->To the Trash kept:->good.mkv]; old.avi [->To the Trash kept:->good.mkv]",
		"music-names": "First Song [Track 1->First Song · The Example Band · Debut]",
		"music-twice": "Second Song [b.mp3->To the Trash kept:->a.flac]",
		"albums":      "Debut [Debut (clean)->Debut]",
		"narrators":   "Jon Example [Jon Exmaple->Jon Example]",
		"series":      "High Water [series:River Saga #3->River Saga #2]; Neap Tide [series:->River Saga #4]; Night Train [series:Unabridged->]",
		"books":       "",
		"books-held":  "",
		"../secret":   "",
	} {
		var got []string
		for _, r := range FixRows(root, id) {
			var ch []string
			for _, c := range r.Changes {
				w := c.Old + "->" + c.New
				if c.Field != "" {
					w = c.Field + ":" + w
				}
				ch = append(ch, w)
			}
			got = append(got, r.Name+" ["+strings.Join(ch, " ")+"]")
		}
		if s := strings.Join(got, "; "); s != want {
			t.Errorf("%s: %q, want %q", id, s, want)
		}
	}
}

func TestStopFixOnlyStopsAFixAllThatRuns(t *testing.T) {
	root := t.TempDir()
	if err := StopFix(root); err != nil {
		t.Errorf("nothing runs: %v", err)
	}
	st := FixState{Now: &FixNow{PID: 1 << 30, Start: time.Now(), ID: "albums"}}
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}
	if err := StopFix(root); err != nil {
		t.Errorf("its process is gone: %v", err)
	}
	st.Now = &FixNow{PID: os.Getpid(), Start: time.Now(), ID: "albums"}
	_ = st.Save(root)
	if err := StopFix(root); err == nil {
		t.Error("it would have interrupted itself")
	}
}
