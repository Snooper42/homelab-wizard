package main

import "testing"

// The sheet's rows come from the cleanup-plan line, whatever else the command said; an empty list stays a list, and a
// command that said no plan is an error, not an empty sheet (which would read as nothing to remove).
func TestCleanupPlanReadsItsLine(t *testing.T) {
	p, err := cleanupPlan([]byte("{\"schema\":1,\"type\":\"title\"}\n{\"schema\":1,\"type\":\"cleanup-plan\",\"data\":{\"containers\":[{\"name\":\"decypharr\",\"image\":\"cy01/blackhole:latest\",\"app\":\"decypharr\",\"appName\":\"Decypharr\"}]}}\n"))
	if err != nil || len(p.Containers) != 1 || p.Containers[0].Image != "cy01/blackhole:latest" || p.Containers[0].AppName != "Decypharr" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := cleanupPlan([]byte("{\"schema\":1,\"type\":\"cleanup-plan\",\"data\":{}}")); err != nil || p.Containers == nil {
		t.Fatalf("an empty list stays a list: %+v %v", p, err)
	}
	if _, err := cleanupPlan([]byte("{\"schema\":1,\"type\":\"error\",\"data\":{\"message\":\"x\"}}\n")); err == nil {
		t.Fatal("no plan line should be an error")
	}
}
