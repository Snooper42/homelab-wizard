package main

import (
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/notes"
)

// Notes reads the vaults (homelab notes status --json), as the web page does.
// Adding one and Accept are this window's own.
func (a *App) Notes() (companion.NotesView, error) { return companion.ReadNotes(a.ctx, a.root) }

// AddNotesVault makes a vault's Syncthing folder or CouchDB database
// (homelab notes add <name> --via syncthing|livesync --apply), its output as
// "cli:log" events. Only this window has it; LiveSync's Setup URI stays a
// Terminal command (homelab notes setup-uri), since it carries the password.
func (a *App) AddNotesVault(name, via string) error {
	name = strings.TrimSpace(name)
	if err := notes.CheckName(name); err != nil {
		return err
	}
	if via != notes.ViaSyncthing && via != notes.ViaLiveSync {
		return fmt.Errorf("a vault syncs through Syncthing or LiveSync, not %q", via)
	}
	return a.stream(core.CLI(a.root, "notes", "add", name, "--via", via, "--apply"), "cli:log")
}

// AcceptNotesDevice adds a device that asked to connect to Syncthing and
// shares every vault with it (homelab notes accept --apply), its output as
// "cli:log" events. Only this window has it.
func (a *App) AcceptNotesDevice(id string) error {
	return a.stream(core.CLI(a.root, "notes", "accept", id, "--apply"), "cli:log")
}
