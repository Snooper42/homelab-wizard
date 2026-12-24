package plaid

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var keys = Keys{"client-1", "secret-1"}

// serve stands in for Plaid: answer gives each path's status and body.
func serve(t *testing.T, answer func(path string, body map[string]any) (int, string)) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PLAID-CLIENT-ID") != keys.Client || r.Header.Get("PLAID-SECRET") != keys.Secret || r.Method != http.MethodPost {
			t.Errorf("%s asked as %v", r.URL.Path, r.Header)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		code, text := answer(r.URL.Path, body)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(text))
	}))
	was := Base
	Base = s.URL
	t.Cleanup(func() { Base = was; s.Close() })
}

func TestBanksInEnv(t *testing.T) {
	banks := []Bank{{"ins_3", "access-a"}, {"ins_4", "access-b"}}
	got := BanksOf(map[string]string{BanksKey: Write(banks)})
	if len(got) != 2 || got[0] != banks[0] || got[1] != banks[1] {
		t.Errorf("read back %+v", got)
	}
	if got := BanksOf(map[string]string{BanksKey: " ,nonsense, :x, ins_1:"}); len(got) != 0 {
		t.Errorf("made up %+v", got)
	}
	if KeysOf(map[string]string{ClientKey: "x"}).Set() {
		t.Error("set with one key")
	}
	if _, err := Start(context.Background(), Keys{}, ""); !errors.Is(err, ErrNoKeys) {
		t.Errorf("no keys: %v", err)
	}
}

// A new bank asks for its products; one signed in to again only names its
// own connection, so it never becomes a second one.
func TestStart(t *testing.T) {
	var sent map[string]any
	serve(t, func(path string, body map[string]any) (int, string) {
		sent = body
		return 200, `{"link_token":"link-1","hosted_link_url":"https://secure.example.test/hl/1"}`
	})
	l, err := Start(context.Background(), keys, "")
	if err != nil || l.Token != "link-1" || l.URL == "" || sent["products"] == nil || sent["access_token"] != nil || sent["hosted_link"] == nil {
		t.Errorf("new: %+v %v %v", l, err, sent)
	}
	if _, err := Start(context.Background(), keys, "access-a"); err != nil || sent["products"] != nil || sent["access_token"] != "access-a" {
		t.Errorf("again: %v %v", err, sent)
	}
	serve(t, func(string, map[string]any) (int, string) { return 200, `{"link_token":"link-1"}` })
	if _, err := Start(context.Background(), keys, ""); err == nil {
		t.Error("no page, and no error")
	}
}

func TestLookAndExchange(t *testing.T) {
	answer := `{"link_sessions":[]}`
	serve(t, func(path string, body map[string]any) (int, string) {
		if path == "/item/public_token/exchange" {
			if body["public_token"] != "public-1" {
				t.Errorf("exchanged %v", body)
			}
			return 200, `{"access_token":"access-1","item_id":"i"}`
		}
		return 200, answer
	})
	ctx := context.Background()
	if over, banks, err := Look(ctx, keys, "link-1"); over || banks != nil || err != nil {
		t.Errorf("not begun: %v %v %v", over, banks, err)
	}
	answer = `{"link_sessions":[{"finished_at":"2026-06-01T00:00:00Z","results":{"item_add_results":[{"public_token":"public-1","accounts":[{},{}],"institution":{"institution_id":"ins_3","name":"Example Bank"}}]}}]}`
	over, banks, err := Look(ctx, keys, "link-1")
	if !over || err != nil || len(banks) != 1 || banks[0] != (Signed{"ins_3", "Example Bank", "public-1", 2}) {
		t.Errorf("signed in: %v %+v %v", over, banks, err)
	}
	if access, err := Exchange(ctx, keys, "public-1"); err != nil || access != "access-1" {
		t.Errorf("exchange: %q %v", access, err)
	}
}

