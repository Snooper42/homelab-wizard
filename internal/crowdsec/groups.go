package crowdsec

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Group is today's stops of one kind from one place, as the proxy's page lists them (the owner, Dec 3: 309
// "Suspicious requests" in a column, one row each): the scenario, where from, how many, the last, and whether a ban
// on one of them is still in force.
type Group struct {
	Scenario string    `json:"scenario"`
	Country  string    `json:"country,omitempty"`
	Network  string    `json:"network,omitempty"`
	IPs      []string  `json:"ips"` // the addresses, at most MaxGroupIPs, newest first
	Count    int       `json:"count"`
	Last     time.Time `json:"last"`
	Banned   bool      `json:"banned"`
}

// MaxGroupIPs is how many of a group's addresses it names (its tooltip).
const MaxGroupIPs = 5

// Groups gathers attacks (newest first) of the same scenario, country and network, newest group first.
func Groups(attacks []Attack) []Group {
	type key struct{ scenario, country, network string }
	at := map[key]int{}
	out := []Group{}
	for _, a := range attacks {
		k := key{a.Scenario, a.Country, a.Network}
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, Group{Scenario: a.Scenario, Country: a.Country, Network: a.Network, IPs: []string{}, Last: a.When})
		}
		g := &out[i]
		g.Count++
		g.Banned = g.Banned || a.Banned
		if a.When.After(g.Last) {
			g.Last = a.When
		}
		if a.IP != "" && len(g.IPs) < MaxGroupIPs && !contains(g.IPs, a.IP) {
			g.IPs = append(g.IPs, a.IP)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ClearedPath is where Clear keeps when the household last cleared the list: one time for every screen (the app,
// the web page, a mirror), so what was seen stays cleared everywhere.
func ClearedPath(root string) string { return filepath.Join(root, "data", "crowdsec-cleared.json") }

// LoadCleared is when the list was last cleared; zero when never (or unreadable).
func LoadCleared(path string) time.Time {
	b, err := os.ReadFile(path) // #nosec G304 -- the homelab's own data folder
	if err != nil {
		return time.Time{}
	}
	var v struct {
		Cleared time.Time `json:"cleared"`
	}
	_ = json.Unmarshal(b, &v)
	return v.Cleared
}

// SaveCleared keeps when the list was cleared, whole or not at all.
func SaveCleared(path string, at time.Time) error {
	if at.IsZero() {
		return errors.New("no time to clear to")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]time.Time{"cleared": at.UTC()})
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
