package banksync

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/plaid"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

const (
	waiting = `{"link_sessions":[]}`
	closed  = `{"link_sessions":[{"finished_at":"x"}]}`
	joined  = `{"link_sessions":[{"finished_at":"x","results":{"item_add_results":[{"public_token":"p","accounts":[{}],"institution":{"institution_id":"ins_4","name":"Other Bank"}}]}}]}`
)

// plaidPage answers for Plaid while a household signs in; look is how the sign-in stands.
func plaidPage(t *testing.T, look string) map[string]string {
	t.Helper()
	says := map[string]string{
		"/link/token/create":          `{"link_token":"link-1","hosted_link_url":"https://plaid.example.test/x"}`,
		"/link/token/get":             look,
		"/item/public_token/exchange": `{"access_token":"access-2"}`,
	}
	plaidSays(t, says)
	return says
}

// What a screen is told of the banks names them and never holds a link, a key or a token.
func TestStateOfSaysNothingSecret(t *testing.T) {
	var fine error
	root, banks := both(t, &fine)
	banks.Plaid = append(banks.Plaid, plaid.Bank{Institution: "ins_9", Access: "access-9"})
	st := StateOf(root, banks)
	if !st.On || !st.SimpleFIN || !st.Plaid || st.Refused || len(st.Banks) != 2 || st.Left != plaid.MaxBanks-2 {
		t.Fatalf("%+v", st)
	}
	if st.Banks[0].Name != "Example Bank" || st.Banks[1].Name != "A bank" {
		t.Errorf("names: %+v", st.Banks)
	}
	b, _ := json.Marshal(st)
	for _, secret := range []string{link, "access-1", "access-9"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("it says %q", secret)
		}
	}
	if st := StateOf(t.TempDir(), Banks{}); st.On || st.Banks == nil || st.Left != plaid.MaxBanks {
		t.Errorf("none connected: %+v", st)
	}
}

// A new bank: waited for through a hiccup, kept once, and nothing left under way.
func TestSignInConnectsABankOnce(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	banks := Banks{Keys: plaid.Keys{Client: "c", Secret: "s"}}
	says, kept := plaidPage(t, waiting), map[string]string{}
	save := func(k, v string) error { kept[k] = v; return nil }
	var s SignIn
	if _, err := s.Check(ctx, root, banks, save); err == nil {
		t.Error("checked with none under way")
	}
	if _, err := s.Begin(ctx, root, Banks{}, "", "", save); !errors.Is(err, plaid.ErrNoKeys) {
		t.Errorf("begun without keys: %v", err)
	}
	if u, err := s.Begin(ctx, root, banks, "", "", save); err != nil || u != "https://plaid.example.test/x" {
		t.Fatalf("%q %v", u, err)
	}
	for _, look := range []string{waiting, ""} { // not over yet; Plaid doesn't answer
		says["/link/token/get"] = look
		if out, err := s.Check(ctx, root, banks, save); err != nil || out.Over {
			t.Errorf("answer %q: %+v %v", look, out, err)
		}
	}
	says["/link/token/get"] = joined
	exchange := says["/item/public_token/exchange"]
	says["/item/public_token/exchange"] = ""
	if out, err := s.Check(ctx, root, banks, save); err == nil || out.Over || kept[plaid.BanksKey] != "" {
		t.Errorf("kept without its token: %+v %v", out, err)
	}
	says["/item/public_token/exchange"] = exchange
	out, err := s.Check(ctx, root, banks, save)
	if err != nil || !out.Over || len(out.Names) != 1 || out.Names[0] != "Other Bank" || kept[plaid.BanksKey] != "ins_4:access-2" || kept[LinkKey] != "" {
		t.Errorf("%+v %v, kept %v", out, err, kept)
	}
	if _, err := s.Check(ctx, root, banks, save); err == nil {
		t.Error("still under way once over")
	}
}

