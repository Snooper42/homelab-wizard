package maccheck

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
)

// linksProtected is whether Decypharr checks each link before it plays, as its own settings say.
func linksProtected(_ context.Context, m *Machine) Result {
	c, up := m.App("decypharr")
	if !up {
		return notInstalled
	}
	set, err := decypharrconf.ReadLinks(mounted(c, "/app"))
	switch {
	case err != nil:
		return cantTell("Decypharr's settings can't be read")
	case !set.Checked:
		return no("protected: no")
	}
	return ok("protected: yes")
}
