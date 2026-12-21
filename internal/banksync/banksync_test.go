package banksync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

const link = "https://user:pw-123456@bridge.example.test/simplefin"

var only = Banks{SimpleFIN: link}

var noon = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

// home is a homelab with a checking account and a card matched at the bank,
// and a savings account that isn't.
func home(t *testing.T, txs ...finance.Transaction) string {
	t.Helper()
	root := t.TempDir()
	p, err := finance.Save(finance.Path(root), plan())
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) > 0 {
		if _, err := finance.SaveLedger(finance.LedgerPath(root), finance.Ledger{Transactions: txs}, p); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func plan() finance.Plan {
	return finance.Plan{Updated: "2026-06-01", Accounts: []finance.Account{
		{ID: "chk", Name: "Checking", Kind: finance.Checking, Balance: 100, Updated: "2026-06-01", SimpleFIN: "B-CHK"},
		{ID: "card", Name: "Card", Kind: finance.Card, Balance: 50, Updated: "2026-06-01", SimpleFIN: "B-CARD"},
		{ID: "sav", Name: "Savings", Kind: finance.Savings, Balance: 900, Updated: "2026-06-01"},
	}}
}

// bank answers reads with r (or err) and counts them.
func bank(t *testing.T, r *simplefin.Read, err *error) *int {
	t.Helper()
	n, was := 0, Fetch
	t.Cleanup(func() { Fetch = was })
	Fetch = func(_ context.Context, access string, since time.Time, _ *time.Location) (simplefin.Read, error) {
		n++
		if access != link {
			t.Errorf("read with %q", access)
		}
		if err != nil && *err != nil {
			return simplefin.Read{}, *err
		}
		return *r, nil
	}
	return &n
}

func reads() *simplefin.Read {
	return &simplefin.Read{Accounts: []simplefin.Account{
		{ID: "B-CHK", Currency: "USD", Balance: 321.45, BalanceDate: "2026-06-14", Transactions: []simplefin.Transaction{
			{ID: "t1", Date: "2026-06-12", Amount: -12.34, Payee: "CORNER BAKERY 0042"},
			{ID: "t2", Date: "2026-06-13", Amount: -80, Payee: "CITY WATER"},
		}},
		{ID: "B-CARD", Currency: "USD", Balance: -75.5, BalanceDate: "2026-06-14", Transactions: []simplefin.Transaction{
			{ID: "c1", Date: "2026-06-11", Amount: -9.99, Payee: "NETFLIX.COM"},
		}},
		{ID: "B-OTHER", Balance: 5, Transactions: []simplefin.Transaction{{ID: "x", Date: "2026-06-11", Amount: -1, Payee: "Not matched"}}},
	}}
}

func ledger(t *testing.T, root string) []finance.Transaction {
	t.Helper()
	l, err := finance.LoadLedger(finance.LedgerPath(root))
	if err != nil {
		t.Fatal(err)
	}
	return l.Transactions
}

func account(t *testing.T, root, id string) finance.Account {
	t.Helper()
	p, err := finance.Load(finance.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Accounts {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no account %s", id)
	return finance.Account{}
}

// A read brings in each matched account's transactions, to review, and its
// balance; the next brings in only what is new; one deleted stays deleted.
func TestSyncBringsInOnceAndOnlyWhatIsNew(t *testing.T) {
	root := home(t)
	r := reads()
	bank(t, r, nil)
	out, err := Sync(context.Background(), root, only, noon, true)
	if err != nil || out.Added != 3 || out.Balances != 2 || out.Missing != 0 {
		t.Fatalf("first: %+v %v", out, err)
	}
	for _, q := range ledger(t, root) {
		if !q.Review || q.Bank == "" || q.Payee == "Not matched" {
			t.Errorf("came in as %+v", q)
		}
	}
	if a := account(t, root, "chk"); a.Balance != 321.45 || a.Updated != "2026-06-14" {
		t.Errorf("checking: %v on %s", a.Balance, a.Updated)
	}
	if a := account(t, root, "card"); a.Balance != 75.5 {
		t.Errorf("the card owes %v, want 75.5", a.Balance)
	}
	if a := account(t, root, "sav"); a.Balance != 900 || a.Updated != "2026-06-01" {
		t.Errorf("savings, not matched, changed: %+v", a)
	}

	// Delete one, and let the bank add one.
	l, _ := finance.LoadLedger(finance.LedgerPath(root))
	p, _ := finance.Load(finance.Path(root))
	kept := l.Transactions[:0]
	for _, q := range l.Transactions {
		if q.Bank != "t2" {
			kept = append(kept, q)
		}
	}
	l.Transactions = kept
	if _, err := finance.SaveLedger(finance.LedgerPath(root), l, p); err != nil {
		t.Fatal(err)
	}
	r.Accounts[0].Transactions = append(r.Accounts[0].Transactions, simplefin.Transaction{ID: "t3", Date: "2026-06-15", Amount: -4, Payee: "Kiosk"})
	out, err = Sync(context.Background(), root, only, noon.Add(24*time.Hour), true)
	if err != nil || out.Added != 1 || out.Balances != 0 {
		t.Fatalf("second: %+v %v", out, err)
	}
	for _, q := range ledger(t, root) {
		if q.Bank == "t2" {
			t.Error("the one deleted came back")
		}
	}
	if n := len(ledger(t, root)); n != 3 {
		t.Errorf("%d transactions, want 3", n)
	}
}

// The preview says what would come in and changes nothing in Finances; the
// record keeps no amount, payee or link, and is the owner's alone.
func TestSyncPreviewSavesNothingAndTheRecordHoldsNoMoney(t *testing.T) {
	root := home(t)
	bank(t, reads(), nil)
	was, _ := os.ReadFile(finance.Path(root))
	out, err := Sync(context.Background(), root, only, noon, false)
	if err != nil || out.Added != 3 || out.Balances != 2 {
		t.Fatalf("preview: %+v %v", out, err)
	}
	now, _ := os.ReadFile(finance.Path(root))
	if string(was) != string(now) || len(ledger(t, root)) != 0 {
		t.Error("the preview saved something")
	}
	if s := Load(root); len(s.Reads) != 1 || len(s.Seen) != 0 || !s.Last.IsZero() {
		t.Errorf("after a preview: %+v", s)
	}
	if _, err := Sync(context.Background(), root, only, noon, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"pw-123456", "321.45", "12.34", "BAKERY", "Bakery"} {
		if strings.Contains(string(data), no) {
			t.Errorf("the record holds %q:\n%s", no, data)
		}
	}
	if fi, _ := os.Stat(Path(root)); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the record is %v", fi.Mode().Perm())
	}
}

// Due: never without a link, a matched account, or with private Finances;
// first it picks tomorrow morning, then comes due at that minute.
func TestDueOnceADayInTheMorning(t *testing.T) {
	root := home(t)
	bank(t, reads(), nil)
	if Due(root, Banks{}, noon) {
		t.Error("due with no bank connected")
	}
	if Due(root, only, noon) {
		t.Error("due the minute it was connected")
	}
	next := Load(root).Next
	from := time.Date(2026, 6, 16, 5, 0, 0, 0, time.UTC)
	if next.Before(from) || !next.Before(from.Add(3*time.Hour)) {
		t.Fatalf("next is %v", next)
	}
	if Due(root, only, next.Add(-time.Minute)) || !Due(root, only, next) || !Due(root, only, next.Add(40*time.Hour)) {
		t.Error("not due from its minute on")
	}
	if _, err := Sync(context.Background(), root, only, next, true); err != nil {
		t.Fatal(err)
	}
	if Due(root, only, next.Add(time.Hour)) || Load(root).Next.Day() != 17 {
		t.Errorf("after the read: next %v", Load(root).Next)
	}

	unmatched := t.TempDir()
	p := plan()
	for i := range p.Accounts {
		p.Accounts[i].SimpleFIN = ""
	}
	if _, err := finance.Save(finance.Path(unmatched), p); err != nil {
		t.Fatal(err)
	}
	if Due(unmatched, only, noon) || !Load(unmatched).Next.IsZero() {
		t.Error("due with no account matched")
	}
	if _, err := Sync(context.Background(), unmatched, only, noon, true); !errors.Is(err, ErrNotSet) {
		t.Errorf("sync with none matched: %v", err)
	}

	sealed := home(t)
	if err := os.WriteFile(finance.SealedPath(sealed), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Due(sealed, only, noon) {
		t.Error("due with private Finances")
	}
	if _, err := Sync(context.Background(), sealed, only, noon, true); !errors.Is(err, ErrNotSet) {
		t.Errorf("sync with private Finances: %v", err)
	}
}

// 20 reads in 24 hours and no more, by hand or by itself.
func TestAllowStopsShortOfTheLimit(t *testing.T) {
	root := home(t)
	n := bank(t, reads(), nil)
	for i := range maxReads {
		if err := Allow(root, noon.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("read %d: %v", i+1, err)
		}
	}
	late := noon.Add(time.Hour)
	if _, err := Sync(context.Background(), root, only, late, true); !errors.Is(err, ErrTooOften) || *n != 0 {
		t.Errorf("the 21st: %v, asked %d times", err, *n)
	}
	if !Load(root).Next.After(late) {
		t.Error("it would be tried again every minute")
	}
	if err := Allow(root, noon.Add(24*time.Hour+time.Second)); err != nil {
		t.Errorf("a day later: %v", err)
	}
}

// One that failed is tried again in two hours, four times, then tomorrow;
// one SimpleFIN refused is told once and not asked again until connected.
func TestSyncTriesAgainAndStopsWhenRefused(t *testing.T) {
	root := home(t)
	down := errors.New("SimpleFIN didn't answer: try again in a minute")
	n := bank(t, reads(), &down)
	now := noon
	for i := 1; i <= maxTries; i++ {
		if _, err := Sync(context.Background(), root, only, now, true); err == nil {
			t.Fatal("no error")
		}
		next := Load(root).Next
		if i < maxTries && !next.Equal(now.Add(retry)) || i == maxTries && next.Day() == now.Day() {
			t.Errorf("after try %d at %v: next %v", i, now, next)
		}
		now = next
	}
	down = nil
	if _, err := Sync(context.Background(), root, only, now, true); err != nil || Load(root).Tries != 0 || Load(root).Problem != "" {
		t.Errorf("once it answers: %v %+v", err, Load(root))
	}

	down = simplefin.ErrRefused
	out, err := Sync(context.Background(), root, only, now, true)
	if !errors.Is(err, simplefin.ErrRefused) || !out.Reconnect {
		t.Errorf("refused: %+v %v", out, err)
	}
	if out, _ := Sync(context.Background(), root, only, now, true); out.Reconnect {
		t.Error("told twice")
	}
	asked := *n
	if Due(root, only, now.Add(72*time.Hour)) || *n != asked {
		t.Error("due while refused")
	}
	seen := len(Load(root).Seen)
	if err := Connected(root); err != nil {
		t.Fatal(err)
	}
	if s := Load(root); s.Refused || s.Problem != "" || len(s.Seen) != seen || seen == 0 {
		t.Errorf("connected again: %+v", s)
	}
	Due(root, only, now)
	if !Due(root, only, now.Add(48*time.Hour)) {
		t.Error("not due once connected again")
	}
}

// A bank asking to be signed in to is told on the second read in a row,
// once, and what the other banks gave still comes in.
func TestSyncSignInIsToldOnTheSecondRead(t *testing.T) {
	root := home(t)
	r := reads()
	r.Problems = []string{"Connection to Example Bank may need attention"}
	bank(t, r, nil)
	for i, want := range []bool{false, true, false} {
		out, err := Sync(context.Background(), root, only, noon.AddDate(0, 0, i), true)
		if err != nil || out.SignIn != want || i == 0 && out.Added != 3 {
			t.Errorf("read %d: %+v %v", i+1, out, err)
		}
	}
	r.Problems = nil
	if _, err := Sync(context.Background(), root, only, noon.AddDate(0, 0, 4), true); err != nil || Load(root).Asks != 0 || Load(root).Problem != "" {
		t.Errorf("once well: %v %+v", err, Load(root))
	}
}

// An account the bank no longer lists is counted, and its own left alone.
func TestSyncCountsAnAccountGoneFromTheBank(t *testing.T) {
	root := home(t)
	r := reads()
	r.Accounts = r.Accounts[:1]
	bank(t, r, nil)
	out, err := Sync(context.Background(), root, only, noon, true)
	if err != nil || out.Missing != 1 || Load(root).Problem == "" || account(t, root, "card").Balance != 50 {
		t.Errorf("%+v %v %+v", out, err, Load(root))
	}
}

// Finances saved on another device while the bank answered keep that change.
func TestSyncKeepsWhatWasSavedMeanwhile(t *testing.T) {
	root := home(t)
	r := reads()
	was := Fetch
	t.Cleanup(func() { Fetch = was })
	Fetch = func(context.Context, string, time.Time, *time.Location) (simplefin.Read, error) {
		p, err := finance.Load(finance.Path(root))
		if err != nil {
			t.Fatal(err)
		}
		p.Accounts[2].Balance = 1234
		if _, err := finance.Save(finance.Path(root), p); err != nil {
			t.Fatal(err)
		}
		return *r, nil
	}
	if out, err := Sync(context.Background(), root, only, noon, true); err != nil || out.Added != 3 {
		t.Fatalf("%+v %v", out, err)
	}
	if account(t, root, "sav").Balance != 1234 || account(t, root, "chk").Balance != 321.45 {
		t.Error("one of the two changes was lost")
	}
}

// A record that can't be read starts afresh rather than stopping the sync.
func TestLoadOfABrokenRecord(t *testing.T) {
	root := home(t)
	bank(t, reads(), nil)
	if err := os.MkdirAll(filepath.Dir(Path(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), []byte("{nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := Sync(context.Background(), root, only, noon, true); err != nil || out.Added != 3 || Load(root).Last.IsZero() {
		t.Errorf("%+v %v", out, err)
	}
}
