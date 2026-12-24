package main

import (
	"strings"
	"testing"
)

// Add a vault refuses a name that can't be a vault's, or a sync that isn't Syncthing or LiveSync, before anything runs
// (a's root is nowhere, so a command that ran would fail differently).
func TestAddNotesVaultRefusesBeforeRunning(t *testing.T) {
	a := &App{root: t.TempDir()}
	for _, c := range []struct{ name, via, want string }{
		{"  ", "syncthing", "name the vault"},
		{"a/b", "syncthing", "not a folder name"},
		{"Journal", "dropbox", "Syncthing or LiveSync"},
	} {
		if err := a.AddNotesVault(c.name, c.via); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("AddNotesVault(%q, %q) = %v, want %q", c.name, c.via, err, c.want)
		}
	}
}
