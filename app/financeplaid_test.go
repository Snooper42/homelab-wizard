package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/plaid"
)

// From the bank connects a bank through Plaid: the keys go to .env and
// never come back, the page is given to the screen, the bank is kept once the
// sign-in is over, a bank is signed in to again as the same connection, and
// one ends only when Plaid says so.
func TestFinancesPlaidConnectsReconnectsAndDisconnects(t *testing.T) {
	root := t.TempDir()
	envPath := filepath.Join(root, ".env")
	if err := os.WriteFile(envPath, []byte("HOMELAB_DOMAIN=example.test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &App{root: root}
	var opened, updated []string
	over, added, signIn, removeFails, exchanged := false, true, false, true, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/link/token/create":
			if at, _ := body["access_token"].(string); at != "" {
				updated = append(updated, at)
			}
			fmt.Fprint(w, `{"link_token":"link-1","hosted_link_url":"https://secure.example.test/hl/1"}`)
		case "/link/token/get":
			switch {
			case !over:
				fmt.Fprint(w, `{"link_sessions":[]}`)
			case !added:
				fmt.Fprint(w, `{"link_sessions":[{"finished_at":"x"}]}`)
			default:
				fmt.Fprint(w, `{"link_sessions":[{"finished_at":"x","results":{"item_add_results":[{"public_token":"p","accounts":[{}],"institution":{"institution_id":"ins_3","name":"Example Bank"}}]}}]}`)
			}
		case "/item/public_token/exchange":
			exchanged++
			fmt.Fprint(w, `{"access_token":"access-1"}`)
		case "/item/remove":
			if removeFails {
				w.WriteHeader(http.StatusInternalServerError)
			}
			fmt.Fprint(w, `{}`)
		default:
			if signIn {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error_code":"ITEM_LOGIN_REQUIRED"}`)
				return
			}
			fmt.Fprint(w, `{"accounts":[],"transactions":[]}`)
		}
	}))
	was := plaid.Base
	plaid.Base = s.URL
	t.Cleanup(func() { s.Close(); plaid.Base = was })
	// The page is given to the screen, which opens it beside itself.
	signInTo := func(a *App, bank string) error {
		u, err := a.FinancesPlaidSignIn(bank)
		if u != "" {
			opened = append(opened, u)
		}
		return err
	}

	if err := signInTo(a, ""); err == nil || len(opened) != 0 {
		t.Fatalf("a sign-in without keys: %v", err)
	}
	if _, err := a.FinancesPlaidKeys("client-1", " "); err == nil {
		t.Error("one key was taken")
	}
	st, err := a.FinancesPlaidKeys(" client-1 ", "secret-key-1")
	if err != nil || !st.Plaid || st.On || st.Left != plaid.MaxBanks {
		t.Fatalf("keys: %+v %v", st, err)
	}
	if said, _ := json.Marshal(st); strings.Contains(string(said), "secret-key-1") {
		t.Errorf("the screen was given the key: %s", said)
	}
	// Windows has no owner-only bits: its files always read 0666.
	if fi, err := os.Stat(envPath); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf(".env: %v", fi.Mode())
	}
	if _, err := a.FinancesPlaidCheck(); err == nil {
		t.Error("checked with no sign-in under way")
	}

	if err := signInTo(a, ""); err != nil || len(opened) != 1 {
		t.Fatalf("sign-in: %v %v", err, opened)
	}
	if r, err := a.FinancesPlaidCheck(); err != nil || r.Over {
		t.Fatalf("over before it was: %+v %v", r, err)
	}
	// The app closed meanwhile: the next Connect keeps that sign-in, and opens no second page.
	over = true
	a = &App{root: root}
	if err := signInTo(a, ""); err != nil || len(opened) != 1 {
		t.Fatalf("picked up: %v %v", err, opened)
	}
	r, err := a.FinancesPlaidCheck()
	if err != nil || !r.Over || len(r.Names) != 1 || len(r.State.Banks) != 1 || r.State.Banks[0].Name != "Example Bank" || r.State.Left != plaid.MaxBanks-1 {
		t.Fatalf("connected: %+v %v", r, err)
	}
	if core.Env(root)[banksync.LinkKey] != "" || exchanged != 1 {
		t.Errorf("the sign-in is still kept, or was exchanged %d times", exchanged)
	}

	// The bank wants a sign-in: said by the read, then done in update mode.
	signIn = true
	if got, err := a.FinancesReadBank(); err != nil || len(got.Problems) == 0 {
		t.Errorf("read: %+v %v", got, err)
	}
	if st := a.FinancesBank(); !st.Banks[0].Again {
		t.Fatalf("not asked to sign in again: %+v", st)
	}
	if err := signInTo(a, "ins_3"); err != nil || len(updated) != 1 || updated[0] != "access-1" {
		t.Fatalf("reconnect: %v %v", err, updated)
	}
	if _, err := a.FinancesPlaidCheck(); err == nil || !a.FinancesBank().Banks[0].Again {
		t.Errorf("reconnected while the bank still refuses: %v", err)
	}
	signIn = false
	if err := signInTo(a, "ins_3"); err != nil {
		t.Fatal(err)
	}
	if r, err := a.FinancesPlaidCheck(); err != nil || !r.Over || r.State.Banks[0].Again || len(r.State.Banks) != 1 || exchanged != 1 {
		t.Errorf("reconnected: %+v %v", r, err)
	}

	// Closed without a bank: said, nothing kept.
	added = false
	if err := signInTo(a, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FinancesPlaidCheck(); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("closed: %v", err)
	}

	if st, err := a.FinancesPlaidDisconnect("ins_3"); err == nil || len(st.Banks) != 1 {
		t.Errorf("Plaid didn't end it, yet it is gone: %+v %v", st, err)
	}
	removeFails = false
	if st, err := a.FinancesPlaidDisconnect("ins_3"); err != nil || st.On || st.Left != plaid.MaxBanks-1 {
		t.Errorf("disconnect: %+v %v", st, err)
	}
	if err := signInTo(a, "ins_3"); err == nil {
		t.Error("signed in to a bank not connected")
	}
}
