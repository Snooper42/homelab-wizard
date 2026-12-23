package people

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Home is how a member keeps their own Homelab: the same on each of their
// phones, so it is kept here and not in a browser.
type Home struct {
	// Order is their apps' ids in the order they put them, and Hidden the
	// ones they took off their Home.
	Order  []string `json:"order,omitempty"`
	Hidden []string `json:"hidden,omitempty"`
	// Start is the page theirs opens on: HomeStarts.
	Start string `json:"start,omitempty"`
	// Colour is their accent (#rrggbb), "" for the homelab's own.
	Colour string `json:"colour,omitempty"`
	// Look is light or dark, "" as the phone is.
	Look string `json:"look,omitempty"`
}

// HomeStarts are the pages a member's Homelab can open on ("" is Home).
var HomeStarts = []string{"", "library", "finances"}

var (
	colour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	appID  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// maxHomeApps is more apps than any homelab has.
const maxHomeApps = 200

// Check says what is wrong with a Home a phone sent.
func (h Home) Check() error {
	for _, list := range [][]string{h.Order, h.Hidden} {
		if len(list) > maxHomeApps {
			return errors.New("too many apps")
		}
		if slices.ContainsFunc(list, func(id string) bool { return !appID.MatchString(id) }) {
			return errors.New("that is not an app")
		}
	}
	switch {
	case !slices.Contains(HomeStarts, h.Start):
		return errors.New("that is not a page to start on")
	case h.Colour != "" && !colour.MatchString(h.Colour):
		return errors.New("a colour is # and six digits")
	case h.Look != "" && h.Look != "light" && h.Look != "dark":
		return errors.New("a look is light, dark, or as the phone is")
	}
	return nil
}

func homePath(root, username string) string {
	return filepath.Join(MemberRoot(root, username), "data", "home.json")
}

// LoadHome is a member's Home; one never kept, or a file that can't be
// read, is the usual one.
func LoadHome(root, username string) Home {
	var h Home
	if !Valid(username) {
		return h
	}
	data, err := os.ReadFile(homePath(root, username))
	if err != nil || json.Unmarshal(data, &h) != nil || h.Check() != nil {
		return Home{}
	}
	return h
}

// SaveHome keeps a member's Home, whole.
func SaveHome(root, username string, h Home) error {
	if !Valid(username) {
		return errors.New("that is not a username")
	}
	if err := h.Check(); err != nil {
		return err
	}
	path := homePath(root, username)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return lockedfile.Write(path, append(data, '\n'), 0o600)
}
