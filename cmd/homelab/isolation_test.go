package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// Every call the homelab answers, asked over HTTP by one member's phone at the most it can be given: what isn't for a
// member is refused, and nothing of the household's money, nor another member's, comes back or is changed. A method added
// later is asked too.
func TestNoRouteShowsAMemberAnotherSpace(t *testing.T) {
	brother := people.Person{Username: "ben", Name: "Ben"}
	h := memberHomelab(t, []people.Person{{Username: "sam", Name: "Sam"}, brother})
	const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	// Each space says whose it is in its account, its payee and its receipt.
	picture, err := base64.StdEncoding.DecodeString(png)
	if err != nil {
		t.Fatal(err)
	}
	receipts, pictures := map[string]string{}, map[string]string{}
	roots := map[string]string{"household": h.Root, "sam": servecmd.MemberRoot(h.Root, "sam"), "ben": servecmd.MemberRoot(h.Root, "ben")}
	for who, root := range roots {
		if err := os.MkdirAll(filepath.Join(root, "data"), 0o700); err != nil {
			t.Fatal(err)
		}
		p, err := finance.Save(finance.Path(root), finance.Plan{Accounts: []finance.Account{{ID: "chk", Name: "Account of " + who, Kind: finance.Checking, Balance: 1200}}})
		if err != nil {
			t.Fatal(err)
		}
		pictures[who] = base64.StdEncoding.EncodeToString(append(append([]byte{}, picture...), "receipt of "+who...))
		if receipts[who], err = finance.SaveReceipt(finance.ReceiptsDir(root), "data:image/png;base64,"+pictures[who]); err != nil {
			t.Fatal(err)
		}
		if _, err := finance.SaveLedger(finance.LedgerPath(root), finance.Ledger{Transactions: []finance.Transaction{{Date: "2026-10-05", Account: "chk", Amount: -5, Payee: "Payee of " + who, Receipt: receipts[who]}}}, p); err != nil {
			t.Fatal(err)
		}
	}
	files := func() map[string]string {
		out := map[string]string{}
		for _, who := range []string{"household", "ben"} {
			for _, f := range []string{finance.Path(roots[who]), finance.LedgerPath(roots[who]), finance.SealedPath(roots[who])} {
				b, _ := os.ReadFile(f)
				out[f] = string(b)
			}
			list, _ := os.ReadDir(finance.ReceiptsDir(roots[who]))
			for _, e := range list {
				out[who+" receipt "+e.Name()] = "kept"
			}
		}
		return out
	}
	before := files()

	store := companion.NewStore(companion.StorePath(h.Root))
	methods := h.serveCmd().ServedMethods()
	srv := httptest.NewServer((&companion.Server{Store: store, Methods: methods}).Handler())
	defer srv.Close()
	code, err := store.NewPairing("Sam's phone", false, companion.FinancesEdit)
	if err != nil {
		t.Fatal(err)
	}
	d, token, err := store.Pair(code, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPerson(d.ID, "sam", "Sam"); err != nil {
		t.Fatal(err)
	}
	call := func(method string, args ...any) (int, string) {
		t.Helper()
		body, _ := json.Marshal(args)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/call/"+method, strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}
	leaks := func(method, out string) {
		t.Helper()
		for _, who := range []string{"household", "ben"} {
			if strings.Contains(out, "of "+who) || strings.Contains(out, pictures[who]) {
				t.Errorf("%s shows Sam the %s space: %.200s", method, who, out)
			}
		}
	}

	// Hers answers, so a refusal below isn't one of everything.
	if code, out := call("Finances"); code != 200 || !strings.Contains(out, "Account of sam") {
		t.Fatalf("her own: %d %.200s", code, out)
	}
	if code, out := call("FinancesLedger"); code != 200 || !strings.Contains(out, "Payee of sam") {
		t.Fatalf("her own ledger: %d %.200s", code, out)
	}

	if code, out := call("FinancesReceipt", receipts["sam"]); code != 200 || !strings.Contains(out, pictures["sam"]) {
		t.Fatalf("her own receipt: %d %.200s", code, out)
	}

	plan := finance.Plan{Rev: "x", Accounts: []finance.Account{{ID: "chk", Name: "Mine", Kind: finance.Checking}}}
	tries := [][]any{nil, {"household"}, {"ben"}, {"../ben"}, {plan}, {finance.Ledger{Rev: "x"}}, {"new", "x"}, {true}}
	for _, name := range []string{"", "../../../data/finance-receipts/", "../../ben/data/finance-receipts/", "..%2f..%2fben%2fdata%2ffinance-receipts%2f"} {
		tries = append(tries, []any{name + receipts["ben"]}, []any{name + receipts["household"]})
	}
	asked := 0
	for name, m := range methods {
		if !m.Member {
			if code, out := call(name); code != http.StatusForbidden {
				t.Errorf("%s answers a member's phone: %d %.200s", name, code, out)
			}
			continue
		}
		if m.Finances == "" {
			continue // the apps they use (TestAMemberSeesOnlyTheirApps)
		}
		asked++
		for _, args := range tries {
			_, out := call(name, args...)
			leaks(name, out)
		}
	}
	if asked < 12 {
		t.Errorf("only %d Finances calls asked", asked)
	}
	for f, was := range before {
		if now := files()[f]; now != was {
			t.Errorf("%s was changed from Sam's phone", f)
		}
	}
	if len(files()) != len(before) {
		t.Error("a file was added to another space")
	}
	// The one page outside the calls that shows Finances: the household's calendar, by its own key only.
	resp, err := http.Get(srv.URL + "/finances.ics?key=" + base64.RawURLEncoding.EncodeToString([]byte(token)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Error("the household's calendar opened with a member's key")
	}
}
