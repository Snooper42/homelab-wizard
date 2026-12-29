package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/kept"
)

// Sign-in details lists an app's own key once it has made one, also when its
// file is a link out of the app's folder: copying it says why it can't be,
// where a row left out would say nothing.
func TestAKeyThatIsElsewhereKeepsItsRow(t *testing.T) {
	c, err := catalog.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir, elsewhere := filepath.Join(root, "data", "appdata", "sonarr"), filepath.Join(t.TempDir(), "theirs.xml")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, ".env"), elsewhere} {
		if err := os.WriteFile(p, []byte("APPDATA_ROOT="+filepath.Join(root, "data", "appdata")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	listed := func() bool {
		return slices.ContainsFunc(Secrets(root, c, &api.Status{Apps: []api.AppStatus{{ID: "sonarr", State: "running"}}}), func(s kept.Secret) bool { return s.Key == "app:sonarr" })
	}
	if listed() {
		t.Error("a key it hasn't made is listed")
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "config.xml")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if !listed() {
		t.Error("the row is gone")
	}
}
