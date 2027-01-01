package tapadd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Heard is how the Shortcut got on with the key it has now: what the steps to set it up wait for. It is
// data/finance-tap.json, and names no shop, card or amount.
type Heard struct {
	// At is when it last got through, Added when that last added a purchase.
	At    time.Time `json:"at,omitzero"`
	Added time.Time `json:"added,omitzero"`
	// Problem is why what it sent last wasn't added.
	Problem string `json:"problem,omitempty"`
}

func heardPath(root string) string { return filepath.Join(root, "data", "finance-tap.json") }

func loadHeard(root string) Heard {
	var h Heard
	if data, err := os.ReadFile(heardPath(root)); err == nil {
		_ = json.Unmarshal(data, &h)
	}
	return h
}

// note keeps that the Shortcut got through. It never fails the purchase: at worst the steps go on waiting.
func note(root string, now time.Time, added bool, problem string) {
	_ = lockedfile.Update(heardPath(root), 0o600, func(old []byte) ([]byte, bool) {
		var h Heard
		_ = json.Unmarshal(old, &h)
		h.At, h.Problem = now.UTC(), problem
		if added {
			h.Added = h.At
		}
		data, _ := json.MarshalIndent(h, "", "  ")
		return append(data, '\n'), true
	})
}

// forget is for a new key, or none: nothing got through with it yet.
func forget(root string) { _ = os.Remove(heardPath(root)) }
