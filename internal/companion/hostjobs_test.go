package companion_test

import (
	"slices"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Every Undo in Library is the host's (rule 6; the owner, Dec 4): a new library's Undo can't reach a phone or the
// web page by being left off the list.
func TestEveryLibraryUndoIsHostOnly(t *testing.T) {
	for _, kind := range append(slices.Clone(media.Kinds), "games", "inbox") {
		if slices.Contains(media.Actions(kind), "undo") && !companion.IsHostOnlyJob(kind, "undo") {
			t.Errorf("%s undo runs from a phone or the web page", kind)
		}
	}
	if !companion.IsHostOnlyJob("games", "file") || companion.IsHostOnlyJob("games", "scan") {
		t.Error("games: filing starts at the host, a scan anywhere")
	}
	if !companion.IsHostOnlyJob("audiobooks", "undo") || companion.IsHostOnlyJob("audiobooks", "match") {
		t.Error("audiobooks: undo is the host's, match runs anywhere")
	}
}

// fromAnywhere are Library's jobs a phone, a browser or another computer may start: they look, or file, name or
// keep one download, or ask an app about its own records. Any other is the host's (the owner, Dec 22), so an action
// new to media.Actions fails here until it's put on one side.
var fromAnywhere = []string{
	"music init", "music status", "music scan", "music verify", "music navidrome-cleanup", "music genre-counts",
	"books init", "books status", "books review", "books genre-counts",
	"movies status", "movies scan", "movies genre-counts", "movies posters",
	"tv status", "tv scan", "tv genre-counts", "tv posters",
	"audiobooks status", "audiobooks scan", "audiobooks match", "comics status", "comics scan",
	"games status", "games scan", "games romm",
	"inbox name", "inbox leave", "inbox keep", "inbox music", "tdarr setup", "podcasts status", "podcasts tend",
}

func TestEveryLibraryJobThatChangesManyFilesIsHostOnly(t *testing.T) {
	kinds := append(slices.Clone(media.Kinds), "games", "inbox", "scrubber", "tdarr", "podcasts", "trash")
	for _, kind := range kinds {
		for _, action := range media.Actions(kind) {
			job := kind + " " + action
			if host, any := companion.IsHostOnlyJob(kind, action, "--apply"), slices.Contains(fromAnywhere, job); host == any {
				t.Errorf("%s: only at the host %v, from anywhere %v: it belongs on one side", job, host, any)
			}
		}
	}
}

// Fix all and its own Undo start from any device allowed to make changes (the owner, Dec 24), and take nothing else
// with them: the jobs it runs, and every other Undo, stay the host's.
func TestOnlyFixAllAndItsUndoRunFromAnywhere(t *testing.T) {
	for _, action := range []string{"look", "all", "undo"} {
		if companion.IsHostOnlyJob("fix", action) {
			t.Errorf("fix %s is only at the host", action)
		}
	}
	for _, job := range [][]string{{"movies", "dedupe"}, {"movies", "names", "--apply"}, {"music", "cleanup", "albums", "--apply"}, {"books", "apply"},
		{"books", "undo"}, {"trash", "restore", "music-cleanup-1"}} {
		if !companion.IsHostOnlyJob(job[0], job[1], job[2:]...) {
			t.Errorf("%v runs from anywhere", job)
		}
	}
}

// A look stays allowed only as exactly that look: another argument beside it, or one cut short, is the host's.
func TestALookIsOnlyALook(t *testing.T) {
	for _, c := range []struct {
		kind, action string
		args         []string
		host         bool
	}{
		{"music", "lyrics", []string{"--check"}, false},
		{"music", "lyrics", nil, true},
		{"music", "lyrics", []string{"--tidy"}, true},
		{"music", "lyrics", []string{"--check", "--tidy"}, true},
		{"music", "genres", nil, false},
		{"music", "genres", []string{"--apply"}, true},
		{"music", "genres", []string{"--app"}, true},
		{"music", "explicit", nil, false},
		{"music", "explicit", []string{"--apply"}, true},
		{"music", "cleanup", nil, false},
		{"music", "cleanup", []string{"twice"}, true},
		{"music", "cleanup", []string{"albums", "--apply"}, true},
		{"music", "cleanup", []string{"artists", "0123456789ab=Jay-Z", "--apply"}, true},
		{"movies", "names", nil, false},
		{"movies", "names", []string{"--apply"}, true},
		{"tv", "names", []string{"0123456789ab", "--apply"}, true},
		{"inbox", "scan", nil, false},
		{"inbox", "scan", []string{"--apply"}, true},
	} {
		if got := companion.IsHostOnlyJob(c.kind, c.action, c.args...); got != c.host {
			t.Errorf("%s %s %v: only at the host %v, want %v", c.kind, c.action, c.args, got, c.host)
		}
	}
}
