package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// TestHistoryRecordsWhatWasDone (unison-handoff.md section 4, item 4): a
// restart from this computer, and from a phone (its own process, named by
// HOMELAB_ACTOR as runSelf sets it), each read back as a line with who did
// it; homelab history shows them.
func TestHistoryRecordsWhatWasDone(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr", Running: true, Project: "homelab_media_automation", Service: "sonarr"},
	})
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "restart", "sonarr"); code != 0 {
		t.Fatalf("restart (exit %d):\n%s", code, out)
	}
	t.Setenv(cli.ActorEnv, "Sam's iPhone")
	if out, code := homelabCmd(t, root, "", "stop", "sonarr"); code != 0 {
		t.Fatalf("stop (exit %d):\n%s", code, out)
	}
	got, err := history.List(root, history.Filter{})
	if err != nil || len(got) != 2 {
		t.Fatalf("history: %+v %v", got, err)
	}
	if got[0].Text != "Stopped Sonarr" || got[0].Who != "Sam's iPhone" || got[0].App != "sonarr" ||
		got[1].Text != "Restarted Sonarr" || got[1].Who != history.ThisComputer {
		t.Fatalf("history: %+v", got)
	}
	t.Setenv(cli.ActorEnv, "")
	out, code := homelabCmd(t, root, "", "history", "--app", "sonarr")
	if code != 0 || !strings.Contains(out, "Stopped Sonarr  (Sam's iPhone)") || !strings.Contains(out, "Restarted Sonarr  (this computer)") {
		t.Fatalf("homelab history (exit %d):\n%s", code, out)
	}
}

// A phone's settings are named, never their values; its History is
// redacted; a member's Finances are never recorded.
func TestHistoryFromAPhone(t *testing.T) {
	clitest.FakeDocker(t, nil)
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t, "NTFY_PUBLISH_TOKEN=tk_supersecretvalue123")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := companion.WithCaller(context.Background(), companion.Device{ID: "a1", Name: "Sam's iPhone", CanChange: true})
	if cli.WhoAsked(ctx) != "Sam's iPhone" || cli.WhoAsked(context.Background()) != history.ThisComputer {
		t.Fatal("who asked")
	}
	methods := h.serveCmd().PhoneMethods()
	arg, _ := json.Marshal(map[string]string{"QUIET_HOURS": "23-7"})
	if _, _, err := methods["SaveSettings"].Call(ctx, []json.RawMessage{arg}); err != nil {
		t.Fatal(err)
	}
	got, _ := history.List(root, history.Filter{})
	if len(got) != 1 || got[0].Text != "Changed settings: QUIET_HOURS" || got[0].Who != "Sam's iPhone" || strings.Contains(got[0].Text, "23-7") {
		t.Fatalf("settings: %+v", got)
	}
	h.RecordFinances(root+"/members/sam", "Sam's iPhone", "Changed the Finances plan")
	h.RecordFinances(root, "Sam's iPhone", "Changed Finances' transactions")
	if got, _ := history.List(root, history.Filter{Search: "Finances"}); len(got) != 1 || got[0].Text != "Changed Finances' transactions" {
		t.Fatalf("Finances: %+v", got)
	}
	// What a phone reads has no secret in it, whatever a line carried.
	h.Record("restart", "ntfy", history.ThisComputer, "Restarted ntfy with tk_supersecretvalue123")
	v, _, err := methods["History"].Call(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	read, _ := json.Marshal(v)
	if strings.Contains(string(read), "supersecretvalue") || !strings.Contains(string(read), "Restarted ntfy") {
		t.Fatalf("the phone's History: %s", read)
	}
	if m := methods["History"]; m.Change || m.Member {
		t.Fatalf("History is the owner's phones', to look at: %+v", m)
	}
	// Home's Lately says what the day brought, as the phone's History: redacted, and never the settings.
	h.Record("heal", "navidrome", history.Watchdog, "Restarted Navidrome: it said tk_supersecretvalue123")
	v, _, err = methods["Lately"].Call(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	read, _ = json.Marshal(v)
	if s := string(read); strings.Contains(s, "supersecretvalue") || !strings.Contains(s, "Restarted Navidrome") || strings.Contains(s, "QUIET_HOURS") {
		t.Fatalf("the phone's Lately: %s", read)
	}
	if m := methods["Lately"]; m.Change || m.Member {
		t.Fatalf("Lately is the owner's phones', to look at: %+v", m)
	}
	// A wall screen, which anyone walking past can read, doesn't get either.
	wall := companion.WithCaller(context.Background(), companion.Device{ID: "w1", Name: "Kitchen", Kiosk: true})
	if v, _, err := methods["History"].Call(wall, nil); err == nil {
		t.Fatalf("a wall screen read what was done: %v", v)
	}
	if v, _, err := methods["Lately"].Call(wall, nil); err == nil {
		t.Fatalf("a wall screen read Lately: %v", v)
	}
}
