package finance

import (
	"errors"
	"path/filepath"
	"testing"
)

// A page that never read the ledger (still loading, or it couldn't be read)
// sends only what was just typed: that must not replace what is kept.
func TestALedgerNeverReadIsNotReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	p := Plan{Accounts: []Account{{ID: "chk", Name: "Checking", Kind: Checking}}}
	first := mustLoad(t, path)
	first.Transactions = []Transaction{{Date: "2026-10-01", Account: "chk", Amount: -5, Payee: "Kroger"}, {Date: "2026-10-02", Account: "chk", Amount: -9, Payee: "Costco"}}
	if _, err := SaveLedger(path, first, p); err != nil {
		t.Fatal(err)
	}
	_, err := SaveLedger(path, Ledger{Transactions: []Transaction{{Date: "2026-10-03", Account: "chk", Amount: -1, Payee: "Target"}}}, p)
	if !errors.Is(err, ErrChanged) {
		t.Errorf("saved over a ledger that was never read: %v", err)
	}
	if kept := mustLoad(t, path); len(kept.Transactions) != 2 {
		t.Errorf("%d transactions left of 2", len(kept.Transactions))
	}
}