// Closed without a bank: said, and its token is let go. One finished after its
// screen was closed is picked up with no second page.
func TestSignInClosedAndPickedUp(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	banks := Banks{Keys: plaid.Keys{Client: "c", Secret: "s"}}
	says, kept := plaidPage(t, closed), map[string]string{}
	save := func(k, v string) error { kept[k] = v; return nil }
	var s SignIn
	if _, err := s.Begin(ctx, root, banks, "", "", save); err != nil || kept[LinkKey] != "link-1" {
		t.Fatalf("%v, kept %v", err, kept)
	}
	if _, err := s.Check(ctx, root, banks, save); err == nil || !strings.Contains(err.Error(), "closed") || kept[LinkKey] != "" {
		t.Errorf("closed: %v, kept %v", err, kept)
	}
	says["/link/token/get"] = joined
	if u, err := s.Begin(ctx, root, banks, "link-0", "", save); err != nil || u != "" {
		t.Fatalf("a second page for one already signed in to: %q %v", u, err)
	}
	if out, err := s.Check(ctx, root, banks, save); err != nil || !out.Over || len(out.Names) != 1 {
		t.Errorf("picked up: %+v %v", out, err)
	}
}

// Signed in to again: the same connection, over only once the bank answers.
func TestSignInAgainKeepsTheConnection(t *testing.T) {
	bad := plaid.ErrSignIn
	ctx := context.Background()
	root, banks := both(t, &bad)
	plaidPage(t, closed)
	save := func(k, _ string) error { t.Errorf("wrote %s", k); return nil }
	var s SignIn
	if _, err := s.Begin(ctx, root, banks, "", "ins_7", save); !errors.Is(err, ErrBankGone) {
		t.Errorf("a bank not connected: %v", err)
	}
	for _, want := range []error{plaid.ErrSignIn, nil} {
		bad = want
		if u, err := s.Begin(ctx, root, banks, "", "ins_3", save); err != nil || u == "" {
			t.Fatalf("%q %v", u, err)
		}
		if out, err := s.Check(ctx, root, banks, save); !errors.Is(err, want) || out.Over != (want == nil) {
			t.Errorf("the bank says %v: %+v %v", want, out, err)
		}
	}
	// Disconnected on the Mac while its page was open on a phone.
	if _, err := s.Begin(ctx, root, banks, "", "ins_3", save); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Check(ctx, root, Banks{Keys: banks.Keys}, save); !errors.Is(err, ErrBankGone) {
		t.Errorf("gone meanwhile: %v", err)
	}
}

// To match accounts: what one bank gave is shown, and why the other didn't.
func TestReadForScreen(t *testing.T) {
	ctx := context.Background()
	if _, err := ReadForScreen(ctx, t.TempDir(), Banks{}, noon); err == nil {
		t.Error("read with no bank connected")
	}
	var fine error
	root, banks := both(t, &fine)
	refused := error(simplefin.ErrRefused)
	bank(t, checkingOnly(), &refused)
	r, err := ReadForScreen(ctx, root, banks, noon)
	if err != nil || len(r.Accounts) != 1 || len(r.Problems) != 1 {
		t.Errorf("one of two: %+v %v", r, err)
	}
	fine = errors.New("Plaid didn't answer")
	if _, err := ReadForScreen(ctx, root, banks, noon); err == nil {
		t.Error("neither answered, and nothing was said")
	}
}

// A payment paid before is known by its payee, and the due day it took isn't taken twice.
func TestNewPayerLearnsFromThePast(t *testing.T) {
	y := newPayer(plan(), []finance.Transaction{
		{Date: "2026-06-02", Payee: "Example Power", Payment: "power"},
		{Date: "2026-06-03", Payee: "Corner Cafe"},
	}, map[string][]string{"power": {"2026-05-01", "2026-06-01"}})
	if !y.learned[payeeKey("Example Power")+"\x00power"] || len(y.learned) != 1 {
		t.Errorf("learned %v", y.learned)
	}
	if !y.taken["power 2026-06-01"] || len(y.taken) != 1 {
		t.Errorf("taken %v", y.taken)
	}
}
