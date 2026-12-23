package finance

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

func TestSaveLoad(t *testing.T) {
	path := Path(t.TempDir())
	if p, err := Load(path); err != nil || len(p.Accounts) != 0 {
		t.Fatalf("no file: %+v %v", p, err)
	}
	saved, err := Save(path, household())
	if err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || len(got.Payments) != len(saved.Payments) || got.Accounts[2].Pending != 84.10 {
		t.Fatalf("loaded: %+v %v", got, err)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v: the household's money is for its owner only", fi.Mode().Perm())
	}
	if _, err := Save(path, Plan{Accounts: []Account{{Kind: Checking}}}); err == nil {
		t.Fatal("a bad plan saves")
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("a broken file reads")
	}
	if _, err := Load(filepath.Join(path, "x")); err == nil && runtime.GOOS != "windows" {
		t.Fatal("reading under a file works")
	}
}

// Two devices read the plan; the one that saves second is refused rather
// than quietly undoing the first, and saves once it has read the change.
func TestSaveRefusesAPlanReadBeforeAnotherSave(t *testing.T) {
	path := Path(t.TempDir())
	computer, _ := Load(path)
	phone, _ := Load(path)
	if computer.Rev == "" || computer.Rev != phone.Rev {
		t.Fatalf("revs before any file: %q %q", computer.Rev, phone.Rev)
	}
	computer.Cushion = 400
	saved, err := Save(path, computer)
	if err != nil || saved.Rev == "" || saved.Rev == computer.Rev {
		t.Fatalf("first save: rev %q %v", saved.Rev, err)
	}
	phone.Cushion = 900
	if _, err := Save(path, phone); !errors.Is(err, ErrChanged) {
		t.Fatalf("a plan read before the computer's save: %v", err)
	}
	if got, _ := Load(path); got.Cushion != 400 || got.Rev != saved.Rev {
		t.Fatalf("after the refused save: cushion %v rev %q, want 400 %q", got.Cushion, got.Rev, saved.Rev)
	}
	phone, _ = Load(path)
	phone.Cushion = 900
	if again, err := Save(path, phone); err != nil || again.Cushion != 900 {
		t.Fatalf("saved after reading it again: %+v %v", again, err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), `"rev"`) {
		t.Errorf("the rev was written into the file:\n%s", data)
	}
	// A plan without a rev was never read: it can't take the place of the one kept.
	if _, err := Save(path, Plan{Cushion: 1}); !errors.Is(err, ErrChanged) {
		t.Errorf("a plan without a rev: %v", err)
	}
	if got, _ := Load(path); got.Cushion != 900 {
		t.Errorf("a plan without a rev replaced the one kept: cushion %v", got.Cushion)
	}
}

// Hide amounts is kept in the plan: an older file without it loads with
// amounts shown, and one saved with it hidden loads hidden.
func TestHideAmountsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "finance.json")
	if err := os.WriteFile(path, []byte(`{"people":[],"accounts":[],"payments":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil || p.HideAmounts {
		t.Fatalf("an older file: %v, hidden %v", err, p.HideAmounts)
	}
	p.HideAmounts = true
	if _, err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	if back, err := Load(path); err != nil || !back.HideAmounts {
		t.Fatalf("saved hidden, read back %v, %v", back.HideAmounts, err)
	}
	if c, err := Clean(p); err != nil || !c.HideAmounts {
		t.Fatalf("Clean dropped it: %v", err)
	}
}

// The app and the phones' server are two processes: a save waits for the
// one another process is making (the lock beside the file) rather than
// checking and writing at the same moment, which could lose one of them
// without ErrChanged.
func TestSaveWaitsForAnotherProcess(t *testing.T) {
	was := lockedfile.Wait
	lockedfile.Wait = 50 * time.Millisecond
	t.Cleanup(func() { lockedfile.Wait = was })
	path := filepath.Join(t.TempDir(), "data", "finance.json")
	if _, err := Save(path, Plan{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(path, Plan{}); err == nil || !strings.Contains(err.Error(), "try again") {
		t.Errorf("saved while another process held the lock: %v", err)
	}
}
