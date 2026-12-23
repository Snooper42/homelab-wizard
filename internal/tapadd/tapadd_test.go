package tapadd

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
)

const base = "https://homelab.example.test"

func homelab(t *testing.T, accounts ...finance.Account) (string, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("TZ=UTC\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if accounts == nil { // The usual ones.
		accounts = []finance.Account{{ID: "chk", Name: "Chase Checking", Kind: "checking"}, {ID: "fre", Name: "Freedom", Kind: "card", Institution: "chase"}, {ID: "gold", Name: "Amex Gold", Kind: "card"}}
	}
	if _, err := finance.Save(finance.Path(root), finance.Plan{Rev: "new", Accounts: accounts}); err != nil {
		t.Fatal(err)
	}
	l, err := Set(root, base, "on")
	if err != nil || !l.On || l.URL != base+"/finances/add" || len(l.Key) != 48 {
		t.Fatalf("turned on: %+v %v", l, err)
	}
	return root, l.Key
}

func sent(shop, amount, card string) []byte {
	b, _ := json.Marshal(Tap{Shop: shop, Amount: amount, Card: card})
	return b
}

func ledger(t *testing.T, root string) []finance.Transaction {
	t.Helper()
	l, err := finance.LoadLedger(finance.LedgerPath(root))
	if err != nil {
		t.Fatal(err)
	}
	return l.Transactions
}

func TestATapIsAdded(t *testing.T) {
	root, key := homelab(t)
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	k := &Taker{Root: root, Now: func() time.Time { return now }}
	said, err := k.Add(key, sent("Corner\n Market ", "$1,012.34", "Amex Gold Card"))
	if err != nil || said != "Added: Corner Market, 1012.34" {
		t.Fatalf("%q %v", said, err)
	}
	got := ledger(t, root)
	if len(got) != 1 || got[0].Payee != "Corner Market" || got[0].Amount != -1012.34 || got[0].Account != "gold" || got[0].Date != "2026-12-23" || !got[0].Review || got[0].Unsure || got[0].Tap != "Amex Gold Card" {
		t.Fatalf("%+v", got)
	}
	// The Shortcut run again is the same purchase; one like it later is another.
	if said, err := k.Add(key, sent("Corner Market", "$1,012.34", "Amex Gold Card")); err != nil || !strings.HasPrefix(said, "Already added") || len(ledger(t, root)) != 1 {
		t.Errorf("sent twice: %q %v", said, err)
	}
	now = now.Add(5 * time.Minute)
	if _, err := k.Add(key, sent("Corner Market", "$1,012.34", "Amex Gold Card")); err != nil || len(ledger(t, root)) != 2 {
		t.Errorf("bought again: %v", err)
	}
}

