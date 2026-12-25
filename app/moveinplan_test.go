package main

import "testing"

// The sheet's rows come from the movein-plan line, whatever else the command said; an empty list stays a list, and a
// command that said nothing is an error, never "no apps".
func TestMoveInPlanReadsItsLine(t *testing.T) {
	p, err := moveInPlan([]byte("{\"schema\":1,\"type\":\"title\"}\n{\"schema\":1,\"type\":\"movein-plan\",\"data\":{\"apps\":[{\"id\":\"sonarr\",\"name\":\"Sonarr\",\"from\":[\"tv\"],\"ready\":false,\"why\":[\"no\"]}],\"others\":[\"bot\"]}}\n"))
	if err != nil || len(p.Apps) != 1 || p.Apps[0].ID != "sonarr" || p.Apps[0].Ready || len(p.Others) != 1 {
		t.Errorf("%+v %v", p, err)
	}
	if p, err := moveInPlan([]byte("{\"schema\":1,\"type\":\"movein-plan\",\"data\":{}}")); err != nil || p.Apps == nil {
		t.Errorf("none: %+v %v", p, err)
	}
	if _, err := moveInPlan([]byte("Move in\n")); err == nil {
		t.Error("nothing read, and no error")
	}
}
