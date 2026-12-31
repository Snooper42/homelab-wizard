package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// A pause from a phone goes to AdGuard Home with its end, and the record says whose phone it was. What isn't a
// number of minutes, or isn't one of the three, reaches AdGuard Home not at all.
func TestPauseAdBlockingFromAPhone(t *testing.T) {
	var sent []string
	paused := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b struct {
				Enabled  bool
				Duration int64
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			paused = !b.Enabled
			raw, _ := json.Marshal(b)
			sent = append(sent, r.URL.Path+string(raw))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"protection_enabled": !paused, "protection_disabled_duration": map[bool]int{true: 300000}[paused]})
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	clitest.FakeDocker(t, adguardRunning())
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t, "ADGUARD_PASSWORD=x", "ADGUARD_PORT="+u.Port())
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	m := h.ServeCmd().ServedMethods()["PauseAdBlocking"]
	ctx := companion.WithCaller(context.Background(), companion.Device{ID: "a1", Name: "Sam's iPhone", CanChange: true})
	for _, bad := range []string{``, `null`, `"5"`, `5.5`, `7`, `-5`} {
		args := []json.RawMessage{}
		if bad != "" {
			args = append(args, json.RawMessage(bad))
		}
		if _, _, err := m.Call(ctx, args); err == nil {
			t.Errorf("paused for %q", bad)
		}
	}
	if len(sent) != 0 {
		t.Fatalf("AdGuard Home was told %v", sent)
	}
	if _, _, err := m.Call(ctx, []json.RawMessage{json.RawMessage(`5`)}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != `/control/protection{"Enabled":false,"Duration":300000}` {
		t.Errorf("AdGuard Home was told %v", sent)
	}
	done, err := history.List(root, history.Filter{App: "adguard-home"})
	if err != nil || len(done) != 1 || done[0].Who != "Sam's iPhone" || done[0].Text != "Paused ad blocking for 5 minutes" {
		t.Errorf("the record: %+v, %v", done, err)
	}
}
