package servecmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/plaid"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// homelab finances plaid: a bank connected on Plaid's page is kept in .env
// and never connected twice; a sign-in finished after the command stopped is
// picked up; the 10 places are counted; and nothing says a token.
func TestFinancesPlaid(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	out := &bytes.Buffer{}
	h, err := newCmd(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	ins, over, exchanged, removed := "ins_3", true, 0, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/link/token/create":
			fmt.Fprint(w, `{"link_token":"link-token-1","hosted_link_url":"https://secure.example.test/hl/1"}`)
		case "/link/token/get":
			if !over {
				fmt.Fprint(w, `{"link_sessions":[]}`)
				return
			}
			fmt.Fprintf(w, `{"link_sessions":[{"finished_at":"x","results":{"item_add_results":[{"public_token":"public-1","accounts":[{}],"institution":{"institution_id":%q,"name":"Bank %s"}}]}}]}`, ins, ins)
		case "/item/public_token/exchange":
			exchanged++
			fmt.Fprintf(w, `{"access_token":"access-token-%d"}`, exchanged)
		case "/item/remove":
			removed++
			fmt.Fprint(w, `{}`)
		default:
			fmt.Fprint(w, `{"accounts":[],"transactions":[]}`)
		}
	}))
	wasBase, wasEvery, wasFor := plaid.Base, plaidEvery, plaidFor
	plaid.Base, plaidEvery, plaidFor = s.URL, time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { s.Close(); plaid.Base, plaidEvery, plaidFor = wasBase, wasEvery, wasFor })
	run := func(args ...string) error {
		return h.Finances(context.Background(), append([]string{"plaid"}, args...))
	}
	banks := func() []plaid.Bank { return plaid.BanksOf(h.EnvMap()) }

	if err := run("connect"); err == nil || !strings.Contains(err.Error(), "PLAID_CLIENT_ID") {
		t.Errorf("without keys: %v", err)
	}
	for k, v := range map[string]string{plaid.ClientKey: "client-1", plaid.SecretKey: "secret-key-1"} {
		if err := h.SetEnv(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := run("connect"); err != nil || len(banks()) != 1 || banks()[0] != (plaid.Bank{Institution: "ins_3", Access: "access-token-1"}) || h.EnvMap()[banksync.LinkKey] != "" {
		t.Fatalf("connect: %v %+v", err, banks())
	}
	if !strings.Contains(out.String(), "https://secure.example.test/hl/1") || !strings.Contains(out.String(), "Bank ins_3 is connected: 1 account") {
		t.Errorf("said:\n%s", out)
	}
	if err := run("connect"); err != nil || len(banks()) != 1 || exchanged != 1 {
		t.Errorf("the same bank: %v %+v, %d exchanged", err, banks(), exchanged)
	}

	// Stopped before the sign-in was over: the next connect picks it up.
	ins, over = "ins_4", false
	if err := run("connect"); err == nil || h.EnvMap()[banksync.LinkKey] == "" {
		t.Errorf("not finished: %v", err)
	}
	over = true
	out.Reset()
	if err := run("connect"); err != nil || len(banks()) != 2 || strings.Contains(out.String(), "https://") {
		t.Errorf("picked up: %v %+v\n%s", err, banks(), out)
	}

	if err := run("reconnect"); err == nil || !strings.Contains(err.Error(), "which bank") {
		t.Errorf("reconnect which: %v", err)
	}
	if err := run("reconnect", "ins_4"); err != nil || len(banks()) != 2 || exchanged != 2 {
		t.Errorf("reconnect made another: %v %+v", err, banks())
	}
	if err := run("disconnect", "ins_4"); err != nil || removed != 0 || len(banks()) != 2 {
		t.Errorf("disconnect without --apply: %v, %d removed", err, removed)
	}
	if err := run("disconnect", "ins_4", "--apply"); err != nil || removed != 1 || len(banks()) != 1 {
		t.Errorf("disconnect: %v, %d removed, %+v", err, removed, banks())
	}
	out.Reset()
	if err := run(); err != nil || !strings.Contains(out.String(), "1 bank connected through Plaid; 2 of the Trial plan's 10 used") {
		t.Errorf("the list: %v\n%s", err, out)
	}
	for i := range 8 {
		if err := banksync.NoteBank(root, fmt.Sprintf("ins_9%d", i), "x", true); err != nil {
			t.Fatal(err)
		}
	}
	ins = "ins_5"
	if err := run("connect"); err == nil || !strings.Contains(err.Error(), "10 banks") {
		t.Errorf("an 11th: %v", err)
	}
	if err := run("sing"); err == nil {
		t.Error("an unknown part ran")
	}
	for _, no := range []string{"access-token", "secret-key", "public-1", "link-token"} {
		if strings.Contains(out.String(), no) {
			t.Errorf("said %q:\n%s", no, out)
		}
	}
}