func TestOnlyItsKeyAdds(t *testing.T) {
	root, key := homelab(t)
	k := &Taker{Root: root}
	for _, bad := range []string{"", "x", strings.Repeat("0", 48), key + "0"} {
		if _, err := k.Add(bad, sent("Cafe", "4", "")); !errors.Is(err, ErrKey) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	again, err := Set(root, base, "on")
	if err != nil || again.Key == key {
		t.Fatalf("a new key: %v", err)
	}
	if _, err := k.Add(key, sent("Cafe", "4", "")); !errors.Is(err, ErrKey) {
		t.Errorf("the old key: %v", err)
	}
	if l, err := Set(root, base, ""); err != nil || l != again {
		t.Errorf("how it stands: %+v %v", l, err)
	}
	if l, err := Set(root, base, "off"); err != nil || l.On || l.Key != "" {
		t.Errorf("off: %+v %v", l, err)
	}
	for _, tried := range []string{again.Key, ""} {
		if _, err := k.Add(tried, sent("Cafe", "4", "")); !errors.Is(err, ErrKey) {
			t.Errorf("turned off: %v", err)
		}
	}
	if len(ledger(t, root)) != 0 {
		t.Error("something was added")
	}
	if st, err := os.Stat(filepath.Join(root, ".env")); err != nil || st.Size() == 0 {
		t.Errorf(".env: %v", err)
	}
}

func TestWhatCannotBeSet(t *testing.T) {
	root, _ := homelab(t)
	if _, err := Set(root, "", "on"); err == nil || !strings.Contains(err.Error(), "Tailscale") {
		t.Errorf("nowhere to send: %v", err)
	}
	if _, err := Set(root, base, "sideways"); err == nil {
		t.Error("sideways was taken")
	}
	if _, err := Set(t.TempDir(), base, "on"); err == nil {
		t.Error("turned on with no .env")
	}
}

func TestWhatIsRefused(t *testing.T) {
	root, key := homelab(t)
	k := &Taker{Root: root}
	for _, body := range []string{"no", `{"shop":"Cafe"}`, `{"shop":"Cafe","amount":"0.00"}`, `{"shop":"Cafe","amount":"free"}`, `{"shop":"Cafe","amount":"99999999"}`} {
		if said, err := k.Add(key, []byte(body)); err == nil {
			t.Errorf("%s: %q", body, said)
		}
	}
	// No shop said, now and then: the money still went.
	if _, err := k.Add(key, sent(" ", "4.50", "")); err != nil || ledger(t, root)[0].Payee != "Apple Pay" {
		t.Errorf("no shop: %v", err)
	}
	for i := 1; i < maxHour; i++ {
		if _, err := k.Add(key, sent("Cafe "+strings.Repeat("a", i), "4.50", "")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := k.Add(key, sent("One more", "4.50", "")); err == nil || len(ledger(t, root)) != maxHour {
		t.Errorf("past the most in an hour: %v", err)
	}
	none := t.TempDir()
	if err := os.WriteFile(filepath.Join(none, ".env"), []byte("TZ=UTC\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link, err := Set(none, base, "on")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&Taker{Root: none}).Add(link.Key, sent("Cafe", "4", "")); err == nil || !strings.Contains(err.Error(), "add an account") {
		t.Errorf("no accounts: %v", err)
	}
}

func TestAmountsAsPhonesWriteThem(t *testing.T) {
	for s, want := range map[string]float64{"$12.34": 12.34, "US$1,204.50": 1204.5, "12,34 €": 12.34, "1.204,50 €": 1204.5, "5": 5, "¥1,200": 1200, "12.5": 12.5, "4.50 USD.": 4.5} {
		if got, err := money(s); err != nil || got != want {
			t.Errorf("%s: %v %v", s, got, err)
		}
	}
}

func TestACardFindsItsAccount(t *testing.T) {
	p := finance.Plan{Accounts: []finance.Account{{ID: "chk", Name: "Chase Checking", Kind: "checking"}, {ID: "fre", Name: "Freedom", Kind: "card", Institution: "chase"}, {ID: "gold", Name: "Amex Gold", Kind: "card"}, {ID: "sav", Name: "Gold Savings", Kind: "savings"}}}
	l := finance.Ledger{Transactions: []finance.Transaction{{Account: "fre", Amount: -5}, {Account: "fre", Amount: -5}, {Account: "chk", Amount: -5}, {Account: "sav", Amount: -5}}}
	for card, want := range map[string]struct {
		id   string
		sure bool
	}{
		"Amex Gold Card":     {"gold", true},
		"Chase Freedom Visa": {"fre", true},
		"Chase":              {"chk", false},
		"Apple Card":         {"fre", false},
		"":                   {"fre", false},
	} {
		if id, sure := accountFor(p, l, card); id != want.id || sure != want.sure {
			t.Errorf("%q: %s %v", card, id, sure)
		}
	}
	// Moved to another account and looked over, the next one with it goes there; one still waiting teaches nothing.
	l.Transactions = append(l.Transactions, finance.Transaction{Account: "chk", Amount: -5, Tap: "Apple Card"}, finance.Transaction{Account: "fre", Amount: -5, Tap: "apple card", Review: true})
	if id, sure := accountFor(p, l, "Apple Card"); id != "chk" || !sure {
		t.Errorf("remembered: %s %v", id, sure)
	}
	if id, sure := accountFor(finance.Plan{Accounts: []finance.Account{{ID: "sav", Kind: "savings"}}}, finance.Ledger{}, "Visa"); id != "sav" || sure {
		t.Errorf("only savings: %s %v", id, sure)
	}
	if id, _ := accountFor(finance.Plan{}, finance.Ledger{}, "Visa"); id != "" {
		t.Errorf("no accounts: %s", id)
	}
}
