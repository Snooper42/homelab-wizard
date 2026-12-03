package crowdsec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// sampleAlerts is cscli alerts list -o json as CrowdSec prints it: an
// expired probe, an active virtual-patching ban, and the runbook's manual
// ban test.
const sampleAlerts = `[
 {"id": 3, "scenario": "crowdsecurity/vpatch-CVE-2017-9841", "created_at": "2026-10-11T06:50:00Z",
  "source": {"ip": "203.0.113.7", "cn": "NL", "as_name": "Example Hosting", "scope": "Ip", "value": "203.0.113.7"},
  "decisions": [{"type": "ban", "duration": "3h12m4s", "value": "203.0.113.7", "origin": "crowdsec"}]},
 {"id": 1, "scenario": "crowdsecurity/http-probing", "created_at": "2026-10-09T22:10:00Z",
  "source": {"ip": "198.51.100.4", "cn": "US", "as_name": "Example Cloud", "scope": "Ip", "value": "198.51.100.4"},
  "decisions": [{"type": "ban", "duration": "-30h1m2s", "value": "198.51.100.4", "origin": "crowdsec"}]},
 {"id": 2, "scenario": "manual 'ban' from 'localhost'", "created_at": "2026-10-10T12:00:00Z",
  "source": {"scope": "Ip", "value": "10.0.0.42"},
  "decisions": [{"type": "ban", "duration": "-20h", "value": "10.0.0.42", "origin": "cscli"}]}
]`

func TestParseAlerts(t *testing.T) {
	attacks, err := ParseAlerts([]byte(sampleAlerts))
	if err != nil {
		t.Fatal(err)
	}
	if len(attacks) != 3 {
		t.Fatalf("got %d attacks", len(attacks))
	}
	first := attacks[0]
	if first.Scenario != "vpatch-CVE-2017-9841" || first.IP != "203.0.113.7" || first.Country != "NL" || first.Network != "Example Hosting" || !first.Banned {
		t.Errorf("newest = %+v", first)
	}
	if attacks[1].IP != "10.0.0.42" || attacks[1].Banned || attacks[2].Scenario != "http-probing" || attacks[2].Banned {
		t.Errorf("order or bans wrong: %+v", attacks)
	}
	if empty, err := ParseAlerts([]byte("[]\n")); err != nil || len(empty) != 0 {
		t.Errorf("no alerts: %v %v", empty, err)
	}
}

func TestRead(t *testing.T) {
	now := time.Date(2026, 10, 11, 7, 0, 0, 0, time.UTC)
	exec := func(_ context.Context, args ...string) ([]byte, error) {
		switch strings.Join(args[:2], " ") {
		case "cscli bouncers":
			return []byte(`[{"name":"nginx_proxy_manager","revoked":false,"last_pull":"2026-10-11T06:59:52Z"}]`), nil
		case "cscli alerts":
			return []byte(sampleAlerts), nil
		}
		return nil, errors.New("unexpected " + strings.Join(args, " "))
	}
	p, err := Read(context.Background(), exec, now)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Enforced || p.Week != 3 || p.BannedNow != 1 || len(p.Recent) != 3 || !strings.Contains(p.Bouncer, "8 seconds ago") {
		t.Errorf("protection = %+v", p)
	}
	// Today, from midnight: only the virtual-patching ban of 06:50.
	if p.TodayCount != 1 || len(p.Today) != 1 || p.Today[0].IP != "203.0.113.7" {
		t.Errorf("today = %d %+v", p.TodayCount, p.Today)
	}
	down := func(context.Context, ...string) ([]byte, error) { return nil, errors.New("container not running") }
	if _, err := Read(context.Background(), down, now); err == nil {
		t.Error("an unreachable CrowdSec should be an error")
	}
}

// Since takes the newest attacks back to a time, at most MaxToday of them,
// and counts them all.
func TestSince(t *testing.T) {
	from := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	at := func(h int) Attack { return Attack{IP: "198.51.100.1", When: from.Add(time.Duration(h) * time.Hour)} }
	many := make([]Attack, 0, MaxToday+12)
	for i := 0; i < MaxToday+12; i++ {
		many = append(many, at(23))
	}
	for _, c := range []struct {
		name         string
		attacks      []Attack
		shown, count int
	}{
		{"none", nil, 0, 0},
		{"all yesterday", []Attack{at(-1), at(-5)}, 0, 0},
		{"some today", []Attack{at(9), at(0), at(-1)}, 2, 2},
		{"at midnight counts", []Attack{at(0)}, 1, 1},
		{"more than shown", append(many, at(-2)), MaxToday, MaxToday + 12},
	} {
		got, n := Since(c.attacks, from)
		if len(got) != c.shown || n != c.count {
			t.Errorf("%s: shown %d of %d, want %d of %d", c.name, len(got), n, c.shown, c.count)
		}
	}
}