// A read has every page, money out below zero, a card's debt below zero,
// each balance on the day Plaid last read the bank, and what is pending apart.
func TestFetch(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	serve(t, func(path string, body map[string]any) (int, string) {
		if body["access_token"] != "access-1" {
			t.Errorf("%s with %v", path, body)
		}
		if path == "/item/get" {
			return 200, `{"item":{},"status":{"transactions":{"last_successful_update":"2026-06-14T09:00:00Z"}}}`
		}
		if body["start_date"] != "2026-03-17" || body["end_date"] != "2026-06-15" {
			t.Errorf("asked from %v to %v", body["start_date"], body["end_date"])
		}
		accounts := `"total_transactions":4,"accounts":[{"account_id":"A","name":"Checking","type":"depository","balances":{"current":100.5,"iso_currency_code":"USD"}},
			{"account_id":"C","name":"Card","type":"credit","balances":{"current":75}},{"account_id":"N","name":"New","type":"depository","balances":{"current":null}}]`
		if body["options"].(map[string]any)["offset"].(float64) == 0 {
			return 200, `{` + accounts + `,"transactions":[
				{"transaction_id":"t2","account_id":"A","amount":12.34,"date":"2026-06-12","merchant_name":"Corner Bakery","original_description":"CORNER BAKERY 0042"},
				{"transaction_id":"p","account_id":"A","amount":5,"date":"2026-06-14","pending":true,"name":"Kiosk"}]}`
		}
		return 200, `{` + accounts + `,"transactions":[
			{"transaction_id":"t1","account_id":"A","amount":-2000,"date":"2026-06-01","original_description":"PAYROLL"},
			{"transaction_id":"c1","account_id":"C","amount":9.99,"date":"2026-06-02","name":"Netflix"}]}`
	})
	r, err := Fetch(context.Background(), keys, "access-1", now.AddDate(0, 0, -90), now)
	if err != nil || len(r.Accounts) != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	a, c, n := r.Accounts[0], r.Accounts[1], r.Accounts[2]
	if a.ID != "plaid:A" || a.Balance != 100.5 || a.BalanceDate != "2026-06-14" || a.Currency != "USD" || len(a.Transactions) != 2 {
		t.Fatalf("checking: %+v", a)
	}
	if a.Transactions[0].Amount != 2000 || a.Transactions[0].Payee != "PAYROLL" || a.Transactions[1].Amount != -12.34 || a.Transactions[1].Payee != "Corner Bakery" {
		t.Errorf("its transactions: %+v", a.Transactions)
	}
	if len(a.Pending) != 1 || a.Pending[0].Amount != -5 || a.Pending[0].Payee != "Kiosk" || len(c.Pending) != 0 {
		t.Errorf("pending %+v, %+v", a.Pending, c.Pending)
	}
	if c.Balance != -75 || len(c.Transactions) != 1 || n.BalanceDate != "" {
		t.Errorf("the card %+v, one with no balance %+v", c, n)
	}
}

// What goes wrong is said plainly, and never with a key, a token or Plaid's own words.
func TestErrors(t *testing.T) {
	for code, want := range map[string]error{"ITEM_LOGIN_REQUIRED": ErrSignIn, "INVALID_API_KEYS": ErrKeys, "PRODUCT_NOT_READY": ErrNotReady, "RATE_LIMIT_EXCEEDED": nil, "x secret-1 access-1": nil} {
		serve(t, func(string, map[string]any) (int, string) {
			return 400, `{"error_code":"` + code + `","error_message":"secret-1 access-1 words"}`
		})
		_, err := Fetch(context.Background(), keys, "access-1", time.Now(), time.Now())
		if err == nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%s: %v", code, err)
		}
		if strings.Contains(err.Error(), "secret-1") || strings.Contains(err.Error(), "access-1") {
			t.Errorf("%s says a secret: %v", code, err)
		}
	}
	serve(t, func(string, map[string]any) (int, string) { return 200, `not json` })
	if err := Remove(context.Background(), keys, "access-1"); err == nil {
		t.Error("nonsense taken")
	}
	Base = "http://127.0.0.1:1"
	if err := Remove(context.Background(), keys, "access-1"); err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("no answer: %v", err)
	}
}

// An account comes in as its own kind: an IRA is never a plain brokerage account, nor savings checking.
func TestKindOf(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"depository", "checking"}: "checking", {"depository", "money market"}: "savings", {"depository", "hsa"}: "savings",
		{"credit", "credit card"}: "card", {"loan", "mortgage"}: "loan",
		{"investment", "roth ira"}: "retirement", {"investment", "401k"}: "retirement", {"brokerage", "brokerage"}: "investment",
		{"other", ""}: "",
	} {
		if got := kindOf(in[0], in[1]); got != want {
			t.Errorf("%v is %q, want %q", in, got, want)
		}
	}
}
