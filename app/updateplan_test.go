package main

import "testing"

// The sheet's rows come from the update-plan line, whatever else the command said; empty lists stay lists (the page
// counts them), and a command that said no plan is an error, not an empty sheet.
func TestUpdatePlanReadsItsLine(t *testing.T) {
	p, err := updatePlan([]byte("{\"schema\":1,\"type\":\"title\"}\n{\"schema\":1,\"type\":\"update-plan\",\"data\":{\"apps\":[{\"id\":\"immich\",\"name\":\"Immich\",\"news\":\"new\",\"running\":\"v3.4.3\",\"newest\":\"v4.0.0\",\"releases\":1}],\"held\":[{\"id\":\"sonarr\",\"name\":\"Sonarr\"}]}}\n"))
	if err != nil || len(p.Apps) != 1 || p.Apps[0].Newest != "v4.0.0" || p.Apps[0].News != "new" || len(p.Held) != 1 || p.Held[0].Name != "Sonarr" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := updatePlan([]byte("{\"schema\":1,\"type\":\"update-plan\",\"data\":{}}")); err != nil || p.Apps == nil || p.Held == nil {
		t.Fatalf("empty lists stay lists: %+v %v", p, err)
	}
	if _, err := updatePlan([]byte("{\"schema\":1,\"type\":\"error\",\"data\":{\"message\":\"x\"}}\n")); err == nil {
		t.Fatal("no plan line should be an error")
	}
}
