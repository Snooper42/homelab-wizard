package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/notes"
)

// NotesView is the Notes card's and Syncthing's and CouchDB's pages'
// vaults: homelab notes status --json as it is (its versioned contract),
// with this computer's Syncthing device ID as a QR code for the iPad.
type NotesView struct {
	Status   notes.Status `json:"status"`
	DeviceQR string       `json:"deviceQR"`
}

// Notes reads the vaults (homelab notes status --json). Neither the phone
// nor the web page has this call: the vaults' card and Accept are this
// window's own.
func (a *App) Notes() (NotesView, error) {
	var v NotesView
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "notes", "status").Output()
	if err != nil {
		return v, fmt.Errorf("the notes: %w", err)
	}
	st, err := notesStatus(out)
	if err != nil {
		return v, err
	}
	v.Status = st
	if st.DeviceID != "" {
		if qr, err := companion.QRDataURL(st.DeviceID); err == nil {
			v.DeviceQR = qr
		}
	}
	return v, nil
}

// notesStatus is the "notes" line of homelab notes status --json.
func notesStatus(out []byte) (notes.Status, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string       `json:"type"`
			Data notes.Status `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "notes" {
			if l.Data.Vaults == nil {
				l.Data.Vaults = []notes.Vault{}
			}
			if l.Data.PendingDevices == nil {
				l.Data.PendingDevices = []notes.PendingDevice{}
			}
			return l.Data, nil
		}
	}
	return notes.Status{}, errors.New("the notes' status was empty")
}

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
