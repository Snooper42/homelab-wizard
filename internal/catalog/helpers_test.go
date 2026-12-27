package catalog

import (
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
	if got := ids("notes", all...); got != "" {
		t.Errorf("photos still needs the cache: %q", got)
	}
}
