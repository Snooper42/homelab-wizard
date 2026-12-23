package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// LinksView is Decypharr's page's Links card: homelab links --json as it is
// (its versioned contract).
type LinksView struct {
	Installed bool          `json:"installed"`
	Links     *links.Status `json:"links,omitempty"`
}

// Links reads how Decypharr's link files stand (homelab links --json). It
// only reads, so the phone and the web page could have it too; for now it
// is this window's, beside Decypharr's page.
func (a *App) Links() (LinksView, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "links").Output()
	if err != nil {
		return LinksView{}, fmt.Errorf("the links: %w", err)
	}
	return linksView(out)
}

// linksView is the "links" line of homelab links --json.
func linksView(out []byte) (LinksView, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string    `json:"type"`
			Data LinksView `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "links" {
			return l.Data, nil
		}
	}
	return LinksView{}, errors.New("the links' status was empty")
}

// BestVersions is how links best stands (homelab links best --status --json):
// on or off, what it's looking for, and what arrived lately.
func (a *App) BestVersions() (wiring.BestData, error) { return a.best("--status") }

// SetBestVersions turns it on or off. Only from this window: it steers
// Seerr, and what the libraries' links are swapped for.
func (a *App) SetBestVersions(on bool) (wiring.BestData, error) {
	return a.best(map[bool]string{true: "--on", false: "--off"}[on])
}

func (a *App) best(flag string) (wiring.BestData, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "links", "best", flag).Output()
	return bestView(out, err)
}

// bestView is the "links-best" line of its --json, or what its "error" line says.
func bestView(out []byte, failed error) (wiring.BestData, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) != nil {
			continue
		}
		var d wiring.BestData
		var e struct {
			Message string `json:"message"`
		}
		switch {
		case l.Type == "links-best" && failed == nil && json.Unmarshal(l.Data, &d) == nil:
			return d, nil
		case l.Type == "error" && json.Unmarshal(l.Data, &e) == nil && e.Message != "":
			return d, errors.New(e.Message)
		}
	}
	return wiring.BestData{}, errors.New("the best versions' status was empty")
}
