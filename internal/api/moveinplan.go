package api

import (
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
)

// MoveInPlan is what moving in would do (homelab adopt --all --json): the
// Store's apps running outside the homelab, and the other containers, which stay.
type MoveInPlan struct {
	Apps   []MoveInApp `json:"apps"`
	Others []string    `json:"others"`
}

// MoveInApp is one of them: ready to move whole, or why it stays.
type MoveInApp struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	From  []string `json:"from"` // the containers it runs in now
	Ready bool     `json:"ready"`
	Why   []string `json:"why,omitempty"`
}

// MoveInIDs are the apps named in "a,b", each one the Store has: what a
// page may ask homelab adopt --all for.
func MoveInIDs(c *catalog.Catalog, list string) ([]string, error) {
	ids := strings.Split(list, ",")
	for _, id := range ids {
		if _, ok := c.Get(id); !ok {
			return nil, fmt.Errorf("unknown app %q", id)
		}
	}
	return ids, nil
}
