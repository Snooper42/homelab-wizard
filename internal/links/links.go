// Package links is how Decypharr's link files stand, from its own API
// (v2.7, pkg/server): how many play, how many TorBox no longer has, what
// TorBox is still fetching, and when Decypharr last checked them all.
//
// It reads; it never changes anything. Connect apps (internal/wiring)
// turns on the weekly check and the fetching again of a dropped release.
package links

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Status is homelab links --json's data (a versioned contract: add fields
// only).
type Status struct {
	// Reached is whether Decypharr answered; Problem says why not, in words.
	Reached bool   `json:"reached"`
	Problem string `json:"problem,omitempty"`

	Playing    int `json:"playing"`    // TorBox has it
	Broken     int `json:"broken"`     // TorBox no longer has it
	Refetching int `json:"refetching"` // Sonarr or Radarr is fetching it again
	Unchecked  int `json:"unchecked"`  // not checked yet, or too long ago
	Fetching   int `json:"fetching"`   // TorBox is still getting it
	Failed     int `json:"failed"`     // TorBox gave up on it

	// CheckOn is whether Decypharr checks its links on a schedule.
	CheckOn   bool       `json:"checkOn"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"` // when the last check finished
	NextCheck *time.Time `json:"nextCheck,omitempty"`

	// Words is the state in two or three words (Playing, 3 broken).
	Words string `json:"words"`
	// Warn is whether Words wants a look (yellow); false when all is well.
	Warn bool `json:"warn"`
}

// ErrNoToken: .env has no DECYPHARR_API_TOKEN to ask Decypharr with.
var ErrNoToken = errors.New("no Decypharr sign-in token in Sign-in details")

type repairStatus struct {
	Enabled   bool       `json:"enabled"`
	NextRunAt *time.Time `json:"next_run_at"`
	LastRun   *struct {
		CompletedAt time.Time `json:"completed_at"`
	} `json:"last_run"`
	HealthCounts map[string]int `json:"health_counts"`
}

// Read asks Decypharr at base (its address from this machine) with its
// sign-in token. A Decypharr that doesn't answer is a Status with Reached
// false and the reason, not an error: the page says it in words.
func Read(ctx context.Context, client *http.Client, base, token string) Status {
	st := Status{}
	if token == "" {
		st.Problem = ErrNoToken.Error()
		st.Words, st.Warn = Words(st)
		return st
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	get := func(path string, out any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return errors.New("Decypharr isn't answering")
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			return errors.New("Decypharr turned down the sign-in token in Sign-in details")
		case resp.StatusCode/100 != 2:
			return fmt.Errorf("Decypharr answered %s", resp.Status)
		}
		return json.Unmarshal(data, out)
	}
	var rs repairStatus
	if err := get("/api/repair/status", &rs); err != nil {
		st.Problem = err.Error()
		st.Words, st.Warn = Words(st)
		return st
	}
	st.Reached = true
	st.CheckOn = rs.Enabled
	st.NextCheck = rs.NextRunAt
	if rs.LastRun != nil && !rs.LastRun.CompletedAt.IsZero() {
		t := rs.LastRun.CompletedAt
		st.CheckedAt = &t
	}
	c := rs.HealthCounts
	st.Playing, st.Broken, st.Refetching = c["healthy"], c["broken"], c["repairing"]
	st.Unchecked = c["unknown"] + c["stale"]
	for state, n := range map[string]*int{"downloading": &st.Fetching, "error": &st.Failed} {
		var page struct {
			Total int `json:"total"`
		}
		if err := get("/api/torrents?state="+state+"&limit=1", &page); err == nil {
			*n = page.Total
		}
	}
	st.Words, st.Warn = Words(st)
	return st
}

// Words is the state in two or three words, and whether it wants a look:
// what's wrong first (broken, failed), then what's moving (fetching
// again, fetching), then all is well.
func Words(st Status) (string, bool) {
	switch {
	case !st.Reached && st.Problem == ErrNoToken.Error():
		return "No sign-in token", true
	case !st.Reached:
		return "Not answering", true
	case st.Broken > 0:
		return count(st.Broken, "broken", "broken"), true
	case st.Failed > 0:
		return count(st.Failed, "failed", "failed"), true
	case !st.CheckOn:
		return "Not checked", true
	case st.Refetching > 0:
		return count(st.Refetching, "fetching again", "fetching again"), false
	case st.Fetching > 0:
		return count(st.Fetching, "on its way", "on their way"), false
	case st.Playing == 0 && st.Unchecked == 0:
		return "No links yet", false
	}
	return "Playing", false
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
