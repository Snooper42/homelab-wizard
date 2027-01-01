// Package links is how Decypharr's link files stand: what the homelab's
// weekly check found (check.go: how many play, how many TorBox dropped, how
// many were fetched again), and, from Decypharr's own API (v2.7,
// pkg/server), what TorBox is still getting and what it couldn't.
//
// Read only reads; Check, with apply, has Decypharr fetch again a few that
// TorBox dropped.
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

	Playing    int `json:"playing"`    // TorBox has them, at the last check
	Broken     int `json:"broken"`     // TorBox no longer has them, at the last check
	Refetching int `json:"refetching"` // being fetched again since the last check
	Fetching   int `json:"fetching"`   // TorBox is still getting them
	Failed     int `json:"failed"`     // TorBox gave up on them

	// CheckOn is whether the weekly check can run (both keys are set).
	CheckOn   bool       `json:"checkOn"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"` // when the last check ran
	NextCheck *time.Time `json:"nextCheck,omitempty"`
	// Held is why the last check fetched none again (the guard), in words.
	Held string `json:"held,omitempty"`
	// Unprotected is why Decypharr doesn't check links before they play yet, when that is some of the links, in words.
	Unprotected string `json:"unprotected,omitempty"`

	// Words is the state in two or three words (Playing, 3 broken).
	Words string `json:"words"`
	// Warn is whether Words wants a look (yellow); false when all is well.
	Warn bool `json:"warn"`
}

// ErrNoToken: .env has no DECYPHARR_API_TOKEN to ask Decypharr with.
var ErrNoToken = errors.New("no Decypharr sign-in token in Sign-in details")

// Read asks Decypharr at base (its address from this machine) with its
// sign-in token what TorBox is getting, beside last, the last check (nil
// before the first). A Decypharr that doesn't answer is a Status with
// Reached false and the reason, not an error: the page says it in words.
func Read(ctx context.Context, client *http.Client, base, token string, last *Report, checkOn bool, next time.Time) Status {
	st := Status{CheckOn: checkOn}
	if !next.IsZero() {
		st.NextCheck = &next
	}
	if last != nil {
		at := last.CheckedAt
		st.CheckedAt = &at
		st.Playing, st.Broken, st.Refetching, st.Held = last.Playing, last.Broken, last.Refetched, last.Held
		if last.Renewing(time.Now()) {
			st.Refetching = st.Broken
		}
	}
	if token == "" {
		st.Problem = ErrNoToken.Error()
		st.Words, st.Warn = Words(st)
		return st
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	for i, state := range []string{"downloading", "error"} {
		var page struct {
			Total int `json:"total"`
		}
		if err := get(ctx, client, base, token, "/api/torrents?state="+state+"&limit=1", &page); err != nil {
			st.Problem = err.Error()
			st.Words, st.Warn = Words(st)
			return st
		}
		if i == 0 {
			st.Fetching = page.Total
		} else {
			st.Failed = page.Total
		}
	}
	st.Reached = true
	st.Words, st.Warn = Words(st)
	return st
}

func get(ctx context.Context, client *http.Client, base, token, path string, out any) error {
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
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errors.New("Decypharr turned down the sign-in token in Sign-in details")
	case resp.StatusCode/100 != 2:
		return fmt.Errorf("Decypharr answered %s", resp.Status)
	}
	return json.Unmarshal(data, out)
}

// Words is the state in two or three words, and whether it wants a look:
// what's wrong first (held, broken, failed), then what's moving (fetching
// again, on its way), then all is well.
func Words(st Status) (string, bool) {
	switch {
	case !st.Reached && st.Problem == ErrNoToken.Error():
		return "No sign-in token", true
	case !st.Reached:
		return "Not answering", true
	case st.Held != "":
		return "Check held", true
	case st.Broken > st.Refetching:
		return count(st.Broken-st.Refetching, "broken", "broken"), true
	case st.Failed > 0:
		return count(st.Failed, "failed", "failed"), true
	case !st.CheckOn:
		return "Not checked", true
	case st.Refetching > 0:
		return count(st.Refetching, "fetching again", "fetching again"), false
	case st.Fetching > 0:
		return count(st.Fetching, "on its way", "on their way"), false
	case st.CheckedAt == nil:
		return "Not checked yet", false
	case st.Playing == 0:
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

// NextCheck is when the check next runs: at CheckHour in the computer's
// time zone, on Sunday, or every day where homelab links best renews what
// is gone (Checker.Renew): nobody then waits a week for a title to play.
func NextCheck(now time.Time, daily bool) time.Time {
	slot := time.Date(now.Year(), now.Month(), now.Day(), CheckHour, 0, 0, 0, now.Location())
	for !slot.After(now) || !daily && slot.Weekday() != time.Sunday {
		slot = slot.AddDate(0, 0, 1)
	}
	return slot
}

// CheckHour is when the check runs: 05:00, after the night's
// backup (03:30) and updates (04:00), before the household plays.
const CheckHour = 5

// Due is whether the check runs now: past its last time, this week's
// Sunday 05:00 or the day's, and none since.
func Due(now, last time.Time, daily bool) bool {
	days := 7
	if daily {
		days = 1
	}
	slot := NextCheck(now, daily).AddDate(0, 0, -days)
	return !now.Before(slot) && last.Before(slot)
}
