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
	// Player is the homelab's own, which plays them without Decypharr.
	Player *Player `json:"player,omitempty"`
}

// Player is how the homelab's own player stands (homelab links stream --json; a versioned contract: add fields only).
type Player struct {
	On      bool   `json:"on"`
	Running bool   `json:"running"`
	Address string `json:"address,omitempty"` // where the household's players reach it
	// Links is how many of the library's links it plays. Not read unless it is on.
	Links int `json:"links"`
	// Lost is how many of those it can't play: at its address, and not signed with its secret.
	Lost int `json:"lost"`
	// Able is whether it can be turned on: Decypharr's here, with TorBox's key.
	Able bool `json:"able"`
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
