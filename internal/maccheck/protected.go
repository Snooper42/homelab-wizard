package maccheck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
)

// linksProtected is whether Decypharr checks each link before it plays, as its own settings say, and else what homelab
// waits for before it turns that on (links file's record).
func linksProtected(_ context.Context, m *Machine) Result {
	c, up := m.App("decypharr")
	if !up {
		return notInstalled
	}
	set, err := decypharrconf.ReadLinks(mounted(c, "/app"))
	if err != nil {
		return cantTell("Decypharr's settings can't be read")
	}
	var rec struct {
		Wait string `json:"wait"`
		Left int    `json:"left"`
	}
	if b, err := os.ReadFile(filepath.Join(m.Root, "data", "links-signed.json")); err == nil {
		_ = json.Unmarshal(b, &rec) // unreadable: without why
	}
	some := func(one, more string) string {
		if rec.Left == 1 {
			return "1 link " + one
		}
		return strconv.Itoa(rec.Left) + " links " + more
	}
	why := ""
	switch rec.Wait {
	case "drive":
		why = "waiting for the drive"
	case "write":
		why = some("can't be written", "can't be written")
	case "kind":
		why = some("is of an old kind", "are of an old kind")
	case "jellyfin":
		why = "waiting for Jellyfin"
		if rec.Left > 0 {
			why += ", " + strconv.Itoa(rec.Left) + " left"
		}
	case "playing":
		why = "waiting until nothing plays"
	case "tomorrow":
		why = "a link didn't play, tried again in a day"
	}
	switch {
	case set.Checked && rec.Wait == "write": // those don't play now
		return no("protected: yes, but %s", why)
	case set.Checked:
		return ok("protected: yes")
	case why != "":
		return no("protected: no, %s", why)
	}
	return no("protected: no")
}
