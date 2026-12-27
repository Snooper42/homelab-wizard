package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Music's one-time setup needs a Python with pins: another one here does; without one there's a row, with Install where
// Homebrew or winget is, and no other library is held up by it.
func TestMusicSaysWhenItNeedsANewerPython(t *testing.T) {
	const own, brew, newer = "/usr/local/bin/python3", "/opt/homebrew/bin/brew", "/opt/homebrew/bin/python3.12"
	files := map[string]bool{own: true}
	answers := map[string]string{own: "3.10", newer: "3.12"}
	p := Probe{GOOS: "darwin", LookPath: func(string) (string, error) { return "", os.ErrNotExist },
		Stat: func(f string) (os.FileInfo, error) {
			if files[filepath.ToSlash(f)] {
				return nil, nil
			}
			return nil, os.ErrNotExist
		},
		Output: func(_ context.Context, name string, _ ...string) (string, error) {
			if v := answers[name]; v != "" {
				return v + "\n", nil
			}
			return "", errors.New("no")
		}}
	check := func(env map[string]string) *Check {
		cs := Preflight(context.Background(), p, env, "/Users/me")
		if i := slices.IndexFunc(cs, func(c Check) bool { return c.ID == "music-python" }); i >= 0 {
			return &cs[i]
		}
		return nil
	}
	if c := check(nil); c == nil || c.OK || c.Needs != "music" || c.Install != "" || !strings.Contains(c.Fix, "python.org") {
		t.Errorf("3.10 alone: %+v", c)
	}
	if c := check(map[string]string{"TIDY_MUSIC_ENGINE": "container"}); c != nil {
		t.Errorf("beets in its container has its own Python: %+v", c)
	}
	files[brew] = true
	if c := check(nil); c == nil || c.Install != "python" || !strings.Contains(c.Fix, "brew install python@3.13") {
		t.Errorf("with Homebrew: %+v", c)
	}
	files[newer] = true
	if c := check(nil); c != nil {
		t.Errorf("a newer one beside it: %+v", c)
	}
	delete(files, newer)
	answers[own] = "3.14"
	if c := check(nil); c != nil {
		t.Errorf("3.14 does: %+v", c)
	}
}

// The Pythons said here are those with pins, no more and no fewer.
func TestMusicPythonsAreTheOnesPinned(t *testing.T) {
	pins, err := filepath.Glob("../../tools/media/requirements/music-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, f := range pins {
		have = append(have, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "music-"), ".txt"))
	}
	want := slices.Clone(musicPythons)
	slices.Sort(want)
	slices.Sort(have)
	if !slices.Equal(have, want) {
		t.Errorf("pinned: %v; looked for: %v", have, want)
	}
}
