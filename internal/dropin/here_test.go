package dropin_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/dropin"
)

// Papers go to the folder Paperless's own compose file has, and Immich gets the key kept for it.
func TestTheHomelabsOwnPlaces(t *testing.T) {
	root, _ := clitest.RepoCopy(t, dropin.KeyName+"=kept-key")
	s, err := dropin.ForHomelab(root, "http://localhost:2283")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "appdata", "paperless", "consume"); s.Consume != want || s.ImmichURL != "http://localhost:2283" || s.ImmichKey != "kept-key" {
		t.Errorf("%+v, want papers in %s", s, want)
	}
	if dropin.NeedsKey(root) {
		t.Error("asks for the key it has")
	}
	if _, err := dropin.ForHomelab(t.TempDir(), ""); err == nil {
		t.Error("a folder that is no homelab has places")
	}
}

// A key pasted for Immich is kept in .env, for this account only, and only once Immich has taken it.
func TestImmichsKeyIsKeptOnceTaken(t *testing.T) {
	const good = "GOODgoodGOODgoodGOODgoodGOODgood1234"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != good {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"permissions":["asset.upload"]}`)
	}))
	defer srv.Close()
	root, _ := clitest.RepoCopy(t, "TZ=UTC")
	for _, bad := range []struct{ url, key, why string }{
		{"", good, "Immich isn't running"},
		{srv.URL, "unknownunknownunknownunknownunknown", "doesn't know that key"},
	} {
		if err := dropin.KeepKey(context.Background(), root, bad.url, bad.key); err == nil || !strings.Contains(err.Error(), bad.why) {
			t.Errorf("%q: %v", bad.why, err)
		}
		if !dropin.NeedsKey(root) {
			t.Fatal("a key Immich didn't take is kept")
		}
	}
	if err := dropin.KeepKey(context.Background(), root, srv.URL, " "+good+"\n"); err != nil {
		t.Fatal(err)
	}
	env, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil || !strings.Contains(string(env), dropin.KeyName+"="+good) || !strings.Contains(string(env), "TZ=UTC") || dropin.NeedsKey(root) {
		t.Errorf("not kept beside the rest: %v", err)
	}
}
