package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/move"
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
	// Missing are the folders it waits for, which this computer doesn't have.
	Missing []move.Folder `json:"missing"`
}

// RestoreLeft is a restore that stopped before its end in this homelab.
func (a *App) RestoreLeft() Restore {
	from, restored := rebuild.Left(a.root)
	r := Restore{From: from, Restored: restored, Missing: []move.Folder{}}
	if from != "" {
		r.Missing = move.Missing(a.root, core.Env(a.root))
	}
	return r
}

// MoveLeft is a move in that stopped with its files here, to carry on
// without its file: From is the computer it came from, "" for none.
// NotBack is, after one that ended, what its file doesn't hold (photos,
// Jellyfin's library) where its place here is empty.
type MoveLeft struct {
	From    string        `json:"from"`
	Missing []move.Folder `json:"missing"`
	NotBack []string      `json:"notBack"`
}

// MoveLeft reads it.
func (a *App) MoveLeft() MoveLeft {
	l := MoveLeft{From: move.Left(a.root), Missing: []move.Folder{}, NotBack: []string{}}
	env := core.Env(a.root)
	if l.From != "" {
		l.Missing = move.Missing(a.root, env)
	} else if _, err := os.Stat(filepath.Join(a.root, "data", "homelab-move-done.json")); err == nil {
		l.NotBack = rebuild.NotBack(env["BACKUP_DESTINATION"], a.root, env)
	}
	return l
}

// MissingFolder opens the folder picker for a folder a stopped move or
// restore waits for, and puts the one chosen in the settings. It returns it,
// "" when cancelled.
func (a *App) MissingFolder(key string) (string, error) {
	what := "folder"
	for _, f := range move.Missing(a.root, core.Env(a.root)) {
		if f.Key == key {
			what = "folder for " + f.What
		}
	}
	dir, err := directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the " + what, CanCreateDirectories: true})
	if err != nil || dir == "" {
		return "", err
	}
	if err := move.SetFolder(a.root, key, dir); err != nil {
		return "", err
	}
	history.Record(a.root, history.Entry{Kind: "settings", Who: history.ThisComputer, Text: history.SettingsChanged(map[string]string{key: dir})})
	return dir, nil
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
		return nil, errBusy
	}
	defer a.install.Unlock()
	c := core.CLI(a.root, "rebuild", from, "--apply")
	c.Env = append(os.Environ(), duplicati.SecretsPassphraseKey+"="+passphrase)
	if err := a.stream(c, "cli:log"); err != nil {
		return nil, err
	}
	return rebuild.NotBack(from, a.root, core.Env(a.root)), nil
}
