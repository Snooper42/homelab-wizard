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
