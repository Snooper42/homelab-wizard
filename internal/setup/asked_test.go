package setup

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

// The download apps rest by day (the owner's Home, Dec 30: "2 left" with both
// steps done): a step nobody can answer for is left out, unless it was last
// known to be wrong.
func TestAStepWhoseAppRests(t *testing.T) {
	root := t.TempDir()
	var private, sites Asked
	in := Inputs{Env: map[string]string{}, Host: host.For("darwin"), Probe: fakeProbe{},
		Status:  &api.Status{Apps: []api.AppStatus{{ID: "qbittorrent", State: "stopped"}, {ID: "prowlarr", State: "stopped"}}},
		Private: func() Asked { return Remember(root, "downloads-private", private) },
		Sites:   func() Asked { return Remember(root, "search-sites", sites) }}
	find := func(id string) *Step {
		for _, s := range Steps(context.Background(), in) {
			if s.ID == id {
				return &s
			}
		}
		return nil
	}

	// At rest, never asked: neither left to do nor said to be done.
	if p, s := find("downloads-private"), find("search-sites"); p != nil || s != nil {
		t.Fatalf("judged with nothing read: %+v %+v", p, s)
	}

	// Asked, and wrong: to do, and still so once they rest, with no button that needs them up.
	private = Asked{Read: true, Said: "Not tied to the VPN.", Wire: true}
	sites = Asked{Read: true, Title: "No search sites yet", Said: "None.", Open: "http://localhost:9696/"}
	if p := find("downloads-private"); p == nil || p.State != "todo" || p.Detail != "Not tied to the VPN." || len(p.Run) != 1 {
		t.Fatalf("not private: %+v", p)
	}
	if s := find("search-sites"); s == nil || s.State != "todo" || s.Open == "" {
		t.Fatalf("no sites: %+v", s)
	}
	private, sites = Asked{Said: "qBittorrent isn't running."}, Asked{}
	if p := find("downloads-private"); p == nil || p.State != "todo" || p.Detail != "When qBittorrent last ran: Not tied to the VPN." || p.Run != nil {
		t.Fatalf("a known failure at rest: %+v", p)
	}
	if s := find("search-sites"); s == nil || s.State != "todo" || s.Title != "No search sites yet" || s.Open != "" {
		t.Fatalf("no sites, at rest: %+v", s)
	}

	// Put right: done while they say so, and gone, not done, at rest.
	private, sites = Asked{Read: true, Done: true}, Asked{Read: true, Done: true, Title: "A search site works"}
	if p, s := find("downloads-private"), find("search-sites"); p == nil || p.State != "done" || s == nil || s.State != "done" {
		t.Fatalf("put right: %+v %+v", p, s)
	}
	private, sites = Asked{}, Asked{}
	if p, s := find("downloads-private"), find("search-sites"); p != nil || s != nil {
		t.Fatalf("a pass was kept: %+v %+v", p, s)
	}

	// Blocked a while: to do now, not hours later at rest.
	sites = Asked{Read: true, Passing: true, Title: "Search sites don't answer", Said: "Blocked."}
	if s := find("search-sites"); s == nil || s.State != "todo" || s.Title != "Search sites don't answer" {
		t.Fatalf("blocked: %+v", s)
	}
	sites = Asked{}
	if s := find("search-sites"); s != nil {
		t.Fatalf("blocked, still said at rest: %+v", s)
	}
}

// The note sits beside the steps marked by hand and loses none of them.
func TestRememberKeepsTheRest(t *testing.T) {
	root := t.TempDir()
	if err := MarkDone(root, "alerts", true); err != nil {
		t.Fatal(err)
	}
	Remember(root, "search-sites", Asked{Read: true, Title: "No search sites yet", Said: "None."})
	if !LoadDone(root)["alerts"] || !Remember(root, "search-sites", Asked{}).Kept {
		t.Fatal("a mark or the note was lost")
	}
	b, err := os.ReadFile(donePath(root))
	if err != nil || strings.Contains(string(b), "wire") {
		t.Fatalf("%s %v", b, err)
	}
}
