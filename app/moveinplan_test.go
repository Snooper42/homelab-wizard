package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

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

// The sheets that ask first (Move apps in, Remove old containers, Fix it) read the command's own answer from this
// homelab's folder, and only read: none of them is ever asked to apply. A command that fails is an error, not an empty list.
func TestTheSheetsAskTheCommandAndOnlyRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for the command")
	}
	root := t.TempDir()
	says := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "homelab"), []byte("#!/bin/sh\necho \"$@\" >> asked\n"+body), 0o755); err != nil { //nolint:gosec // a script to run
			t.Fatal(err)
		}
	}
	a := &App{ctx: context.Background(), root: root}
	says(`case "$*" in
*adopt*) echo '{"type":"movein-plan","data":{"apps":[{"id":"komga","name":"Komga","from":["comics"],"ready":true}],"others":["bot"]}}';;
*cleanup*) echo '{"type":"cleanup-plan","data":{}}';;
*fix*) echo '{"type":"fix","data":{}}';;
esac
`)
	if p, err := a.MoveInPlan(); err != nil || len(p.Apps) != 1 || !p.Apps[0].Ready || p.Others[0] != "bot" {
		t.Errorf("move in: %+v %v", p, err)
	}
	if _, err := a.CleanupPlan(); err != nil {
		t.Errorf("cleanup: %v", err)
	}
	if p, err := a.FixPlan(); err != nil || p.Items == nil {
		t.Errorf("fix: %+v %v", p, err)
	}
	asked, _ := os.ReadFile(filepath.Join(root, "asked"))
	if !strings.Contains(string(asked), "--json adopt --all") || strings.Contains(string(asked), "--apply") {
		t.Errorf("asked: %s", asked)
	}
	says("exit 1\n")
	if _, err := a.MoveInPlan(); err == nil || !strings.Contains(err.Error(), "can move in") {
		t.Errorf("a failed move-in plan: %v", err)
	}
	if _, err := a.CleanupPlan(); err == nil {
		t.Error("a failed cleanup plan is no error")
	}
	if _, err := a.FixPlan(); err == nil {
		t.Error("a failed fix plan is no error")
	}
}
