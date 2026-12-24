package library

import (
	"strings"
	"testing"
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
