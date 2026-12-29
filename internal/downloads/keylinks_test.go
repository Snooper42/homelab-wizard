package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// An app whose key file is a link out of its folder is named as one that
// couldn't be read, not taken for one that isn't set up, and is sent no key.
func TestCardNamesAnAppWhoseKeyIsElsewhere(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("asked with %q", r.Header.Get("X-Api-Key"))
	}))
	t.Cleanup(srv.Close)
	apps := map[string]wiring.App{}
	for id, f := range map[string][2]string{"sonarr": {"config.xml", "<ApiKey>theirs</ApiKey>"}, "seerr": {"settings.json", `{"main":{"apiKey":"theirs"}}`}} {
		dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "theirs")
		if err := os.WriteFile(elsewhere, []byte(f[1]), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, filepath.Join(dir, f[0])); err != nil {
			t.Skipf("no links here: %v", err)
		}
		apps[id] = wiring.App{ID: id, Name: id, URL: srv.URL, ConfigDir: dir}
	}
	c := Read(context.Background(), apps, nil, true, nil, time.Now())
	slices.Sort(c.Unread)
	if !slices.Equal(c.Unread, []string{"seerr", "sonarr"}) {
		t.Errorf("unread %v", c.Unread)
	}
}
