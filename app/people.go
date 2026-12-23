package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// People lists the household (homelab person list), removed people too.
func (a *App) People() ([]people.Person, error) {
	list, err := people.Load(people.Path(a.root))
	if list == nil {
		list = []people.Person{}
	}
	return list, err
}

// PersonAction adds someone (action "add", with email and the apps they
// use; none means every household app), makes a new welcome page and
// sign-in link ("welcome"), gives them a new password in Jellyfin and
// Navidrome on a fresh welcome page ("password"), or turns their sign-in
// off ("remove"), as homelab person does, sending its output as "cli:log"
// events.
func (a *App) PersonAction(action, name, email string, apps []string) error {
	args := []string{"person", action, name}
	switch action {
	case "add":
		if email != "" {
			args = append(args, "--email", email)
		}
		if len(apps) > 0 {
			args = append(args, "--apps", strings.Join(apps, ","))
		}
	case "welcome", "remove", "password":
	default:
		return fmt.Errorf("unknown action %q", action)
	}
	if action != "welcome" {
		args = append(args, "--apply")
	}
	if !a.install.TryLock() {
		return errors.New("another install or setup step is running")
	}
	defer a.install.Unlock()
	emitEvent(a.ctx, "cli:log", "$ homelab "+strings.Join(args, " "))
	return a.stream(core.CLI(a.root, args...), "cli:log")
}

// OpenWelcome opens a person's welcome page in the browser, to print or send.
func (a *App) OpenWelcome(username string) error {
	path := people.WelcomePath(a.root, username)
	if filepath.Base(path) != username+".html" {
		return fmt.Errorf("unknown person %q", username)
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New("no welcome page yet: make a new one")
	}
	return core.OpenFile(path)
}

// OpenSheet opens a person's sheet for the fridge: their apps with a code
// each, and no sign-in link or password, so it is the one to email or print
// for anyone to see (Settings › People, after adding them).
func (a *App) OpenSheet(username string) error {
	path := people.SheetPath(a.root, username)
	if filepath.Base(path) != username+"-sheet.html" {
		return fmt.Errorf("unknown person %q", username)
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New("no sheet yet: make a new welcome page")
	}
	return core.OpenFile(path)
}

// WayIntoPocketID is the address that gets into Pocket ID with no passkey
// (homelab sso signin): where the first account is made, or a link that signs
// its admin in once. Only this window has it: no phone or web page can ask.
func (a *App) WayIntoPocketID() (api.SignInWay, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "sso", "signin").Output()
	return wayIn(out, err)
}

// wayIn reads homelab sso signin --json: its "sso-signin" line, or why not.
func wayIn(out []byte, failed error) (api.SignInWay, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string        `json:"type"`
			Data api.SignInWay `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "sso-signin" && l.Data.Link != "" {
			return l.Data, nil
		}
	}
	var exit *exec.ExitError
	if errors.As(failed, &exit) {
		if why := strings.TrimSpace(string(exit.Stderr)); why != "" {
			return api.SignInWay{}, errors.New(why)
		}
	}
	return api.SignInWay{}, errors.New("Pocket ID gave no way in: is it running?")
}
