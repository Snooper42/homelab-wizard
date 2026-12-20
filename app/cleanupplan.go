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

// CleanupPlan reads which old containers Remove old containers would remove (homelab cleanup --json): the sheet's
// rows, and read again after Remove, to say which went. It only reads.
func (a *App) CleanupPlan() (api.CleanupPlan, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "cleanup").Output()
	if err != nil {
		return api.CleanupPlan{}, fmt.Errorf("what Remove old containers would do: %w", err)
	}
	return cleanupPlan(out)
}

// cleanupPlan is the "cleanup-plan" line of homelab cleanup --json.
func cleanupPlan(out []byte) (api.CleanupPlan, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string          `json:"type"`
			Data api.CleanupPlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "cleanup-plan" {
			if l.Data.Containers == nil {
				l.Data.Containers = []api.CleanupContainer{}
			}
			return l.Data, nil
		}
	}
	return api.CleanupPlan{}, errors.New("Remove old containers said nothing")
}
