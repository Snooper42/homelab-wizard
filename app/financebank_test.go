package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// Bank sync (SimpleFIN, off by default):
// a setup code is claimed once and its access link kept in .env only (0600);
// reading asks 90 days back through it; Turn off forgets it; and nothing is
// asked of SimpleFIN without one.
func TestFinancesBankConnectsReadsAndTurnsOff(t *testing.T) {
	root := t.TempDir()
	envPath := filepath.Join(root, ".env")
	if err := os.WriteFile(envPath, []byte("HOMELAB_DOMAIN=example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &App{root: root}
	const link = "https://user:pw-123456@beta-bridge.simplefin.org/simplefin"
	var claimed []string
	var since time.Time
	prevClaim, prevFetch := claimBank, banksync.Fetch
	t.Cleanup(func() { claimBank, banksync.Fetch = prevClaim, prevFetch })
	claimBank = func(_ context.Context, code string) (string, error) {
		claimed = append(claimed, code)
		if code == "used" {
			return "", simplefin.ErrUsed
		}
		return link, nil
	}
	banksync.Fetch = func(_ context.Context, access string, s time.Time, _ *time.Location) (simplefin.Read, error) {
		if access != link {
			t.Errorf("read with %q", access)
		}
		since = s
		return simplefin.Read{Accounts: []simplefin.Account{{ID: "ACT-1", Name: "Checking", Balance: 10}}}, nil
	}

	// Off by default: nothing is read, and the error says how to turn it on.
	if a.FinancesBank().On {
		t.Fatal("on without a link")
	}
	if _, err := a.FinancesReadBank(); err == nil || !strings.Contains(err.Error(), "setup code") {
		t.Errorf("read while off: %v", err)
	}
	if _, err := a.FinancesConnectBank("  "); err == nil || len(claimed) != 0 {
		t.Errorf("an empty code was claimed: %v %v", err, claimed)
	}
	// A code SimpleFIN refuses keeps it off and says why.
	if st, err := a.FinancesConnectBank("used"); !errors.Is(err, simplefin.ErrUsed) || st.On {
		t.Errorf("used code: %+v %v", st, err)
	}

	// The daily read had stopped, refused: connecting starts it again, and a
	// read by hand counts toward the day's most.
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(banksync.Path(root), []byte(`{"refused":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := a.FinancesConnectBank("good-code")
	if err != nil || !st.On {
		t.Fatalf("connect: %+v %v", st, err)
	}
	b, _ := os.ReadFile(envPath)
	if !strings.Contains(string(b), "SIMPLEFIN_ACCESS_SECRET="+link) || !strings.Contains(string(b), "HOMELAB_DOMAIN=example.com") {
		t.Errorf(".env:\n%s", b)
	}
	if fi, _ := os.Stat(envPath); goruntime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf(".env is %v", fi.Mode().Perm())
	}

	r, err := a.FinancesReadBank()
	if err != nil || len(r.Accounts) != 1 {
		t.Fatalf("read: %+v %v", r, err)
	}
	if d := time.Since(since); d < 89*24*time.Hour || d > 91*24*time.Hour {
		t.Errorf("read from %v back, want 90 days", d)
	}

	if s := banksync.Load(root); s.Refused || len(s.Reads) != 1 {
		t.Errorf("the daily read's record: %+v", s)
	}
	for banksync.Allow(root, time.Now()) == nil {
	}
	if _, err := a.FinancesReadBank(); !errors.Is(err, banksync.ErrTooOften) {
		t.Errorf("read past the day's most: %v", err)
	}

	st, err = a.FinancesTurnOffBank()
	if err != nil || st.On {
		t.Fatalf("turn off: %+v %v", st, err)
	}
	if b, _ := os.ReadFile(envPath); strings.Contains(string(b), "pw-123456") {
		t.Errorf("the link is still in .env:\n%s", b)
	}
	if _, err := a.FinancesReadBank(); err == nil {
		t.Error("read after Turn off")
	}
}

// Without a .env (the homelab not started), connecting says so and keeps nothing.
func TestFinancesConnectBankWithoutEnv(t *testing.T) {
	a := &App{root: t.TempDir()}
	prev := claimBank
	t.Cleanup(func() { claimBank = prev })
	claimBank = func(context.Context, string) (string, error) {
		return "https://u:p@bridge.simplefin.org/simplefin", nil
	}
	if st, err := a.FinancesConnectBank("code"); err == nil || st.On {
		t.Errorf("connected without .env: %+v %v", st, err)
	}
}
