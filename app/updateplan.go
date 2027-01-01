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

// UpdatePlan reads what Update apps would update and what each update brings (homelab update --all --json): the
// sheet's rows, and read again after Update all, which moved on. It only reads.
func (a *App) UpdatePlan() (api.UpdatePlan, error) { return a.readUpdates("--all") }

// AppUpdatePlan is UpdatePlan for one app, held or not: its page's Check for an update.
func (a *App) AppUpdatePlan(id string) (api.UpdatePlan, error) {
	if err := a.container(id); err != nil {
		return api.UpdatePlan{}, err
	}
	return a.readUpdates(id, "--check")
}

func (a *App) readUpdates(args ...string) (api.UpdatePlan, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, append([]string{"--json", "update"}, args...)...).Output()
	if err != nil {
		return api.UpdatePlan{}, fmt.Errorf("what Update apps would do: %w", err)
	}
	return updatePlan(out)
}

// updatePlan is the "update-plan" line of homelab update --all --json.
func updatePlan(out []byte) (api.UpdatePlan, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string         `json:"type"`
			Data api.UpdatePlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "update-plan" {
			if l.Data.Apps == nil {
				l.Data.Apps = []api.UpdateApp{}
			}
			if l.Data.Held == nil {
				l.Data.Held = []api.HeldApp{}
			}
			return l.Data, nil
		}
	}
	return api.UpdatePlan{}, errors.New("Update apps said nothing")
}
