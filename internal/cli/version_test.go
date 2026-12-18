package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// DEV-02: the menu said "Homelab 0.54.0" on 0.61.0. A build stamped with its release shows that; a build from a
// copy without tags ("dev") shows VERSION, the floor the next release is numbered from.
func TestShownVersion(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte("0.54.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &Homelab{Root: root}
	was := Version
	t.Cleanup(func() { Version = was })
	for stamped, want := range map[string]string{"0.61.3": "0.61.3", "v0.61.3": "0.61.3", "dev": "0.54.0", "0.61.3-dirty": "0.54.0"} {
		Version = stamped
		if got := h.ShownVersion(); got != want {
			t.Errorf("built as %q: shows %q, want %q", stamped, got, want)
		}
	}
}
