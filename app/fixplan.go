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

// FixPlan reads what Fix it would do (homelab fix --json): the Fix it sheet's rows, and read again after Fix these,
// which were fixed. It only reads.
func (a *App) FixPlan() (api.FixPlan, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "fix").Output()
	if err != nil {
		return api.FixPlan{}, fmt.Errorf("what Fix it would do: %w", err)
	}
	return fixPlan(out)
}

// fixPlan is the "fix" line of homelab fix --json.
func fixPlan(out []byte) (api.FixPlan, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string      `json:"type"`
			Data api.FixPlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "fix" {
			if l.Data.Items == nil {
				l.Data.Items = []api.FixItem{}
			}
			return l.Data, nil
		}
	}
	return api.FixPlan{}, errors.New("Fix it said nothing")
}
