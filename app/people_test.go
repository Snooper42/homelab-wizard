package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The way into Pocket ID is read from homelab sso signin's own line; when
// there is none, its reason is what the window says.
func TestWayIn(t *testing.T) {
	got, err := wayIn([]byte("{\"type\":\"log\",\"data\":{}}\n{\"type\":\"sso-signin\",\"data\":{\"link\":\"https://id.example.test/lc/x\",\"username\":\"sam\"}}\n"), nil)
	if err != nil || got.Link != "https://id.example.test/lc/x" || got.Username != "sam" {
		t.Fatalf("%+v %v", got, err)
	}
	failed := &exec.ExitError{Stderr: []byte("error: Pocket ID isn't running\n")}
	if got, err := wayIn(nil, failed); err == nil || !strings.Contains(err.Error(), "isn't running") || got.Link != "" {
		t.Errorf("a failure: %+v %v", got, err)
	}
	if _, err := wayIn([]byte("{\"type\":\"sso-signin\",\"data\":{}}\nnot json"), nil); err == nil {
		t.Error("an answer with no link passed for one")
	}
}
