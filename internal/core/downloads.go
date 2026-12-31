package core

import (
	"context"
	"os"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// downloadApps are the media apps the Downloads card reads: with none of
// them installed, there is no card.
var downloadApps = []string{"sonarr", "radarr", "lidarr", "seerr", "seerrng", "chaptarrng", "qbittorrent", "sabnzbd"}

// Downloads is Status's Downloads card (arr item 6): what the media apps
// have on the way, in plain words, and how full the media drive is.
func Downloads(ctx context.Context, root string) (downloads.Card, error) {
	c, err := Catalog(root)
	if err != nil {
		return downloads.Card{}, err
	}
	_, containers, err := Containers(ctx)
	if err != nil {
		return downloads.Card{}, err
	}
	report := detect.Analyze(c, containers)
	installed := slices.ContainsFunc(downloadApps, func(id string) bool { st, _ := report.State(id); return st != detect.NotInstalled })
	if !installed {
		return downloads.Card{}, nil
	}
	env := Env(root)
	home, _ := os.UserHomeDir()
	running := func(id string) bool { st, _ := report.State(id); return st == detect.Running }
	apps := wiring.AppsFrom(c, running, env, home)
	return downloads.Read(ctx, apps, env, true, diskspace.Check(MediaDrives(root, home, env)), time.Now()), nil
}

// MediaDrives are the drives the Downloads card watches: the media and
// downloads folders' (the same drive is read once by diskspace.Check).
func MediaDrives(root, home string, env map[string]string) []diskspace.Location {
	var drives []diskspace.Location
	for _, l := range diskspace.Locations(root, home, env) {
		if l.Name == "media" || l.Name == "downloads" {
			drives = append(drives, l)
		}
	}
	return drives
}

// DownloadsPrivate is whether qBittorrent's downloads leave only through
// the VPN (wiring.Privacy), for Setup and qBittorrent's page.
func DownloadsPrivate(ctx context.Context, root string) (wiring.Privacy, error) {
	c, err := Catalog(root)
	if err != nil {
		return wiring.Privacy{}, err
	}
	_, containers, err := Containers(ctx)
	if err != nil {
		return wiring.Privacy{}, err
	}
	home, _ := os.UserHomeDir()
	return wiring.New(c, containers, Env(root), home).Privacy(ctx), nil
}

// SearchSites is whether Prowlarr has a search site that works (arr-loop
// item 5), for Setup.
func SearchSites(ctx context.Context, root string) (wiring.SearchSites, error) {
	c, err := Catalog(root)
	if err != nil {
		return wiring.SearchSites{}, err
	}
	_, containers, err := Containers(ctx)
	if err != nil {
		return wiring.SearchSites{}, err
	}
	home, _ := os.UserHomeDir()
	return wiring.New(c, containers, Env(root), home).SearchSites(ctx), nil
}

// The steps of Setup that the download apps are asked about.
const (
	privateStep = "downloads-private"
	sitesStep   = "search-sites"
)

// askPrivate is Setup's Downloads are private: asked now, or what was known
// to be wrong while the apps rest.
func askPrivate(ctx context.Context, root string) setup.Asked {
	p, err := DownloadsPrivate(ctx, root)
	if err != nil {
		return setup.Remember(root, privateStep, setup.Asked{})
	}
	// The compose file says which network it has, running or not.
	if c, err := Catalog(root); err == nil && !p.Read {
		if q, ok := c.Get("qbittorrent"); ok && q.NetworkMode != "service:"+catalog.VPNApp {
			p = wiring.Privacy{Read: true, Said: wiring.OwnNetwork}
		}
	}
	// The VPN stopped under a qBittorrent that runs is about now, so it is
	// never noted; at rest, or stopped by a person, it is nothing to judge by.
	if p.VPNOff && !stopped.Load(stopped.Path(root)).Has(catalog.VPNApp) {
		return privateAsked(p)
	}
	p.Read = p.Read && !p.VPNOff
	return setup.Remember(root, privateStep, privateAsked(p))
}

func privateAsked(p wiring.Privacy) setup.Asked {
	return setup.Asked{Read: p.Read, Done: p.Private, Said: p.Said, Wire: p.Fix == "wire",
		Passing: p.Said == wiring.OwnNetwork} // read from the compose file each time, never from a note
}

// askSites is Setup's search sites, the same way.
func askSites(ctx context.Context, root string) setup.Asked {
	s, err := SearchSites(ctx, root)
	if err != nil {
		return setup.Remember(root, sitesStep, setup.Asked{})
	}
	return setup.Remember(root, sitesStep, sitesAsked(s))
}

func sitesAsked(s wiring.SearchSites) setup.Asked {
	a := setup.Asked{Read: s.Read, Done: s.Working > 0, Said: s.Said, Open: s.Open}
	switch {
	case a.Done:
		a.Title = "A search site works"
	case s.On > 0: // Prowlarr tries them again by itself
		a.Title, a.Passing = "Search sites don't answer", true
	case s.Off:
		a.Title = "Search sites are off"
	default:
		a.Title = "No search sites yet"
	}
	return a
}

// NoteBeforeRest notes what the download apps about to rest say of their
// steps in Setup, so what is wrong is still said while they do. One that
// doesn't answer leaves the note as it was.
func NoteBeforeRest(ctx context.Context, root string, apps map[string]wiring.App, env map[string]string, resting []string) {
	w := &wiring.Wirer{Apps: apps, Env: env}
	if slices.Contains(resting, "qbittorrent") {
		p := w.Privacy(ctx)
		p.Read = p.Read && !p.VPNOff
		setup.Remember(root, privateStep, privateAsked(p))
	}
	if slices.Contains(resting, "prowlarr") {
		setup.Remember(root, sitesStep, sitesAsked(w.SearchSites(ctx)))
	}
}
