package library

import (
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

func TestFixAllsCommandLineTakesNothingElse(t *testing.T) {
	for _, c := range []struct {
		action string
		args   []string
		want   string
	}{
		{"look", nil, "media fix --events json"},
		{"all", nil, "media fix --apply --events json"},
		{"undo", nil, "media fix undo --events json"},
		{"undo", []string{"albums"}, "media fix undo albums --events json"},
		{"undo", []string{"music-cleanup-1"}, ""},
		{"undo", []string{"albums", "books"}, ""},
		{"all", []string{"--new"}, ""},
		{"look", []string{"--apply"}, ""},
		{"restore", nil, ""},
	} {
		got, err := Args("fix", c.action, c.args, true, nil)
		if (err != nil) != (c.want == "") || strings.Join(got, " ") != c.want {
			t.Errorf("fix %s %q: %q, %v", c.action, c.args, got, err)
		}
	}
}

// Songs to name count once a look has looked for them; one from before says so instead of "none".
func TestSongsToNameAreLookedForFirst(t *testing.T) {
	p := FixParts[slices.IndexFunc(FixParts, func(p FixPart) bool { return p.ID == "music-names" })]
	look := func(res map[string]any) map[string]media.Run {
		return map[string]media.Run{"cleanup": {Action: "cleanup", OK: true, Result: res}}
	}
	if _, looked := FixCount("", p, look(map[string]any{"counts": map[string]any{"albums": 1.0}})); looked {
		t.Error("an older look counts as having looked for songs without a name")
	}
	now := look(map[string]any{"counts": map[string]any{"names": 2.0}, "names": []any{map[string]any{"id": "a1", "name": "Waterloo"}, map[string]any{"id": "a2", "name": "Fernando"}}})
	if n, looked := FixCount("", p, now); n != 2 || !looked {
		t.Errorf("%d, %v", n, looked)
	}
	if got := FixNames("", p, now); got["a1"] != "Waterloo" || got["a2"] != "Fernando" {
		t.Errorf("%v", got)
	}
	if got, err := Args("music", "cleanup", []string{"names", "a00000000001", "--apply"}, true, nil); err != nil || !slices.Contains(got, "names") {
		t.Errorf("%v, %v", got, err)
	}
}

// Audiobookshelf's look from before series were looked for doesn't say there are none.
func TestSeriesAreLookedForFirst(t *testing.T) {
	p := FixParts[slices.IndexFunc(FixParts, func(p FixPart) bool { return p.ID == "series" })]
	look := func(rows map[string]any) map[string]media.Run {
		return map[string]media.Run{"shelf": {Action: "shelf", OK: true, Result: map[string]any{"rows": rows}}}
	}
	if _, looked := FixCount("", p, look(map[string]any{"collections": []any{}})); looked {
		t.Error("an older look counts as having looked for series")
	}
	now := look(map[string]any{"series": []any{map[string]any{"id": "b1", "name": "Low Water"}}})
	if n, looked := FixCount("", p, now); n != 1 || !looked || FixNames("", p, now)["b1"] != "Low Water" {
		t.Errorf("%d, %v", n, looked)
	}
}
