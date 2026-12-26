package media

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The engine is told where slskd answers and leaves its songs only when it
// is installed, and its key travels in the environment, not in the settings.
func TestSettingsSoulseekOnlyWithSlskd(t *testing.T) {
	in := Inputs{Home: t.TempDir(), Installed: func(string) bool { return false }, Env: map[string]string{"DOWNLOADS_ROOT": "/d/downloads", "SLSKD_PORT": "5031", "SLSKD_API_KEY": "slskd-key"}}
	if s := Settings(in); s["soulseek"] != nil {
		t.Errorf("without slskd: %v", s["soulseek"])
	}
	in.Installed = func(id string) bool { return id == "slskd" }
	got, _ := Settings(in)["soulseek"].(map[string]any)
	if len(got) != 2 || got["url"] != "http://localhost:5031" || got["downloads"] != filepath.Join("/d/downloads", "soulseek") {
		t.Errorf("with slskd: %v", got)
	}
	if !slices.Contains(Environ(in.Env), "SLSKD_API_KEY=slskd-key") {
		t.Error("the engine doesn't get slskd's key")
	}
}

// Swapped albums make a line with Undo; a look, or a run that swapped none,
// makes none. Once undone, what the swap left as clean isn't believed.
func TestNoteExplicitAlbumsAndTheirUndo(t *testing.T) {
	var r Record
	now := time.Now()
	r.Note("music", Run{Action: "explicit", OK: true, At: now, Result: map[string]any{"swapped": 0.0, "clean": []any{map[string]any{"album": "SOUR"}}}})
	if len(r.Activity) != 0 {
		t.Fatalf("a look made a line: %+v", r.Activity)
	}
	r.Note("music", Run{ID: "music-explicit-7", Action: "explicit", OK: true, At: now, Back: 11, Result: map[string]any{"swapped": 1.0, "clean": []any{}}})
	if len(r.Activity) != 1 || r.Activity[0].Text != "Clean albums swapped" || r.Activity[0].Sub != "1 album explicit now" || r.Activity[0].Undo != "music-explicit-7" {
		t.Fatalf("the swap's line: %+v", r.Activity)
	}
	r.Note("trash", Run{Action: "restore", OK: true, At: now, Result: map[string]any{"run": "scrubber-scan-1", "restored": 1.0}})
	if _, kept := r.Last["music"]["explicit"]; !kept {
		t.Error("another job's Undo forgot the clean albums")
	}
	r.Note("trash", Run{Action: "restore", OK: true, At: now, Result: map[string]any{"run": "music-explicit-7", "restored": 11.0}})
	if _, kept := r.Last["music"]["explicit"]; kept || r.Activity[0].Undo != "" {
		t.Errorf("after Undo: last kept %v, undo %q", kept, r.Activity[0].Undo)
	}
}

// Music cleanup's look makes no line; each part set right makes its own, and once undone the look isn't believed.
func TestNoteMusicCleanupAndItsUndo(t *testing.T) {
	now := time.Now()
	for _, c := range []struct{ part, text, sub string }{
		{"twice", "Copies removed", "2 copies in the Trash, the better one kept"},
		{"artists", "One name per artist", "2 artists"},
		{"albums", "Album names tidied", "2 albums"},
		{"names", "Songs named", "2 songs"},
		{"loose", "Music put in its place", "2 things"},
	} {
		var r Record
		r.Note("music", Run{Action: "cleanup", OK: true, At: now, Result: map[string]any{"part": "", "done": 0.0}})
		if len(r.Activity) != 0 {
			t.Fatalf("a look made a line: %+v", r.Activity)
		}
		r.Note("music", Run{ID: "music-cleanup-7", Action: "cleanup", OK: true, At: now, Back: 3, Result: map[string]any{"part": c.part, "done": 2.0}})
		if len(r.Activity) != 1 || r.Activity[0].Text != c.text || r.Activity[0].Sub != c.sub || r.Activity[0].Undo != "music-cleanup-7" {
			t.Fatalf("%s: %+v", c.part, r.Activity)
		}
		r.Note("trash", Run{Action: "restore", OK: true, At: now, Result: map[string]any{"run": "music-cleanup-7", "restored": 3.0}})
		if _, kept := r.Last["music"]["cleanup"]; kept || r.Activity[0].Undo != "" {
			t.Errorf("%s, after Undo: last kept %v, undo %q", c.part, kept, r.Activity[0].Undo)
		}
	}
}
