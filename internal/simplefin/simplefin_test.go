package simplefin

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// fakeBridge is a SimpleFIN Bridge on this machine: a claim address that
// works once, and /accounts behind the user and password it hands out.
func fakeBridge(t *testing.T, accounts func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *int) {
	t.Helper()
	claims := 0
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/claim/abc" && r.Method == http.MethodPost:
			claims++
			if claims > 1 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			u, _ := url.Parse(srv.URL + "/simplefin")
			u.User = url.UserPassword("user1", "s3cret-pass")
			_, _ = io.WriteString(w, u.String())
		case r.URL.Path == "/simplefin/accounts":
			if u, p, ok := r.BasicAuth(); !ok || u != "user1" || p != "s3cret-pass" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			accounts(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	allowed, client := Allowed, Client
	Allowed = func(u *url.URL) bool { return u.Scheme == "https" && u.Host == strings.TrimPrefix(srv.URL, "https://") }
	Client = srv.Client()
	t.Cleanup(func() { Allowed, Client = allowed, client })
	return srv, &claims
}

func codeFor(addr string) string { return base64.StdEncoding.EncodeToString([]byte(addr)) }

func TestClaimSwapsTheCodeOnceForAnAccessLink(t *testing.T) {
	srv, claims := fakeBridge(t, func(http.ResponseWriter, *http.Request) {})
	access, err := Claim(context.Background(), " "+codeFor(srv.URL+"/claim/abc")+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(access, "user1:s3cret-pass@") || !strings.HasSuffix(access, "/simplefin") {
		t.Errorf("access link %q", access)
	}
	// A second claim of the same code: SimpleFIN refuses it, and the error says to make a new one.
	if _, err := Claim(context.Background(), codeFor(srv.URL+"/claim/abc")); !errors.Is(err, ErrUsed) {
		t.Errorf("second claim: %v, want ErrUsed", err)
	}
	if *claims != 2 {
		t.Errorf("claims %d", *claims)
	}
}

func TestClaimRefusesWhatIsNotSimpleFINs(t *testing.T) {
	for name, code := range map[string]string{
		"not base64":     "not a code!",
		"plain http":     codeFor("http://beta-bridge.simplefin.org/simplefin/claim/x"),
		"another host":   codeFor("https://example.com/claim/x"),
		"lookalike host": codeFor("https://simplefin.org.example.com/claim/x"),
		"empty":          "",
	} {
		if _, err := Claim(context.Background(), code); !errors.Is(err, ErrCode) {
			t.Errorf("%s: %v, want ErrCode", name, err)
		}
	}
	// SimpleFIN's own hosts pass the check (nothing is asked here: only the check).
	for _, h := range []string{"https://bridge.simplefin.org/x", "https://beta-bridge.simplefin.org/x", "https://simplefin.org/x"} {
		u, _ := url.Parse(h)
		if !Allowed(u) {
			t.Errorf("%s refused", h)
		}
	}
}

const answer = `{
  "errors": ["Connection to Example Credit Union may need attention"],
  "accounts": [
    {"org": {"name": "Example Bank", "domain": "example.com"}, "id": "ACT-1", "name": "Everyday Checking", "currency": "USD",
     "balance": "1520.07", "available-balance": "1500.00", "balance-date": 1764849600,
     "transactions": [
       {"id": "T2", "posted": 1764763200, "amount": "-12.50", "description": "SQ *BLUE BOTTLE 0423 OAKLAND CA", "memo": "card 1234"},
       {"id": "T1", "posted": 1764590400, "amount": "2500.00", "description": "PAYROLL ACME"},
       {"id": "T3", "posted": 0, "transacted_at": 1764849600, "amount": "-4.00", "description": "PENDING THING", "pending": true}
     ]},
    {"org": {"domain": "card.example.com"}, "id": "ACT-2", "name": "Rewards Card", "currency": "USD",
     "balance": "-640.10", "balance-date": 1764849600, "transactions": []}
  ]
}`

func TestFetchReadsAccountsBalancesAndPostedTransactions(t *testing.T) {
	var asked url.Values
	srv, _ := fakeBridge(t, func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query()
		_, _ = io.WriteString(w, answer)
	})
	access, err := Claim(context.Background(), codeFor(srv.URL+"/claim/abc"))
	if err != nil {
		t.Fatal(err)
	}
	since := time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)
	got, err := Fetch(context.Background(), access, since, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if asked.Get("start-date") != "1788566400" {
		t.Errorf("start-date %q", asked.Get("start-date"))
	}
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "may need attention") {
		t.Errorf("problems %v", got.Problems)
	}
	if len(got.Accounts) != 2 {
		t.Fatalf("accounts %+v", got.Accounts)
	}
	a := got.Accounts[0]
	if a.ID != "ACT-1" || a.Name != "Everyday Checking" || a.Bank != "Example Bank" || a.Balance != 1520.07 || a.BalanceDate != "2025-12-04" {
		t.Errorf("checking %+v", a)
	}
	// The pending one is apart, on the day it was made: it comes again once posted, with an ID of its own.
	if len(a.Pending) != 1 || a.Pending[0].Amount != -4 || a.Pending[0].Date != "2025-12-04" || !a.Pending[0].Pending || a.Pending[0].Payee != "PENDING THING" {
		t.Errorf("pending %+v", a.Pending)
	}
	// Posted ones only, oldest first.
	if len(a.Transactions) != 2 || a.Transactions[0].ID != "T1" || a.Transactions[1].ID != "T2" {
		t.Fatalf("transactions %+v", a.Transactions)
	}
	if tx := a.Transactions[1]; tx.Date != "2025-12-03" || tx.Amount != -12.5 || tx.Payee != "SQ *BLUE BOTTLE 0423 OAKLAND CA" || tx.Memo != "card 1234" {
		t.Errorf("coffee %+v", tx)
	}
	// A card owes: below zero, as SimpleFIN says it; its bank named by its domain when it has no name.
	if c := got.Accounts[1]; c.Balance != -640.10 || c.Bank != "card.example.com" || c.Transactions == nil {
		t.Errorf("card %+v", c)
	}
}

