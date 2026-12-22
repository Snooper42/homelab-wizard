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
