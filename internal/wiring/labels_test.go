package wiring

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Each link names its app and says itself in a few words, for Connect apps' list grouped by app (UI, Dec 18).
func TestDescribe(t *testing.T) {
	w := &Wirer{Apps: map[string]App{
		"sonarr": {ID: "sonarr", Name: "Sonarr"}, "prowlarr": {ID: "prowlarr", Name: "Prowlarr"}, "qbittorrent": {ID: "qbittorrent", Name: "qBittorrent"},
		"decypharr": {ID: "decypharr", Name: "Decypharr"}, "lidarr": {ID: "lidarr", Name: "Lidarr"}, "flaresolverr": {ID: "flaresolverr", Name: "FlareSolverr"},
	}}
	for text, want := range map[string][2]string{
		"Sonarr keeps its library in /tv":                           {"sonarr", "Library: /tv"},
		"Sonarr stops importing with under 50 GB free on the drive": {"sonarr", "Min free space: 50 GB"},
		"Prowlarr sends indexers to Sonarr":                         {"prowlarr", "Indexers to Sonarr"},
		"qBittorrent is the download client for Lidarr":             {"qbittorrent", "Download client for Lidarr"},
		"Decypharr is the first download client for Sonarr":         {"decypharr", "First download client for Sonarr"},
		"Decypharr's links open at http://mac.local:8282":           {"decypharr", "Links open at http://mac.local:8282"},
		"FlareSolverr is set up in Prowlarr":                        {"flaresolverr", "In Prowlarr"},
		"Sonarr leaves cleaned-up folders alone":                    {"sonarr", "Leaves cleaned-up folders alone"},
		"Something no app's name starts":                            {"", "Something no app's name starts"},
	} {
		l := Link{Text: text}
		w.describe(&l)
		if l.App != want[0] || l.Label != want[1] {
			t.Errorf("%q: app %q label %q, want %q %q", text, l.App, l.Label, want[0], want[1])
		}
	}
}

// A DroppedNeedle signed in by hand: its sign-in says which settings put it right, and the links after it are
// blocked by it, not failures of their own; nothing in a link is a setting's value.
func TestDroppedNeedleBlockedLinks(t *testing.T) {
	w, f, _, _ := needleWirer(t)
	f.users["admin"] = "made by hand"
	links := w.Apply(context.Background(), nil)
	var root Link
	blocked := 0
	for _, l := range links {
		if l.App != "droppedneedle" {
			continue
		}
		if strings.Contains(l.Text, "signs in") {
			root = l
			continue
		}
		if l.State == "failed" {
			if !l.Blocked {
				t.Errorf("%q failed for want of the sign-in, not blocked: %+v", l.Text, l)
			}
			blocked++
		}
	}
	if root.State != "manual" || root.Blocked || !slices.Equal(root.Settings, []string{"DROPPEDNEEDLE_PASSWORD", "DROPPEDNEEDLE_USER"}) || root.Label != "Sign-in" {
		t.Fatalf("the sign-in: %+v", root)
	}
	if blocked < 2 {
		t.Fatalf("only %d links blocked by the sign-in", blocked)
	}
	for _, l := range links {
		for _, v := range []string{w.Env["DROPPEDNEEDLE_PASSWORD"], w.Env["ARR_PASSWORD"]} {
			if v != "" && (strings.Contains(l.Detail, v) || strings.Contains(l.Text, v)) {
				t.Fatalf("a link carries a password: %+v", l)
			}
		}
	}
}

// A manual link done in the app by hand opens the app's own page; a planned list names apps and labels too.
func TestManualLinkOpensItsApp(t *testing.T) {
	w := &Wirer{Apps: map[string]App{"lazylibrarian": {ID: "lazylibrarian", Name: "LazyLibrarian", URL: "http://localhost:5299"}, "sonarr": {ID: "sonarr", Name: "Sonarr"}}, Env: map[string]string{"DOWNLOADS_ROOT": t.TempDir()}}
	var found bool
	for _, l := range w.Apply(context.Background(), nil) {
		if l.App == "lazylibrarian" && l.State == "manual" {
			found = true
			if l.Open != "http://localhost:5299" || l.Label != "Finished downloads: Library" {
				t.Fatalf("LazyLibrarian's step: %+v", l)
			}
		}
	}
	if !found {
		t.Fatal("no LazyLibrarian step")
	}
	for _, l := range w.Plan() {
		if l.App == "" || l.Label == "" {
			t.Errorf("a planned link without its app or label: %+v", l)
		}
	}
}
