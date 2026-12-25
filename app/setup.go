package main

import (
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

// SettingTests lists the settings that have a Test button.
func (a *App) SettingTests() []string { return setup.TestableKeys() }

// TestSetting checks a setting's saved value against the service it is for
// (a login, a token, a URL, or a folder).
func (a *App) TestSetting(key string) setup.Result {
	return setup.Tester{Env: core.Env(a.root), Root: a.root}.Test(a.ctx, key)
}

// Setup is the first-time setup checklist, checked live.
func (a *App) Setup() []setup.Step { return core.Setup(a.ctx, a.root) }

// MarkSetupDone records a manual step as done (or not).
func (a *App) MarkSetupDone(id string, done bool) ([]setup.Step, error) {
	if err := setup.MarkDone(a.root, id, done); err != nil {
		return nil, err
	}
	return a.Setup(), nil
}

// SkipSetupStep marks an optional step not needed (or needed again), in
// data/setup.json: .env is not touched.
func (a *App) SkipSetupStep(id string, skip bool) ([]setup.Step, error) {
	if err := setup.Skip(a.root, id, skip); err != nil {
		return nil, err
	}
	return a.Setup(), nil
}

// RunSetup runs a step's homelab commands, sending each output line as a
// "setup:log" event, then returns the checklist checked again.
func (a *App) RunSetup(id string) ([]setup.Step, error) {
	if err := a.turnBusy("setup:log"); err != nil {
		return nil, err
	}
	defer a.install.Unlock()
	var step *setup.Step
	steps := a.Setup()
	for i := range steps {
		if steps[i].ID == id {
			step = &steps[i]
		}
	}
	if step == nil || len(step.Run) == 0 {
		return steps, fmt.Errorf("the %s step has nothing to run", id)
	}
	return a.runSteps(step.Run)
}

// RunSetupChoice runs one of a step's alternatives (where the backups go).
func (a *App) RunSetupChoice(id string, choice int) ([]setup.Step, error) {
	if err := a.turnBusy("setup:log"); err != nil {
		return nil, err
	}
	defer a.install.Unlock()
	steps := a.Setup()
	for _, s := range steps {
		if s.ID == id && choice >= 0 && choice < len(s.Choices) {
			return a.runSteps(s.Choices[choice].Run)
		}
	}
	return steps, fmt.Errorf("the %s step has no choice %d", id, choice)
}

// runSteps runs homelab commands one after another into the setup log.
func (a *App) runSteps(run [][]string) ([]setup.Step, error) {
	for _, args := range run {
		emitEvent(a.ctx, "setup:log", "$ homelab "+strings.Join(args, " "))
		jobs := len(args) > 1 && args[0] == "schedule" && args[1] == "install"
		if jobs {
			a.loginItemFirst()
		}
		// Why, in the CLI's own words (stream); the command is in the log above.
		if err := a.stream(core.CLI(a.root, args...), "setup:log"); err != nil {
			return a.Setup(), err
		}
		if jobs {
			a.useLoginItem()
		}
	}
	return a.Setup(), nil
}