func TestMidnight(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	now := time.Date(2026, 11, 5, 0, 30, 0, 0, ny) // 05:30 UTC: still the 5th where it is
	if m := midnight(now); !m.Equal(time.Date(2026, 11, 5, 0, 0, 0, 0, ny)) {
		t.Errorf("midnight = %v", m)
	}
}

// The owner, Dec 3: 309 "Suspicious requests" in a column, one row each. Today's stops of one kind from one place are
// one group, every one counted (not only the first MaxToday), newest group first, banned if any is; after a Clear,
// only what came since, on every screen.
func TestTodayGroups(t *testing.T) {
	now := time.Date(2026, 12, 3, 14, 30, 0, 0, time.UTC)
	var list []map[string]any
	at := func(min int) string { return now.Add(-time.Duration(min) * time.Minute).Format(time.RFC3339) }
	for i := 0; i < 300; i++ { // the AppSec body-size stops, from the Docker gateway
		list = append(list, map[string]any{"scenario": "crowdsecurity/appsec-native", "created_at": at(20 + i%60), "source": map[string]any{"ip": "192.168.107.1"}})
	}
	for i, ip := range []string{"203.0.113.1", "203.0.113.2", "203.0.113.3", "203.0.113.4", "203.0.113.5", "203.0.113.6"} {
		list = append(list, map[string]any{"scenario": "crowdsecurity/http-probing", "created_at": at(5 + i), "source": map[string]any{"ip": ip, "cn": "NL", "as_name": "Example Hosting"}})
	}
	list = append(list, map[string]any{"scenario": "crowdsecurity/http-probing", "created_at": at(200), "source": map[string]any{"ip": "198.51.100.9", "cn": "US", "as_name": "Other"},
		"decisions": []map[string]any{{"type": "ban", "duration": "3h", "value": "198.51.100.9"}}})
	list = append(list, map[string]any{"scenario": "crowdsecurity/http-probing", "created_at": now.Add(-20 * time.Hour).Format(time.RFC3339), "source": map[string]any{"ip": "198.51.100.10", "cn": "US", "as_name": "Other"}})
	alerts, _ := json.Marshal(list)
	exec := func(_ context.Context, args ...string) ([]byte, error) {
		if args[1] == "alerts" {
			return alerts, nil
		}
		return []byte(`[]`), nil
	}
	p, err := ReadSince(context.Background(), exec, now, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.TodayGroups) != 3 {
		t.Fatalf("groups: %+v", p.TodayGroups)
	}
	probe, gate, us := p.TodayGroups[0], p.TodayGroups[1], p.TodayGroups[2]
	if probe.Scenario != "http-probing" || probe.Count != 6 || len(probe.IPs) != MaxGroupIPs || probe.Country != "NL" || !probe.Last.Equal(now.Add(-5*time.Minute)) {
		t.Errorf("the probing group: %+v", probe)
	}
	if gate.Scenario != "appsec-native" || gate.Count != 300 || len(gate.IPs) != 1 || gate.Banned {
		t.Errorf("the gateway's 300: %+v", gate)
	}
	if us.Count != 1 || !us.Banned {
		t.Errorf("a banned one keeps its ban: %+v", us)
	}
	if p.TodayCount != 307 {
		t.Errorf("today: %d", p.TodayCount)
	}
	p, _ = ReadSince(context.Background(), exec, now, now.Add(-11*time.Minute))
	if len(p.TodayGroups) != 1 || p.TodayGroups[0].Count != 6 || p.Cleared.IsZero() {
		t.Errorf("after a Clear 11 minutes ago: %+v", p.TodayGroups)
	}
	// A Clear yesterday is today's midnight anyway.
	p, _ = ReadSince(context.Background(), exec, now, now.Add(-30*time.Hour))
	if len(p.TodayGroups) != 3 || !p.Cleared.IsZero() {
		t.Errorf("a Clear from yesterday: %d groups, cleared %v", len(p.TodayGroups), p.Cleared)
	}
}

func TestClearedKeptWholeAndPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "crowdsec-cleared.json")
	if !LoadCleared(path).IsZero() {
		t.Error("cleared before any Clear")
	}
	at := time.Date(2026, 12, 3, 14, 15, 0, 0, time.UTC)
	if err := SaveCleared(path, at); err != nil {
		t.Fatal(err)
	}
	if got := LoadCleared(path); !got.Equal(at) {
		t.Errorf("read back %v", got)
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("kept %v", st.Mode().Perm())
	}
}