func TestFetchSaysPlainlyWhatWentWrongAndNeverTheLink(t *testing.T) {
	status := http.StatusForbidden
	srv, _ := fakeBridge(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
	access, err := Claim(context.Background(), codeFor(srv.URL+"/claim/abc"))
	if err != nil {
		t.Fatal(err)
	}
	for code, want := range map[int]error{http.StatusForbidden: ErrRefused, http.StatusUnauthorized: ErrRefused, http.StatusPaymentRequired: ErrPayment} {
		status = code
		if _, err := Fetch(context.Background(), access, time.Now(), time.UTC); !errors.Is(err, want) {
			t.Errorf("%d: %v, want %v", code, err, want)
		}
	}
	status = http.StatusInternalServerError
	_, err = Fetch(context.Background(), access, time.Now(), time.UTC)
	if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "user1") {
		t.Errorf("500: %v", err)
	}
	// Nothing answering: the error doesn't carry the address, which holds the password.
	srv.Close()
	_, err = Fetch(context.Background(), access, time.Now(), time.UTC)
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("closed: %v", err)
	}
	// A link that isn't SimpleFIN's is never asked.
	if _, err := Fetch(context.Background(), "https://user:pw@example.com/simplefin", time.Now(), time.UTC); !errors.Is(err, ErrRefused) {
		t.Errorf("foreign link: %v", err)
	}
}

func TestFetchSaysWhenTheAnswerCantBeRead(t *testing.T) {
	srv, _ := fakeBridge(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "<html>") })
	access, _ := Claim(context.Background(), codeFor(srv.URL+"/claim/abc"))
	if _, err := Fetch(context.Background(), access, time.Now(), time.UTC); err == nil {
		t.Error("an answer that isn't JSON read as one")
	}
}
