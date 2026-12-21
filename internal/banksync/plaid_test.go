package banksync

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/plaid"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// both is a homelab with checking at SimpleFIN and the card at Plaid.
func both(t *testing.T, plaidErr *error) (string, Banks) {
	t.Helper()
	root := t.TempDir()
	p := plan()
	p.Accounts[1].SimpleFIN = "plaid:C"
	if _, err := finance.Save(finance.Path(root), p); err != nil {
		t.Fatal(err)
	}
	if err := NoteBank(root, "ins_3", "Example Bank", true); err != nil {
		t.Fatal(err)
	}
	was := FetchPlaid
	t.Cleanup(func() { FetchPlaid = was })
	FetchPlaid = func(_ context.Context, k plaid.Keys, access string, _, _ time.Time) (simplefin.Read, error) {
		if !k.Set() || access != "access-1" {
			t.Errorf("asked with %q", access)
		}
		if *plaidErr != nil {
			return simplefin.Read{}, *plaidErr
		}
		return simplefin.Read{Accounts: []simplefin.Account{{ID: "plaid:C", Balance: -75.5, BalanceDate: "2026-06-14",
			Transactions: []simplefin.Transaction{{ID: "c1", Date: "2026-06-11", Amount: -9.99, Payee: "Netflix"}}}}}, nil
	}
	return root, BanksOf(map[string]string{Key: link, plaid.ClientKey: "c", plaid.SecretKey: "s", plaid.BanksKey: "ins_3:access-1"})
}

func checkingOnly() *simplefin.Read {
	r := reads()
	r.Accounts = r.Accounts[:1]
	return r
}

// Both are read together, each account by the one it was matched with.
func TestSyncReadsSimpleFINAndPlaid(t *testing.T) {
	var bad error
	root, banks := both(t, &bad)
	bank(t, checkingOnly(), nil)
	out, err := Sync(context.Background(), root, banks, noon, true)
	if err != nil || out.Added != 3 || out.Balances != 2 || out.Missing != 0 || account(t, root, "card").Balance != 75.5 {
		t.Fatalf("%+v %v", out, err)
	}
	if out, err := Sync(context.Background(), root, banks, noon.Add(24*time.Hour), true); err != nil || out.Added != 0 {
		t.Errorf("again: %+v %v", out, err)
	}
}

// One that fails never holds up the other, nor makes its accounts look gone.
func TestSyncOneFailsTheOtherComesIn(t *testing.T) {
	down := errors.New("Plaid didn't answer")
	root, banks := both(t, &down)
	bank(t, checkingOnly(), nil)
	out, err := Sync(context.Background(), root, banks, noon, true)
	if err == nil || out.Added != 2 || out.Missing != 0 || !Load(root).Next.Equal(noon.Add(retry)) {
		t.Errorf("Plaid down: %+v %v, next %v", out, err, Load(root).Next)
	}

	down = plaid.ErrSignIn
	for i, want := range []bool{false, true} {
		out, err = Sync(context.Background(), root, banks, noon.AddDate(0, 0, i+1), true)
		if err != nil || out.SignIn != want || out.Missing != 0 {
			t.Errorf("sign in, read %d: %+v %v", i+1, out, err)
		}
	}

	down = nil
	refused := error(simplefin.ErrRefused)
	n := bank(t, checkingOnly(), &refused)
	day := noon.AddDate(0, 0, 5)
	out, err = Sync(context.Background(), root, banks, day, true)
	if !errors.Is(err, simplefin.ErrRefused) || !out.Reconnect || out.Added != 1 || out.Missing != 0 {
		t.Errorf("SimpleFIN refused: %+v %v", out, err)
	}
	next := Load(root).Next
	if !Due(root, banks, next) || Due(root, only, next) {
		t.Error("Plaid's banks should be read on, SimpleFIN's not")
	}
	out, err = Sync(context.Background(), root, banks, next, true)
	if err != nil || out.Reconnect || *n != 1 || !Load(root).Refused {
		t.Errorf("the day after: %+v %v, SimpleFIN asked %d times", out, err, *n)
	}
	if err := Connected(root); err != nil || Load(root).BanksEver != 1 || Load(root).Banks["ins_3"] == "" {
		t.Errorf("connecting SimpleFIN forgot Plaid's banks: %+v", Load(root))
	}
}

func TestReadAllNamesTheBank(t *testing.T) {
	var bad error
	root, banks := both(t, &bad)
	banks.SimpleFIN = ""
	r, simple, others := ReadAll(context.Background(), root, banks, noon)
	if simple != nil || others != nil || len(r.Accounts) != 1 || r.Accounts[0].Bank != "Example Bank" {
		t.Errorf("%+v %v %v", r, simple, others)
	}
	bad = plaid.ErrSignIn
	if r, _, _ := ReadAll(context.Background(), root, banks, noon); len(r.Problems) != 1 || !strings.HasPrefix(r.Problems[0], "Example Bank wants you") {
		t.Errorf("%+v", r.Problems)
	}
	if len(Load(root).Reads) != 0 {
		t.Error("a read of Plaid's counted toward SimpleFIN's")
	}
}
