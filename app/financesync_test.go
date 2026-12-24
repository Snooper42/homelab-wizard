package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// Sync now, from the app: how it stands asks no bank, a click brings in what
// is new once, and Activity says the bank was synced only when something came.
func TestFinancesSyncBringsInOnce(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(banksync.Key+"=https://u:p@bridge.example.test/simplefin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := finance.Save(finance.Path(root), finance.Plan{Accounts: []finance.Account{{ID: "checking", Name: "Checking", Kind: finance.Checking, SimpleFIN: "A"}}}); err != nil {
		t.Fatal(err)
	}
	asked := 0
	prev := banksync.Fetch
	t.Cleanup(func() { banksync.Fetch = prev })
	banksync.Fetch = func(context.Context, string, time.Time, *time.Location) (simplefin.Read, error) {
		asked++
		today := time.Now().Format("2006-01-02")
		return simplefin.Read{Accounts: []simplefin.Account{{ID: "A", Name: "Checking", Balance: 90, BalanceDate: today,
			Transactions: []simplefin.Transaction{{ID: "t1", Date: today, Amount: -10, Payee: "Corner Cafe"}}}}}, nil
	}
	a := &App{root: root}
	synced := func() (n int) {
		all, err := history.List(root, history.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range all {
			if e.Text == "Synced the bank" {
				n++
			}
		}
		return n
	}

	if q, err := a.FinancesSync(false); err != nil || !q.On || asked != 0 {
		t.Fatalf("how it stands: %+v %v, asked %d", q, err, asked)
	}
	if q, err := a.FinancesSync(true); err != nil || q.Added != 1 || synced() != 1 {
		t.Fatalf("synced: %+v %v, in Activity %d times", q, err, synced())
	}
	if l, err := a.FinancesLedger(); err != nil || len(l.Transactions) != 1 {
		t.Errorf("the ledger: %+v %v", l, err)
	}
	if q, err := a.FinancesSync(true); err != nil || q.Added != 0 || synced() != 1 {
		t.Errorf("again: %+v %v, in Activity %d times", q, err, synced())
	}
}

// The wall screen's money card says nothing of amounts while they are hidden,
// and a plan that can't be read is an error, never an empty card.
func TestFinancesWallHidesAmounts(t *testing.T) {
	root := t.TempDir()
	a := &App{root: root}
	if _, err := finance.Save(finance.Path(root), finance.Plan{HideAmounts: true, Accounts: []finance.Account{{ID: "checking", Name: "Checking", Kind: finance.Checking, Balance: 1234}}}); err != nil {
		t.Fatal(err)
	}
	if w, err := a.FinancesWall(); err != nil || !w.Hidden || w.Left != 0 {
		t.Errorf("hidden: %+v %v", w, err)
	}
	if err := os.WriteFile(finance.Path(root), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FinancesWall(); err == nil {
		t.Error("a plan that can't be read gave a card")
	}
}

// Apple Pay's key is made only where a purchase can come in safely, and
// turning it off takes the key away.
func TestFinancesTapNeedsASafeAddress(t *testing.T) {
	root := t.TempDir()
	env := filepath.Join(root, ".env")
	if err := os.WriteFile(env, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a := &App{root: root}
	if l, err := a.FinancesTap("on"); err == nil || l.On {
		t.Errorf("on with no safe address: %+v %v", l, err)
	}
	if l, err := a.FinancesTap("off"); err != nil || l.On || l.Key != "" {
		t.Errorf("off: %+v %v", l, err)
	}
}
