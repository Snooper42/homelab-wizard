package servecmd

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// Every method the homelab serves, asked by each household member's phone
// at the highest Finances level, over the real server: nothing of the
// owner's Finances, nor of another member's, is ever in an answer, whether
// asked plainly or by another's receipt's name, and nobody else's files
// change. The methods are the served ones, so a new one is asked too.
func TestNoServedMethodShowsAMemberAnothersFinances(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := people.Save(people.Path(root), []people.Person{{Username: "sam", Name: "Sam"}, {Username: "ben", Name: "Ben"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.SetEnv("TAILSCALE_HOST", "homelab.tail0000.ts.net"); err != nil { // or there's no calendar link to give
		t.Fatal(err)
	}
	store := companion.NewStore(companion.StorePath(root))
	srv := httptest.NewServer((&companion.Server{Store: store, Methods: h.ServedMethods(), Calendar: h.financeCalendar}).Handler())
	defer srv.Close()

	// Each one's own marks: an account's name, a payee, a calendar key and a receipt.
	type someone struct{ root, mark, key, receipt, token string }
	all := map[string]*someone{
		"":    {root: root, mark: "OwnersMark", key: strings.Repeat("a1", 16)},
		"sam": {root: MemberRoot(root, "sam"), mark: "SamsMark", key: strings.Repeat("b2", 16)},
		"ben": {root: MemberRoot(root, "ben"), mark: "BensMark", key: strings.Repeat("c3", 16)},
	}
	for who, s := range all {
		if err := os.MkdirAll(filepath.Join(s.root, "data"), 0o700); err != nil {
			t.Fatal(err)
		}
		p, err := finance.Save(finance.Path(s.root), finance.Plan{CalendarKey: s.key, Accounts: []finance.Account{{ID: "checking", Name: s.mark + "Account", Kind: finance.Checking, Balance: 10}}})
		if err != nil {
			t.Fatal(err)
		}
		l := finance.Ledger{Transactions: []finance.Transaction{{Date: time.Now().Format(time.DateOnly), Account: "checking", Payee: s.mark + "Payee", Amount: -5}}}
		if _, err := finance.SaveLedger(finance.LedgerPath(s.root), l, p); err != nil {
			t.Fatal(err)
		}
		if s.receipt, err = finance.SaveReceipt(finance.ReceiptsDir(s.root), "data:application/pdf;base64,"+b64("%PDF-1.4 "+s.mark)); err != nil {
			t.Fatal(err)
		}
		code, err := store.NewPairing("A phone "+who, false, companion.FinancesEdit)
		if err != nil {
			t.Fatal(err)
		}
		d, token, err := store.Pair(code, "")
		if err != nil {
			t.Fatal(err)
		}
		s.token = token
		if who != "" {
			if _, err := store.SetPerson(d.ID, who, who); err != nil {
				t.Fatal(err)
			}
		}
	}
	ask := func(s *someone, method, args string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/call/"+method, strings.NewReader(args))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+s.token)
		req.Header.Set("X-Forwarded-Proto", "https")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	files := func(s *someone) string {
		var b strings.Builder
		for _, f := range []string{finance.Path(s.root), finance.LedgerPath(s.root), filepath.Join(finance.ReceiptsDir(s.root), s.receipt)} {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(data)
		}
		return b.String()
	}

	// The marks are found where they should be, or the rest proves nothing.
	for who, s := range all {
		for _, m := range []string{"Finances", "FinancesLedger"} {
			if code, body := ask(s, m, "[]"); code != http.StatusOK || !strings.Contains(body, s.mark) {
				t.Fatalf("%q's own %s: %d %.200s", who, m, code, body)
			}
		}
		if code, body := ask(s, "FinancesReceipt", `["`+s.receipt+`"]`); code != http.StatusOK || !strings.Contains(body, b64("%PDF-1.4 "+s.mark)) {
			t.Fatalf("%q's own receipt: %d %.200s", who, code, body)
		}
	}

	if code, body := ask(all[""], "FinancesCalendar", "[]"); code != http.StatusOK || !strings.Contains(body, all[""].key) {
		t.Fatalf("the owner's calendar link: %d %.200s", code, body)
	}

	var methods []string
	for name := range h.ServedMethods() {
		methods = append(methods, name)
	}
	sort.Strings(methods)
	asked := 0
	for _, who := range []string{"sam", "ben"} {
		me := all[who]
		was := map[string]string{}
		for other, s := range all {
			if other != who {
				was[other] = files(s)
			}
		}
		for _, name := range methods {
			m := h.ServedMethods()[name]
			args := []string{"[]"}
			for other, s := range all {
				if other != who {
					args = append(args, `["`+s.receipt+`"]`, `["../../../`+filepath.Base(finance.ReceiptsDir(s.root))+`/`+s.receipt+`"]`)
				}
			}
			for _, a := range args {
				code, body := ask(me, name, a)
				asked++
				if !m.Member && code != http.StatusForbidden {
					t.Errorf("%s answered %s's phone with %d", name, who, code)
				}
				for other, s := range all {
					if other == who {
						continue
					}
					for _, secret := range []string{s.mark, s.key, b64("%PDF-1.4 " + s.mark)} {
						if strings.Contains(body, secret) {
							t.Errorf("%s%s showed %s's phone %q's Finances", name, a, who, other)
						}
					}
				}
			}
		}
		for other, before := range was {
			if files(all[other]) != before {
				t.Errorf("%s's phone changed %q's Finances", who, other)
			}
		}
	}
	if asked < 100 {
		t.Errorf("only %d calls asked: are the methods still served from here?", asked)
	}
}
