package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// runKeyPath holds the commands Windows starts when this user signs in.
const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// agentRunValue is the Run value of the homelab's one background job
// (internal/schedule, TaskScheduler).
const agentRunValue = "homelab-agent"

// runCommand is what the Run value name starts; empty when it isn't there.
func runCommand(name string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}

func trayAtLogin() bool { return runCommand(autostartID) != "" || agentStartsTray() }

// agentStartsTray is whether the background job starts the tray at sign-in.
func agentStartsTray() bool { return core.TrayAtLoginAsked() && agentBeside() }

// agentBeside is whether Windows starts the background job at sign-in from
// this app's own folder: only then does the job find the app to start.
func agentBeside() bool {
	exe, err := os.Executable()
	return err == nil && strings.HasPrefix(strings.ToLower(runCommand(agentRunValue)), strings.ToLower(`"`+filepath.Dir(exe)+`\`))
}

// trayCommand is this app with --tray.
func trayCommand() (string, []string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", nil, err
	}
	return exe, []string{"--tray"}, nil
}

func enableTrayAtLogin(exe string, args []string) error {
	// The background job starts it: Startup apps lists one Homelab Wizard, not two.
	if agentBeside() {
		if err := os.MkdirAll(core.TrayDir(), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(core.TrayAtLoginFile(), nil, 0o644); err != nil {
			return err
		}
		return deleteRunValue()
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(autostartID, runValue(exe, args))
}

func disableTrayAtLogin() error {
	if err := os.Remove(core.TrayAtLoginFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return deleteRunValue()
}

func deleteRunValue() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(autostartID); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// foldTrayIntoAgent moves starting the tray at sign-in from its own Startup
// entry to the background job's, and back when that job is gone.
func foldTrayIntoAgent() {
	own, job := runCommand(autostartID) != "", agentBeside()
	if own && job || !own && !job && core.TrayAtLoginAsked() {
		if exe, args, err := trayCommand(); err == nil {
			_ = enableTrayAtLogin(exe, args)
		}
	}
}

func agentOutsideBundle() bool { return false }
