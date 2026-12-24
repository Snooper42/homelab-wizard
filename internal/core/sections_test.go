package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/finance"
)

func TestSectionsShowUnlessTurnedOff(t *testing.T) {
	root := t.TempDir()
	env := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A new homelab: both show until the Welcome asks, and it starts with neither picked.
	env("TZ=UTC\n")
	if got, want := SectionsOf(root), (Sections{Library: true, Finances: true}); got != want {
		t.Errorf("a new homelab: %+v, want %+v", got, want)
	}
	// One from before the settings, with a plan: the Welcome never starts from off for it.
	if err := os.MkdirAll(filepath.Dir(finance.Path(root)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(finance.Path(root), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := SectionsOf(root); !got.FinancesUsed || got.LibraryUsed {
		t.Errorf("a homelab with a plan: %+v", got)
	}
	// Turned off: gone, though the plan is still there.
	env("SHOW_FINANCES= Off \nSHOW_LIBRARY=true\n")
	if got, want := SectionsOf(root), (Sections{Library: true, LibraryUsed: true}); got != want {
		t.Errorf("Finances off: %+v, want %+v", got, want)
	}
	if _, err := os.Stat(finance.Path(root)); err != nil {
		t.Error("the plan went with it")
	}
}
