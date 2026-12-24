package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Leave all runs for every download asked, and only when Needs a look lists each: one path of the page's own refuses it all.
func TestLeaveAllLeavesOnlyWhatIsListed(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "Downloads", "a.mov"), filepath.Join(root, "Downloads", "b.mov")
	if err := os.MkdirAll(filepath.Dir(a), 0o755); err != nil {
		t.Fatal(err)
	}
	needs := []media.Need{}
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		needs = append(needs, media.Need{Path: p, Name: filepath.Base(p), Why: "Couldn't tell what it is"})
	}
	raw, _ := json.Marshal(needs)
	file := media.NeedsPath(root)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cli, err := Prepare(root, "inbox", "leave", []string{a, b}, true, nil)
	if err != nil || !slices.Contains(cli, a) || !slices.Contains(cli, b) {
		t.Fatalf("both: %v %v", cli, err)
	}
	for _, bad := range [][]string{{a, filepath.Join(root, "other.mov")}, {a, "b.mov"}, {a, "--apply"}, {}} {
		if cli, err := Prepare(root, "inbox", "leave", bad, true, nil); err == nil {
			t.Errorf("%v runs: %v", bad, cli)
		}
	}
	// What files or throws away is still one at a time.
	if cli, err := Prepare(root, "inbox", "discard", []string{a, b}, true, nil); err == nil {
		t.Errorf("two trashed at once: %v", cli)
	}
}
