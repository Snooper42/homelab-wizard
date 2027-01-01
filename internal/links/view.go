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
	// Moving is whether the rest of the links are on their way to it, With how many still play through Decypharr, Stays
	// how many of those can't go, and Why that it stopped by itself.
	Moving bool   `json:"moving"`
	With   int    `json:"with"`
	Stays  int    `json:"stays"`
	Why    string `json:"why,omitempty"`
}

// Film is one of the library's links, and whether the homelab plays it itself.
type Film struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Own  bool   `json:"own"`
}

// Films is what homelab links stream --find --json answers (a versioned contract: add fields only).
type Films struct {
	Films []Film `json:"films"`
	More  int    `json:"more"` // beyond those
}

// ReadView is the "links" line of homelab links --json.
func ReadView(out []byte) (View, error) { return readLine[View](out, "links") }

// ReadFilms is the "links-films" line of homelab links stream --find --json.
func ReadFilms(out []byte) (Films, error) { return readLine[Films](out, "links-films") }

func readLine[T any](out []byte, kind string) (T, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string `json:"type"`
			Data T      `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == kind {
			return l.Data, nil
		}
	}
	var none T
	return none, errors.New("the links' status was empty")
}
