package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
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
	Player    *links.Player `json:"player,omitempty"`
}

// Links reads how Decypharr's link files stand (homelab links --json).
func (a *App) Links() (LinksView, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "links").Output()
	if err != nil {
		return LinksView{}, fmt.Errorf("the links: %w", err)
	}
	v, err := links.ReadView(out)
	return LinksView(v), err
}

// PlayerFilms is the library's links a few words name, and with none the ones the homelab plays itself (homelab links
// stream --find).
func (a *App) PlayerFilms(words string) (links.Films, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "links", "stream", "--find="+words).Output()
	if err != nil {
		return links.Films{}, fmt.Errorf("the links: %w", err)
	}
	return links.ReadFilms(out)
}

// BestVersions is how links best stands (homelab links best --status --json):
// on or off, what it's looking for, and what arrived lately.
func (a *App) BestVersions() (wiring.BestData, error) { return a.best("--status") }

// LookAgain has it look now for all that's missing (homelab links best --again).
func (a *App) LookAgain() (wiring.BestData, error) { return a.best("--again") }

// SetBestVersions turns it on or off.
func (a *App) SetBestVersions(on bool) (wiring.BestData, error) {
	return a.best(map[bool]string{true: "--on", false: "--off"}[on])
}

func (a *App) best(flag string) (wiring.BestData, error) {
	return a.bestLinks(time.Minute, "best", flag)
}

func (a *App) bestLinks(most time.Duration, args ...string) (wiring.BestData, error) {
	ctx, cancel := context.WithTimeout(a.ctx, most)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, append([]string{"--json", "links"}, args...)...).Output()
	return bestView(out, err)
}

// FreeUpSpace has these shows' episodes on the drive become TorBox links (homelab links space --start), a season at a
// time. It, Stop and the recycle bin are only for someone at this computer (companion.OnlyOnHost).
func (a *App) FreeUpSpace(shows []int) (wiring.BestData, error) {
	ids := make([]string, len(shows))
	for i, id := range shows {
		ids[i] = strconv.Itoa(id)
	}
	if len(ids) == 0 {
		return wiring.BestData{}, errors.New("choose a show first")
	}
	return a.bestLinks(time.Minute, "space", "--start", strings.Join(ids, ","))
}

// StopFreeUpSpace stops it: what is a link by now stays one.
func (a *App) StopFreeUpSpace() (wiring.BestData, error) {
	return a.bestLinks(time.Minute, "space", "--stop")
}

// EmptyRecycleBin deletes what Sonarr's recycle bin holds, for good.
func (a *App) EmptyRecycleBin() (wiring.BestData, error) {
	return a.bestLinks(10*time.Minute, "space", "empty", "--apply")
}

// bestView is the "links-best" line of its --json, or what its "error" line says.
func bestView(out []byte, failed error) (wiring.BestData, error) {
	return wiring.ReadBest(out, failed)
}
