package crowdsec

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// AlertsCommand prints the last week's local alerts as JSON (the community
// blocklist's are left out).
var AlertsCommand = []string{"cscli", "alerts", "list", "-o", "json", "--since", "168h", "--limit", "0"}

// Attack is one CrowdSec alert: an address that tripped a scenario.
type Attack struct {
	Scenario string    `json:"scenario"` // e.g. http-probing, without the crowdsecurity/ prefix
	IP       string    `json:"ip"`
	Country  string    `json:"country,omitempty"` // two letters
	Network  string    `json:"network,omitempty"` // the address's AS name
	When     time.Time `json:"when"`
	Banned   bool      `json:"banned"` // a ban on it is still in force
}

// Protection is what the app shows about CrowdSec: whether bans reach the
// proxy, and what it caught this week.
type Protection struct {
	Enforced  bool     `json:"enforced"`
	Bouncer   string   `json:"bouncer"`   // Verdict's message
	Week      int      `json:"week"`      // alerts in the last 7 days
	BannedNow int      `json:"bannedNow"` // addresses with a ban in force
	Recent    []Attack `json:"recent"`    // newest first, at most MaxRecent
	// Today is what it stopped since midnight, newest first, at most
	// MaxToday; TodayCount is all of them, for "and 12 more".
	Today      []Attack `json:"today"`
	TodayCount int      `json:"todayCount"`
	// TodayGroups is today's stops since the last Clear (Cleared), each kind from each place once, newest first:
	// every one of them counted, not only the first MaxToday.
	TodayGroups []Group   `json:"todayGroups"`
	Cleared     time.Time `json:"cleared,omitzero"`
}

// MaxRecent is how many attacks Protection lists.
const MaxRecent = 5

// MaxToday is how many of today's attacks the proxy's page lists.
const MaxToday = 50

type alert struct {
	Scenario  string `json:"scenario"`
	CreatedAt string `json:"created_at"`
	Source    struct {
		IP     string `json:"ip"`
		Value  string `json:"value"`
		Cn     string `json:"cn"`
		AsName string `json:"as_name"`
	} `json:"source"`
	Decisions []struct {
		Type     string `json:"type"`
		Duration string `json:"duration"` // time left; negative once expired
		Value    string `json:"value"`
	} `json:"decisions"`
}

// ParseAlerts reads `cscli alerts list -o json`, newest first.
func ParseAlerts(out []byte) ([]Attack, error) {
	var list []alert
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	attacks := make([]Attack, 0, len(list))
	for _, a := range list {
		at := Attack{
			Scenario: strings.TrimPrefix(a.Scenario, "crowdsecurity/"),
			IP:       a.Source.IP,
			Country:  a.Source.Cn,
			Network:  a.Source.AsName,
		}
		if at.IP == "" {
			at.IP = a.Source.Value // a range, or a manual decision's value
		}
		at.When, _ = time.Parse(time.RFC3339, a.CreatedAt)
		for _, d := range a.Decisions {
			if left, err := time.ParseDuration(d.Duration); err == nil && left > 0 && d.Type == "ban" {
				at.Banned = true
			}
		}
		attacks = append(attacks, at)
	}
	sort.SliceStable(attacks, func(i, j int) bool { return attacks[i].When.After(attacks[j].When) })
	return attacks, nil
}

// Read asks CrowdSec for the bouncer and the week's alerts. exec runs a
// command inside the CrowdSec container.
func Read(ctx context.Context, exec func(ctx context.Context, args ...string) ([]byte, error), now time.Time) (Protection, error) {
	return ReadSince(ctx, exec, now, time.Time{})
}

// ReadSince is Read, with today's groups only from cleared on (the household's last Clear).
func ReadSince(ctx context.Context, exec func(ctx context.Context, args ...string) ([]byte, error), now, cleared time.Time) (Protection, error) {
	p := Protection{Recent: []Attack{}, Today: []Attack{}, TodayGroups: []Group{}}
	out, err := exec(ctx, ListCommand...)
	if err != nil && len(out) == 0 {
		return p, err
	}
	p.Enforced, p.Bouncer = Verdict(out, now)
	out, err = exec(ctx, AlertsCommand...)
	if err != nil && len(out) == 0 {
		return p, err
	}
	attacks, err := ParseAlerts(out)
	if err != nil {
		return p, err
	}
	banned := map[string]bool{}
	for _, a := range attacks {
		if a.Banned {
			banned[a.IP] = true
		}
	}
	p.Week, p.BannedNow = len(attacks), len(banned)
	p.Recent = attacks[:min(len(attacks), MaxRecent)]
	p.Today, p.TodayCount = Since(attacks, midnight(now))
	from := midnight(now)
	if cleared.After(from) {
		from, p.Cleared = cleared, cleared
	}
	n := 0
	for n < len(attacks) && (attacks[n].When.After(from) || (p.Cleared.IsZero() && attacks[n].When.Equal(from))) {
		n++
	}
	p.TodayGroups = Groups(attacks[:n])
	return p, nil
}

// Since is the attacks at or after from (they are newest first), at most
// MaxToday, and how many there were in all.
func Since(attacks []Attack, from time.Time) ([]Attack, int) {
	n := 0
	for n < len(attacks) && !attacks[n].When.Before(from) {
		n++
	}
	return attacks[:min(n, MaxToday)], n
}

// midnight is the start of now's day, where now is.
func midnight(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location())
}
