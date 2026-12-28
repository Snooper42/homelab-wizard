package links

import (
	"encoding/json"
	"errors"
	"strings"
)

// View is Decypharr's page's Links card: homelab links --json as it is (its versioned contract).
type View struct {
	Installed bool    `json:"installed"`
	Links     *Status `json:"links,omitempty"`
}

// ReadView is the "links" line of homelab links --json.
func ReadView(out []byte) (View, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string `json:"type"`
			Data View   `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "links" {
			return l.Data, nil
		}
	}
	return View{}, errors.New("the links' status was empty")
}
