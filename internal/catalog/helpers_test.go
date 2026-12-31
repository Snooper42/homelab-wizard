package catalog

import (
	"path/filepath"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/compose"
)

// A helper another app here still needs stays, as does one from another
// project or with a page of its own.
func TestHelpersLeftAreOnlyTheOnesNobodyNeeds(t *testing.T) {
	one, two := &compose.File{Name: "one"}, &compose.File{Name: "two"}
	app := func(f *compose.File, id string, internal bool, needs ...string) *App {
		return &App{Service: &compose.Service{ID: id, File: f, DependsOn: needs, Meta: compose.Meta{Internal: internal}}}
	}
	c := &Catalog{byID: map[string]*App{}}
	for _, a := range []*App{
		app(one, "photos", false, "photos-db", "cache", "vpn", "viewer"), app(one, "photos-db", true, "disk"), app(one, "disk", true),
		app(one, "cache", true), app(one, "notes", false, "cache"), app(one, "viewer", false), app(two, "vpn", true),
	} {
		c.byID[a.ID] = a
	}
	ids := func(removed string, here ...string) (out string) {
		for _, a := range c.HelpersLeft([]string{removed}, here) {
			out += a.ID + " "
		}
		return out
	}
	all := []string{"photos", "photos-db", "disk", "cache", "notes", "viewer", "vpn"}
	if got := ids("photos", all...); got != "photos-db disk " {
		t.Errorf("with notes here: %q", got)
	}
	if got := ids("photos", "photos", "photos-db", "disk", "cache", "viewer", "vpn"); got != "photos-db cache disk " {
		t.Errorf("without notes: %q", got)
	}
	// The database's own container is gone, and what only it needed is still there.
	if got := ids("photos", "disk", "cache", "notes"); got != "disk " {
		t.Errorf("behind a part that is gone: %q", got)
	}
	if got := ids("notes", all...); got != "" {
		t.Errorf("photos still needs the cache: %q", got)
	}
}

// Immich's machine learning, which no app lists, goes with the stack's last app, and not before.
func TestAStacksUnlistedHelperGoesWithItsLastApp(t *testing.T) {
	dir := filepath.Join("r", "stacks", "photos")
	f := &compose.File{Name: "photos", Dir: dir, Path: filepath.Join(dir, "compose.yaml")}
	c := &Catalog{byID: map[string]*App{}}
	for id, needs := range map[string][]string{"server": {"db"}, "maps": nil, "db": nil, "learning": nil, "cron": {"db"}} {
		c.byID[id] = &App{Service: &compose.Service{ID: id, File: f, DependsOn: needs, Meta: compose.Meta{Internal: id != "server" && id != "maps"}}}
	}
	here := []string{"server", "maps", "db", "learning", "cron"}
	if got := c.HelpersLeft([]string{"server"}, here); len(got) != 0 {
		t.Errorf("maps still runs, and the cron job reads the database: %v", got)
	}
	if got := c.HelpersLeft([]string{"server", "maps"}, here); len(got) != 3 {
		t.Errorf("left up for nobody: %v", got)
	}
	if !c.Helps("learning", "server") || !c.Helps("db", "server") || c.Helps("db", "maps") || c.Helps("maps", "server") {
		t.Error("which helpers come back with which app")
	}
}
