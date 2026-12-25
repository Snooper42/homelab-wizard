package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/core"
)

// MoveInPlan reads the apps already running here outside the homelab, and which can come along whole (homelab adopt
// --all --json): Move apps in's rows. It only reads.
func (a *App) MoveInPlan() (api.MoveInPlan, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "adopt", "--all").Output()
	if err != nil {
		return api.MoveInPlan{}, fmt.Errorf("which apps can move in: %w", err)
	}
	return moveInPlan(out)
}

// moveInPlan is the "movein-plan" line of homelab adopt --all --json.
func moveInPlan(out []byte) (api.MoveInPlan, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string         `json:"type"`
			Data api.MoveInPlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "movein-plan" {
			if l.Data.Apps == nil {
				l.Data.Apps = []api.MoveInApp{}
			}
			return l.Data, nil
		}
	}
	return api.MoveInPlan{}, errors.New("homelab adopt said nothing about which apps can move in")
}
