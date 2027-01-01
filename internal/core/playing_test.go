package core

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// An app's page hears how many play from it, by the homelab's own settings; an app that can't say has nobody.
func TestPlaying(t *testing.T) {
	jf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"NowPlayingItem":{}},{}]`))
	}))
	t.Cleanup(jf.Close)
	u, _ := url.Parse(jf.URL)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("JELLYFIN_PORT="+u.Port()+"\nJELLYFIN_API_KEY=made-up\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for app, want := range map[string]int{"jellyfin": 1, "memos": 0, "navidrome": 0} {
		if n := Playing(t.Context(), root, app); n != want {
			t.Errorf("%s: %d, not %d", app, n, want)
		}
	}
}
