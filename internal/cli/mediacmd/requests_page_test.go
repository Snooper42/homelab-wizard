package mediacmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/requests"
)

// Asked for on Library's page while Seerr was down, and the app closed since: the agent's minute hands it on.
func TestTheAgentHandsOnWhatThePageKept(t *testing.T) {
	now := time.Now()
	h, _, minute := requestsHome(t, now)
	if err := os.MkdirAll(filepath.Join(h.Root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	kept := `{"items":{"movies-275":{"kind":"movies","id":275,"title":"Fargo","at":"2026-12-31T06:00:00Z"}}}`
	if err := os.WriteFile(filepath.Join(h.Root, "data", "asked.json"), []byte(kept), 0o600); err != nil {
		t.Fatal(err)
	}
	if !requests.Waiting(h.Root) {
		t.Fatal("nothing waits")
	}
	minute(true, now)
	if requests.Waiting(h.Root) {
		t.Error("it still waits after the agent's minute")
	}
}
