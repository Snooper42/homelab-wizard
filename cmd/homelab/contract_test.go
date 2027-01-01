package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/alertset"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

var updateContract = flag.Bool("update-contract", false, "write apple-client/Tests/Resources/CompanionContract.json")

// CompanionContract is what the iPhone app's tests read of the computer
// (apple-client/Tests/ContractTests.swift): the /api/me answer as this
// computer gives it, with every call it answers. A call added, renamed or
// removed here changes the file; the Swift tests then check the phone
// still decodes it and calls nothing the computer lacks.
type CompanionContract struct {
	Me companion.Me `json:"me"`
	// AlertLog is what the AlertLog call answers, in history.Alert's shape:
	// an alert snoozed from a phone, one cleared, and one about no check.
	AlertLog []history.Alert `json:"alertLog"`
	// AlertSettings is what AlertSettings and SetAlerts answer.
	AlertSettings alertset.View `json:"alertSettings"`
}

// sampleAlertSettings is a homelab as it comes, but for one kind in the daily summary and one device that hears less.
func sampleAlertSettings(t *testing.T) alertset.View {
	v := alertset.Read(t.TempDir(), nil, time.Time{})
	for i := range v.Kinds {
		v.Kinds[i].Choice.Summary = v.Kinds[i].ID == notify.KindUpdates
	}
	v.Devices = []alertset.Device{{ID: "a1b2c3", Name: "iPad", On: true, DeviceAlerts: companion.DeviceAlerts{Muted: []string{"weekly"}, Private: true}}}
	return v
}

// sampleAlertLog is AlertLog's sample, at fixed times so the file stays
// the same from run to run.
func sampleAlertLog() []history.Alert {
	at := func(s string) *time.Time { t, _ := time.Parse(time.RFC3339, s); return &t }
	return []history.Alert{
		{ID: 3, At: *at("2026-11-11T14:02:00Z"), Topic: "tunnel-watchdog", Title: "Homelab: something is down", Body: "crowdsec bouncer: no pull for 9 minutes", Priority: 4, Checks: []string{"crowdsec bouncer"}, SnoozedUntil: at("2026-11-11T15:02:00Z"), SnoozedBy: "Phone"},
		{ID: 2, At: *at("2026-11-11T03:10:00Z"), Topic: "tunnel-watchdog", Title: "Homelab: something is down", Body: "vikunja: not answering", Priority: 4, Checks: []string{"vikunja"}, ClearedAt: at("2026-11-11T03:40:00Z")},
		{ID: 1, At: *at("2026-11-09T04:00:00Z"), Topic: "watchtower", Title: "Homelab: an update was rolled back", Body: "Navidrome"},
	}
}

// The file the iPhone app's tests read is what the computer answers today
// (go test ./cmd/homelab -run TestCompanionContract -update-contract writes it).
func TestCompanionContract(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{})
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	store := companion.NewStore(filepath.Join(t.TempDir(), "phones.json"))
	s := &companion.Server{Store: store, Methods: h.ServeCmd().ServedMethods(), Version: "1.2.3"}
	me := s.MeFor(companion.Device{ID: "a1b2c3", Name: "Phone", CanChange: true, Finances: companion.FinancesEdit})
	if me.Computer == nil || !slices.Contains(me.Computer.Methods, "Status") {
		t.Fatalf("the computer says it can do: %+v", me.Computer)
	}
	want, _ := json.MarshalIndent(CompanionContract{Me: me, AlertLog: sampleAlertLog(), AlertSettings: sampleAlertSettings(t)}, "", "  ")
	want = append(want, '\n')
	path := filepath.Join("..", "..", "apple-client", "Tests", "Resources", "CompanionContract.json")
	if *updateContract {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("apple-client/Tests/Resources/CompanionContract.json is out of date: go test ./cmd/homelab -run TestCompanionContract -update-contract (%v)", err)
	}
}

// Every call a phone may make is named in docs/Parity.md, the map of what
// each device can do, so a new phone call can't go unmapped: name it there
// (in backticks) in the row of the feature it serves.
func TestParityNamesEveryPhoneCall(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{})
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "Parity.md"))
	if err != nil {
		t.Fatalf("docs/Parity.md, the map of what each device can do: %v", err)
	}
	var missing []string
	for name := range h.ServeCmd().PhoneMethods() {
		if !bytes.Contains(doc, []byte("`"+name+"`")) {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		t.Errorf("docs/Parity.md doesn't name these phone calls (in backticks, in the row of the feature each serves): %s", strings.Join(missing, ", "))
	}
}
