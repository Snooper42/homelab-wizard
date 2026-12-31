package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/carecmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
)

// A check that never ends is cut short and said so, and the rest of the report still comes.
func TestReportCutsShortWhatTakesTooLong(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"}})
	root, _ := clitest.RepoCopy(t, "DUPLICATI_PASSPHRASE=Zq7passphraseNotToLeak1234")
	was := carecmd.ReportPart
	carecmd.ReportPart = time.Nanosecond
	t.Cleanup(func() { carecmd.ReportPart = was })
	out, code := homelabCmd(t, root, "", "report", "--stdout")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{"===== doctor =====", "cut short: it took too long", "===== settings", "DUPLICATI_PASSPHRASE: set"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "Zq7passphrase") {
		t.Error("a secret leaked into the report")
	}
}

// What was asked for and watched is the household's: a report, sent to a helper, holds no title from the record of alerts.
func TestReportCarriesNoTitleFromTheAlerts(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	history.RecordAlert(root, history.Alert{Topic: "tunnel-watchdog", Title: "Ready to watch", Body: "Zorblax Returns (1996)", Priority: 3})
	if kept, err := history.AlertsIn(root, 10); err != nil || len(kept) != 1 || kept[0].Body != "Zorblax Returns (1996)" {
		t.Fatalf("the record holds %+v, %v", kept, err)
	}
	out, code := homelabCmd(t, root, "", "report", "--stdout")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if strings.Contains(out, "Zorblax") {
		t.Error("the report holds the title")
	}
}
