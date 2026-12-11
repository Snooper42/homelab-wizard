// Package notes keeps Obsidian vaults in sync with the iPhone and iPad
// (homelab notes): through Syncthing, a folder per vault under SYNC_ROOT,
// or through CouchDB for the Self-hosted LiveSync plugin, a database per
// vault. There is no list of vaults of its own: a vault is a Syncthing
// folder whose ID starts obsidian-, or a CouchDB database named
// obsidian-<slug>, so what the apps hold is the only record.
package notes

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Prefix starts every vault's Syncthing folder ID and CouchDB database.
const Prefix = "obsidian-"

// The two ways a vault syncs.
const (
	ViaSyncthing = "syncthing"
	ViaLiveSync  = "livesync"
)

// A vault's state, worst first.
const (
	NotRunning    = "not_running"
	Conflicts     = "conflicts"
	Syncing       = "syncing"
	DeviceOffline = "device_offline"
	UpToDate      = "up_to_date"
)

// Status is homelab notes status --json: this Mac's Syncthing device and
// the devices asking to join it, and every vault.
type Status struct {
	// DeviceID is this Mac's Syncthing device ID, for a QR code; empty
	// when Syncthing is not running.
	DeviceID       string          `json:"device_id"`
	PendingDevices []PendingDevice `json:"pending_devices"`
	Vaults         []Vault         `json:"vaults"`
}

// Vault is one Obsidian vault and how it syncs.
type Vault struct {
	Name    string   `json:"name"`
	Via     string   `json:"via"`
	State   string   `json:"state"`
	Devices []Device `json:"devices"`
	// Conflicts is how many notes have two versions to choose between.
	Conflicts int `json:"conflicts"`
	// Address is where Obsidian's LiveSync reaches CouchDB on the tailnet;
	// empty for Syncthing, and until the tailnet is set up.
	Address string `json:"address"`
	// TwoSyncs: the vault syncs both ways at once (a Syncthing folder with
	// the LiveSync plugin in it, or both a folder and a database), which
	// can lose edits.
	TwoSyncs bool `json:"two_syncs"`
}

// Device is a device a vault syncs with.
type Device struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Connected bool       `json:"connected"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
}

// PendingDevice is a device that asked Syncthing to connect and waits to
// be accepted.
type PendingDevice struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Time    time.Time `json:"time"`
}

// Slug is a vault name as a folder ID or database name: lowercase, each
// run of other characters one dash, none at either end.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// CheckName refuses a vault name that is not a plain folder name, or that
// has nothing to make a slug from.
func CheckName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("name the vault: homelab notes add <Vault> --via syncthing|livesync")
	case name != strings.TrimSpace(name):
		return fmt.Errorf("%q starts or ends with a space", name)
	case name == "." || name == ".." || strings.ContainsAny(name, `/\:`):
		return fmt.Errorf("%q is not a folder name", name)
	case len(name) > 100:
		return errors.New("the vault's name is over 100 characters")
	case Slug(name) == "":
		return fmt.Errorf("%q needs a letter or a digit", name)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("%q has a control character", name)
		}
	}
	return nil
}

// EnvKey is the .env key of one of a LiveSync vault's secrets
// (LIVESYNC_<SLUG>_<what>).
func EnvKey(slug, what string) string {
	return "LIVESYNC_" + strings.ToUpper(strings.ReplaceAll(slug, "-", "_")) + "_" + what
}

// PassphraseKey holds the vault's end-to-end passphrase; IDKey its ID
// recovery code, so a second Setup URI keeps the same ID key. Both end in
// words that mark them secret (settings.IsSecret).
func PassphraseKey(slug string) string { return EnvKey(slug, "PASSPHRASE") }
func IDKey(slug string) string         { return EnvKey(slug, "ID_KEY") }

// NewIDCode is a new ID recovery code in LiveSync's shape (sls-id-v1: and
// 64 hex digits).
func NewIDCode() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "sls-id-v1:" + hex.EncodeToString(b), nil
}

// ValidIDCode reports whether code is in LiveSync's shape.
func ValidIDCode(code string) bool {
	hexPart, ok := strings.CutPrefix(code, "sls-id-v1:")
	if !ok || len(hexPart) != 64 {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil && strings.ToLower(hexPart) == hexPart
}

// state is a vault's state from what was found, the worst first.
func state(conflicts int, syncing bool, devices []Device) string {
	switch {
	case conflicts > 0:
		return Conflicts
	case syncing:
		return Syncing
	}
	for _, d := range devices {
		if !d.Connected {
			return DeviceOffline
		}
	}
	return UpToDate
}
