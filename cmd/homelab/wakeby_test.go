package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Only what homelab itself put to sleep is woken by its address, at the port its settings give it; what a person
// stopped stays stopped, whoever opens it.
func TestOnlyWhatSleepsIsWokenByItsAddress(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nBIND_IP=127.0.0.1\nSTIRLING_PDF_PORT=18095\n")
	_ = f.Close()
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := setStopped(stopped.Path(root), stopped.Record{
		"stirling-pdf":        {Since: now, Why: asleep.Why},
		"moneymatter-backend": {Since: now, Why: asleep.Why}, // a part: its app is the one opened
		"radarr":              {Since: now, Why: mediacmd.WhyTidy},
		"qbittorrent":         {Since: now, Why: mediacmd.WhyTidy}, // its port may be Gluetun's
		"kiwix":               {Since: now},
	}); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range h.JobsCmd().Sleepers()() {
		got[a.ID] = a.Name + " " + a.Addr
	}
	if len(got) != 2 || got["stirling-pdf"] != "Stirling PDF 127.0.0.1:18095" || got["radarr"] != "Radarr 127.0.0.1:7878" {
		t.Errorf("%v", got)
	}
}
