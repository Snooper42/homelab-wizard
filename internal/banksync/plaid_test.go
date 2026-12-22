package banksync

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

// plaidSays answers for Plaid's own server; what it gives by path is an answer, or a status.
func plaidSays(t *testing.T, says map[string]string) *[]string {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if says[r.URL.Path] == "" {
			w.WriteHeader(500)
			return
		}
		_, _ = w.Write([]byte(says[r.URL.Path]))
	}))
	was := plaid.Base
	t.Cleanup(func() { plaid.Base = was; srv.Close() })
	plaid.Base = srv.URL
	return &asked
}

// A new bank's page: its token is kept before it opens, and none is made once the Trial plan's 10 are used.
func TestStartPlaid(t *testing.T) {
	root, banks := t.TempDir(), Banks{Keys: plaid.Keys{Client: "c", Secret: "s"}}
	asked := plaidSays(t, map[string]string{"/link/token/create": `{"link_token":"link-1","hosted_link_url":"https://plaid.example.test/x"}`})
	kept := map[string]string{}
	save := func(k, v string) error { kept[k] = v; return nil }
	if l, err := StartPlaid(context.Background(), root, banks, save); err != nil || l.URL == "" || kept[LinkKey] != "link-1" {
		t.Errorf("%+v %v, kept %v", l, err, kept)
	}
	full := errors.New("the disk is full")
	if _, err := StartPlaid(context.Background(), root, banks, func(string, string) error { return full }); !errors.Is(err, full) {
		t.Errorf("a token that couldn't be kept: %v", err)
	}
	for i := range plaid.MaxBanks { // one removed doesn't give its place back
		if err := NoteBank(root, "ins_"+string(rune('a'+i)), "Bank", true); err != nil {
			t.Fatal(err)
		}
	}
	*asked = nil
	if _, err := StartPlaid(context.Background(), root, banks, save); err == nil || len(*asked) != 0 {
		t.Errorf("an eleventh bank: %v, asked %v", err, *asked)
	}
}

// Signed in to: the access token is kept at once and its page's token let go; one that fails keeps the page's, to be picked up again.
func TestKeepSigned(t *testing.T) {
	root := t.TempDir()
	banks := Banks{Keys: plaid.Keys{Client: "c", Secret: "s"}, Plaid: []plaid.Bank{{Institution: "ins_3", Access: "access-1"}}}
	kept := map[string]string{LinkKey: "link-1"}
	save := func(k, v string) error { kept[k] = v; return nil }
	signed := []plaid.Signed{{Institution: "ins_3", Name: "Example Bank", Public: "p1", Accounts: 2}, {Institution: "ins_4", Name: "Other Bank", Public: "p2", Accounts: 1}}
	asked := plaidSays(t, nil)
	if out, err := KeepSigned(context.Background(), root, banks, signed, save); err == nil || len(out) != 1 || !out[0].Had || kept[LinkKey] != "link-1" || kept[plaid.BanksKey] != "" {
		t.Errorf("Plaid down: %+v %v, kept %v", out, err, kept)
	}
	asked = plaidSays(t, map[string]string{"/item/public_token/exchange": `{"access_token":"access-2"}`})
	out, err := KeepSigned(context.Background(), root, banks, signed, save)
	if err != nil || len(out) != 2 || out[1].Had || kept[plaid.BanksKey] != "ins_3:access-1,ins_4:access-2" || kept[LinkKey] != "" {
		t.Errorf("%+v %v, kept %v", out, err, kept)
	}
	if len(*asked) != 1 || Load(root).Banks["ins_4"] != "Other Bank" || Load(root).BanksEver != 1 {
		t.Errorf("asked %v, noted %+v", *asked, Load(root))
	}
}

// Signed in to again: its warning goes only once the bank answers.
func TestSignedAgain(t *testing.T) {
	bad := plaid.ErrSignIn
	root, banks := both(t, &bad)
	if _, _, _ = ReadAll(context.Background(), root, Banks{Keys: banks.Keys, Plaid: banks.Plaid}, noon); !Load(root).Again["ins_3"] {
		t.Fatal("a bank that wants a sign-in isn't marked")
	}
	if err := SignedAgain(context.Background(), root, banks.Keys, banks.Plaid[0]); !errors.Is(err, plaid.ErrSignIn) || !Load(root).Again["ins_3"] {
		t.Errorf("not signed in yet: %v", err)
	}
	bad = nil
	if err := SignedAgain(context.Background(), root, banks.Keys, banks.Plaid[0]); err != nil || Load(root).Again["ins_3"] {
		t.Errorf("signed in: %v, %+v", err, Load(root).Again)
	}
}
