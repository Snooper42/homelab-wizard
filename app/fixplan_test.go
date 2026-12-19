package main

import "testing"

// The sheet's rows come from homelab fix --json's "fix" line, whatever else is printed around it; none is an error.
func TestFixPlanReadsItsLine(t *testing.T) {
	p, err := fixPlan([]byte("{\"schema\":1,\"type\":\"title\"}\n{\"schema\":1,\"type\":\"fix\",\"data\":{\"runtime\":true,\"items\":[{\"kind\":\"changed\",\"apps\":[{\"id\":\"prowlarr\",\"name\":\"Prowlarr\"}]}]}}\n"))
	if err != nil || !p.Runtime || len(p.Items) != 1 || p.Items[0].Apps[0].Name != "Prowlarr" {
		t.Fatalf("%+v, %v", p, err)
	}
	if p, err := fixPlan([]byte("{\"schema\":1,\"type\":\"fix\",\"data\":{\"runtime\":true}}")); err != nil || p.Items == nil || len(p.Items) != 0 {
		t.Fatalf("nothing to fix: %+v, %v", p, err)
	}
	if _, err := fixPlan([]byte("oops")); err == nil {
		t.Fatal("no fix line read as a plan")
	}
}
