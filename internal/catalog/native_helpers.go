package catalog

import (
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/compose"
)

// TurnedOn reports whether the setting key says on.
func TurnedOn(lookup compose.Lookup, key string) bool {
	v, _ := lookup(key)
	return strings.EqualFold(strings.TrimSpace(v), "on")
}

// HelpersOn are the homelab's own helpers that are turned on, each on the port its setting says: what makes addresses
// asks for them, and nothing else knows of them.
func (c *Catalog) HelpersOn(lookup compose.Lookup) []*App {
	return c.helpersWhere(lookup, true)
}

// HelpersOff are those that are turned off: an address one had goes.
func (c *Catalog) HelpersOff(lookup compose.Lookup) []*App {
	return c.helpersWhere(lookup, false)
}

// Helper is one of them by its ID, on or off.
func (c *Catalog) Helper(id string, lookup compose.Lookup) (*App, bool) {
	for _, a := range c.helpers {
		if a.ID == id {
			return a.onPort(lookup), true
		}
	}
	return nil, false
}

func (c *Catalog) helpersWhere(lookup compose.Lookup, on bool) []*App {
	var out []*App
	for _, a := range c.helpers {
		if TurnedOn(lookup, a.native.On) == on {
			out = append(out, a.onPort(lookup))
		}
	}
	return out
}

// onPort is a helper with the port its setting says, its own when that says none a program may listen on.
func (a *App) onPort(lookup compose.Lookup) *App {
	v, _ := lookup(a.native.PortVar)
	port, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || port < 1024 || port > 65535 {
		return a
	}
	n, s := *a.native, *a.Service
	n.Port, s.Meta.Web.Port = port, port
	return &App{native: &n, Service: &s}
}
