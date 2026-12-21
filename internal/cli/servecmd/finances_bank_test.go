package servecmd

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// homelab finances bank: a preview without --apply, then the bank's new
// transactions, in counts only; and when SimpleFIN refuses, one alert.
func TestFinancesBank(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	out := &bytes.Buffer{}
	h, err := newCmd(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := h.Finances(ctx, nil); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("no part named: %v", err)
	}
	if err := h.Finances(ctx, []string{"bank"}); err == nil || !strings.Contains(err.Error(), "From the bank") {
		t.Errorf("no bank connected: %v", err)
	}
	if err := h.SetEnv(banksync.Key, "https://user:pw-123456@bridge.example.test/simplefin"); err != nil {
		t.Fatal(err)
	}
	if _, err := finance.Save(finance.Path(root), finance.Plan{Updated: "2026-06-01", Accounts: []finance.Account{
		{Name: "Checking", Kind: finance.Checking, Balance: 100, Updated: "2026-06-01", SimpleFIN: "B"}}}); err != nil {
		t.Fatal(err)
	}
	was := banksync.Fetch
	t.Cleanup(func() { banksync.Fetch = was })
	var refused error
	banksync.Fetch = func(context.Context, string, time.Time, *time.Location) (simplefin.Read, error) {
		return simplefin.Read{Accounts: []simplefin.Account{{ID: "B", Balance: 321.45, BalanceDate: "2026-06-14", Transactions: []simplefin.Transaction{
			{ID: "t1", Date: "2026-06-12", Amount: -12.34, Payee: "CORNER BAKERY"}}}}}, refused
	}
	run := func(args ...string) (string, error) {
		out.Reset()
		err := h.Finances(ctx, args)
		return out.String(), err
	}
	said, err := run("bank")
	if err != nil || !strings.Contains(said, "1 new transaction to review, 1 balance") || !strings.Contains(said, "--apply") {
		t.Errorf("preview: %q %v", said, err)
	}
	if _, err := os.Stat(finance.LedgerPath(root)); err == nil {
		t.Error("the preview saved transactions")
	}
	all := said
	said, err = run("bank", "--apply")
	if l, lerr := finance.LoadLedger(finance.LedgerPath(root)); err != nil || lerr != nil || len(l.Transactions) != 1 || strings.Contains(said, "--apply") {
		t.Errorf("applied: %q %v %v %+v", said, err, lerr, l)
	}
	all += said
	refused = simplefin.ErrRefused
	said, err = run("bank", "--apply")
	if err == nil || !strings.Contains(said, "can't read your bank") {
		t.Errorf("refused: %q %v", said, err)
	}
	all += said
	if said, _ = run("bank", "--apply"); strings.Contains(said, "can't read your bank") {
		t.Errorf("told twice: %q", said)
	}
	for _, no := range []string{"12.34", "321.45", "akery", "BAKERY", "pw-123456"} {
		if strings.Contains(all, no) {
			t.Errorf("the output holds %q:\n%s", no, all)
		}
	}
}
