package main

import (
	"errors"
	"os"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/rebuild"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Restore is the Welcome's *Restore from a backup* as it stands.
type Restore struct {
	// From is the folder the backups are in, "" for none chosen.
	From string `json:"from"`
	// Restored: one stopped halfway here with its files back already, so
	// carrying on asks for no passphrase.
	Restored bool `json:"restored"`
}

// RestoreLeft is a restore that stopped before its end in this homelab.
func (a *App) RestoreLeft() Restore {
	from, restored := rebuild.Left(a.root)
	return Restore{From: from, Restored: restored}
}

// RestoreFolder opens the folder picker for the backups, and finds them in
// the folder chosen, or around it. None ("") when cancelled.
func (a *App) RestoreFolder() (Restore, error) {
	home, _ := os.UserHomeDir()
	dir, err := directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the folder your backups are in", DefaultDirectory: home})
	if err != nil || dir == "" {
		return Restore{}, err
	}
	from := rebuild.Folder(dir)
	if from == "" {
		return Restore{}, errors.New("No homelab backup in that folder. Choose the one your backups were saved to, on your backup drive or in your cloud drive.")
	}
	return Restore{From: from}, nil
}

// RestoreBackup brings the homelab back from the backups in from, as homelab
// rebuild does: only into a homelab with no apps' data yet. The passphrase
// goes in the command's environment, never on its line or in its log. It
// returns what lives on its own drive and isn't here (photos, books).
func (a *App) RestoreBackup(from, passphrase string) ([]string, error) {
	if !a.install.TryLock() {
		return nil, errors.New("another install or setup step is running")
	}
	defer a.install.Unlock()
	c := core.CLI(a.root, "rebuild", from, "--apply")
	c.Env = append(os.Environ(), duplicati.SecretsPassphraseKey+"="+passphrase)
	if err := a.stream(c, "cli:log"); err != nil {
		return nil, err
	}
	return rebuild.NotBack(from, a.root, core.Env(a.root)), nil
}
