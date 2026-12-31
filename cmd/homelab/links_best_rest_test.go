package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// While Radarr rests, what is missing is still listed, with the night as its next look; a round leaves it alone, and
// Look now starts Radarr for it.
func TestLinksBestWhileTheAppsRest(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Project: "homelab_media_automation", Service: "radarr"},
	})
	root, _ := clitest.RepoCopy(t, "TORBOX_API_KEY=tkey", "DECYPHARR_PORT=1")
	now := time.Now()
	if err := (media.Record{ArrResting: true, ArrStopped: []string{"radarr"}, ArrRested: now}).Save(root); err != nil {
		t.Fatal(err)
	}
	if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
		r["radarr"] = stopped.Stop{Since: now.UTC(), Why: mediacmd.WhyTidy}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	at := wiring.BestPath(root)
	b := wiring.LoadBest(at)
	b.On, b.Read["radarr"] = true, now.Add(-time.Hour)
	b.Titles["film-7"] = wiring.BestTry{App: "radarr", Name: "Film", Looks: 6, Next: now.Add(-time.Minute), Why: wiring.WhyNone}
	if err := wiring.SaveBest(at, b); err != nil {
		t.Fatal(err)
	}

	out, code := homelabCmd(t, root, "", "--json", "links", "best", "--status")
	var line struct {
		Data linkscmd.BestData `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &line); err != nil || code != 0 || line.Data.Status == nil || len(line.Data.Status.Waiting) != 1 {
		t.Fatalf("the status (exit %d): %s", code, out)
	}
	if next := line.Data.Status.Waiting[0].Next; next.Before(now) || next.After(now.Add(25*time.Hour)) {
		t.Errorf("its next look is said to be %v", next)
	}

	homelabCmd(t, root, "", "links", "best") // Decypharr doesn't answer here: only what is kept matters
	if kept := wiring.LoadBest(at).Titles["film-7"]; kept.Looks != 6 || strings.Contains(clitest.ReadCalls(t, calls), "start radarr") {
		t.Fatalf("after a round at rest: %+v", kept)
	}
	if out, code := homelabCmd(t, root, "", "links", "best", "--again"); code != 0 {
		t.Fatalf("look now (exit %d): %s", code, out)
	}
	homelabCmd(t, root, "", "links", "best")
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start radarr") || media.LoadRecord(root).ArrResting {
		t.Errorf("Look now didn't start Radarr:\n%s", log)
	}
	if kept := wiring.LoadBest(at).Titles["film-7"]; kept.Looks != 0 || kept.Name != "Film" {
		t.Errorf("not due now: %+v", kept)
	}
}
