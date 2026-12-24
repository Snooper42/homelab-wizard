package core

import (
	"os"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// The settings that turn Library and Finances off on every device. Off, a
// section's own work rests too (filing downloads, the bank's daily read,
// money alerts); nothing it keeps is deleted.
const (
	ShowLibraryKey  = "SHOW_LIBRARY"
	ShowFinancesKey = "SHOW_FINANCES"
)

// Sections says which parts of the app this homelab uses besides Home.
type Sections struct {
	Library  bool `json:"library"`
	Finances bool `json:"finances"`
	// What the first run's Welcome starts from: a section picked already, or
	// one with something kept in it. A new homelab has neither.
	LibraryUsed  bool `json:"libraryUsed"`
	FinancesUsed bool `json:"financesUsed"`
}

// SectionOn reports whether a section shows: unless its setting says no, so
// a homelab from before the setting keeps both.
func SectionOn(env map[string]string, key string) bool {
	switch strings.ToLower(strings.TrimSpace(env[key])) {
	case "false", "0", "no", "off":
		return false
	}
	return true
}

// SectionsOf reads the sections of the homelab at root.
func SectionsOf(root string) Sections {
	env := Env(root)
	s := Sections{Library: SectionOn(env, ShowLibraryKey), Finances: SectionOn(env, ShowFinancesKey)}
	used := func(key, file string, on bool) bool {
		if strings.TrimSpace(env[key]) != "" {
			return on
		}
		_, err := os.Stat(file)
		return err == nil
	}
	s.LibraryUsed = used(ShowLibraryKey, media.RecordPath(root), s.Library)
	s.FinancesUsed = used(ShowFinancesKey, finance.Path(root), s.Finances)
	return s
}
