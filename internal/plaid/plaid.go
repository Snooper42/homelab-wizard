// Package plaid reads a household's banks through Plaid, opt-in, with the
// household's own keys (its free Trial plan: 10 bank logins ever). A bank is
// signed in to on Plaid's own page, in the browser (Hosted Link), never
// here. The keys and each bank's access token stay in .env (0600) and are in
// no error, log or page. What it reads comes in the shape SimpleFIN's does,
// so one path brings both in (internal/banksync; docs/Bank Sync.md).
package plaid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

const (
	// The household's own keys, from Plaid's dashboard, and the banks
	// connected with them (Banks), all in .env.
	ClientKey, SecretKey, BanksKey = "PLAID_CLIENT_ID", "PLAID_SECRET", "PLAID_ACCESS_SECRET"
	// MaxBanks is the Trial plan's: a bank removed doesn't give its place back.
	MaxBanks = 10
	// Prefix marks an account's ID as Plaid's, beside SimpleFIN's.
	Prefix = "plaid:"
	page   = 500
)

// Base is where Plaid answers, and Client asks it; the tests answer for both.
var (
	Base   = "https://production.plaid.com"
	Client = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

var (
	ErrNoKeys = errors.New("no Plaid keys: put PLAID_CLIENT_ID and PLAID_SECRET (production) from dashboard.plaid.com in .env")
	// ErrSignIn is a bank that wants to be signed in to again: Plaid's update mode, never a new connection.
	ErrSignIn = errors.New("the bank wants you to sign in again")
	ErrKeys   = errors.New("Plaid didn't take the keys: check PLAID_CLIENT_ID and PLAID_SECRET in .env")
	// ErrNotReady is a bank connected minutes ago, which Plaid is still reading.
	ErrNotReady = errors.New("Plaid is still reading the bank: try again in a few minutes")
)

// Keys are the household's keys at Plaid.
type Keys struct{ Client, Secret string }

// KeysOf reads them from .env's settings.
func KeysOf(env map[string]string) Keys {
	return Keys{strings.TrimSpace(env[ClientKey]), strings.TrimSpace(env[SecretKey])}
}

// Set is whether both are there.
func (k Keys) Set() bool { return k.Client != "" && k.Secret != "" }

// Bank is one connected: Plaid's ID for the institution, and its token.
type Bank struct{ Institution, Access string }

// BanksOf are the banks connected, as .env keeps them (ins_3:token,ins_4:token).
func BanksOf(env map[string]string) []Bank {
	var out []Bank
	for _, s := range strings.Split(env[BanksKey], ",") {
		if ins, access, ok := strings.Cut(strings.TrimSpace(s), ":"); ok && ins != "" && access != "" {
			out = append(out, Bank{ins, access})
		}
	}
	return out
}

// Write is the banks as .env keeps them.
func Write(banks []Bank) string {
	parts := make([]string, len(banks))
	for i, b := range banks {
		parts[i] = b.Institution + ":" + b.Access
	}
	return strings.Join(parts, ",")
}

// call asks Plaid one thing. An error never carries what was sent, nor
// Plaid's own wording: only its code.
func call(ctx context.Context, k Keys, path string, body map[string]any, into any) error {
	if !k.Set() {
		return ErrNoKeys
	}
	data, err := json.Marshal(body)
	if err != nil {
		return errors.New("couldn't ask Plaid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Base+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("couldn't ask Plaid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("PLAID-CLIENT-ID", k.Client)
	req.Header.Set("PLAID-SECRET", k.Secret)
	resp, err := Client.Do(req)
	if err != nil {
		return errors.New("Plaid didn't answer: try again in a minute")
	}
	defer resp.Body.Close()
	in := json.NewDecoder(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode != http.StatusOK {
		var said struct {
			Code string `json:"error_code"`
		}
		_ = in.Decode(&said)
		switch said.Code {
		case "ITEM_LOGIN_REQUIRED", "ACCESS_NOT_GRANTED", "NO_ACCOUNTS":
			return ErrSignIn
		case "INVALID_API_KEYS", "UNAUTHORIZED_ENVIRONMENT":
			return ErrKeys
		case "PRODUCT_NOT_READY":
			return ErrNotReady
		}
		return fmt.Errorf("Plaid didn't answer as it should (%d %s): try again later", resp.StatusCode, codeOnly(said.Code))
	}
	if err := in.Decode(into); err != nil {
		return errors.New("Plaid sent something that couldn't be read")
	}
	return nil
}

// codeOnly keeps an error code (RATE_LIMIT_EXCEEDED), and nothing that isn't one.
func codeOnly(s string) string {
	if len(s) > 60 || strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") != "" {
		return "error"
	}
	return s
}

// Link is a sign-in under way on Plaid's page: its address, and the token
// that asks how it went.
type Link struct{ URL, Token string }

// Start makes the page a bank is signed in to on: a new bank, or, with its
// access token, one that wants it again (update mode: the same connection).
func Start(ctx context.Context, k Keys, access string) (Link, error) {
	body := map[string]any{"client_name": "Homelab Wizard", "language": "en", "country_codes": []string{"US"},
		"user": map[string]any{"client_user_id": "household"}, "hosted_link": map[string]any{"url_lifetime_seconds": 1800}}
	if access != "" {
		body["access_token"] = access
	} else {
		body["products"] = []string{"transactions"}
		// Agreed to now, so reading them later needs no second sign-in.
		body["additional_consented_products"] = []string{"liabilities", "investments"}
		body["transactions"] = map[string]any{"days_requested": 90}
	}
	var got struct {
		Token string `json:"link_token"`
		URL   string `json:"hosted_link_url"`
	}
	if err := call(ctx, k, "/link/token/create", body, &got); err != nil {
		return Link{}, err
	}
	if got.Token == "" || !strings.HasPrefix(got.URL, "https://") {
		return Link{}, errors.New("Plaid didn't give a sign-in page")
	}
	return Link{got.URL, got.Token}, nil
}

// Signed is a bank signed in to: its ID and name at Plaid, how many of its
// accounts were shared, and the token to Exchange, once.
type Signed struct {
	Institution, Name, Public string
	Accounts                  int
}

// Look asks how a sign-in went: over yet or not, and the banks signed in to
// (none when it was closed, or was a bank's update).
func Look(ctx context.Context, k Keys, token string) (over bool, banks []Signed, err error) {
	var got struct {
		Sessions []struct {
			Finished string `json:"finished_at"`
			Results  struct {
				Added []struct {
					Public      string            `json:"public_token"`
					Accounts    []json.RawMessage `json:"accounts"`
					Institution struct {
						ID   string `json:"institution_id"`
						Name string `json:"name"`
					} `json:"institution"`
				} `json:"item_add_results"`
			} `json:"results"`
		} `json:"link_sessions"`
	}
	if err := call(ctx, k, "/link/token/get", map[string]any{"link_token": token}, &got); err != nil {
		return false, nil, err
	}
	for _, s := range got.Sessions {
		over = over || s.Finished != ""
		for _, a := range s.Results.Added {
			if a.Public != "" && a.Institution.ID != "" {
				banks = append(banks, Signed{a.Institution.ID, a.Institution.Name, a.Public, len(a.Accounts)})
			}
		}
	}
	return over, banks, nil
}

// Exchange swaps a sign-in's token for the bank's access token.
func Exchange(ctx context.Context, k Keys, public string) (string, error) {
	var got struct {
		Access string `json:"access_token"`
	}
	if err := call(ctx, k, "/item/public_token/exchange", map[string]any{"public_token": public}, &got); err != nil {
		return "", err
	}
	if got.Access == "" || strings.ContainsAny(got.Access, ", \n") {
		return "", errors.New("Plaid didn't give an access token")
	}
	return got.Access, nil
}

// Remove ends a bank's connection at Plaid.
func Remove(ctx context.Context, k Keys, access string) error {
	return call(ctx, k, "/item/remove", map[string]any{"access_token": access}, &struct{}{})
}

// Fetch reads one bank from since: each account, its balance as of the day
// Plaid last read the bank, and its transactions, as SimpleFIN gives them
// (money out below zero; what a card or loan owes below zero).
func Fetch(ctx context.Context, k Keys, access string, since, now time.Time) (simplefin.Read, error) {
	out := simplefin.Read{Accounts: []simplefin.Account{}}
	var item struct {
		Status struct {
			Transactions struct {
				Last time.Time `json:"last_successful_update"`
			} `json:"transactions"`
		} `json:"status"`
	}
	if err := call(ctx, k, "/item/get", map[string]any{"access_token": access}, &item); err != nil {
		return out, err
	}
	asOf := ""
	if last := item.Status.Transactions.Last; !last.IsZero() {
		asOf = last.In(now.Location()).Format(time.DateOnly)
	}
	at := map[string]int{}
	for read := 0; ; {
		var got struct {
			Total    int `json:"total_transactions"`
			Accounts []struct {
				ID       string `json:"account_id"`
				Name     string `json:"name"`
				Type     string `json:"type"`
				Subtype  string `json:"subtype"`
				Balances struct {
					Current  *float64 `json:"current"`
					Currency string   `json:"iso_currency_code"`
				} `json:"balances"`
			} `json:"accounts"`
			Transactions []struct {
				ID       string  `json:"transaction_id"`
				Account  string  `json:"account_id"`
				Amount   float64 `json:"amount"`
				Date     string  `json:"date"`
				Merchant string  `json:"merchant_name"`
				Original string  `json:"original_description"`
				Name     string  `json:"name"`
				Pending  bool    `json:"pending"`
			} `json:"transactions"`
		}
		err := call(ctx, k, "/transactions/get", map[string]any{"access_token": access, "start_date": since.Format(time.DateOnly), "end_date": now.Format(time.DateOnly),
			"options": map[string]any{"count": page, "offset": read, "include_original_description": true}}, &got)
		if err != nil {
			return out, err
		}
		for _, a := range got.Accounts {
			if _, in := at[a.ID]; in || a.ID == "" {
				continue
			}
			acc := simplefin.Account{ID: Prefix + a.ID, Name: strings.TrimSpace(a.Name), Kind: kindOf(a.Type, a.Subtype), Currency: a.Balances.Currency, Transactions: []simplefin.Transaction{}}
			if b := a.Balances.Current; b != nil {
				acc.Balance, acc.BalanceDate = *b, asOf
				if a.Type == "credit" || a.Type == "loan" {
					acc.Balance = -*b
				}
			}
			at[a.ID] = len(out.Accounts)
			out.Accounts = append(out.Accounts, acc)
		}
		for _, t := range got.Transactions {
			i, ok := at[t.Account]
			if !ok {
				continue
			}
			row, acc := simplefin.Transaction{ID: t.ID, Date: t.Date, Amount: -t.Amount, Payee: first(t.Merchant, t.Original, t.Name), Pending: t.Pending}, &out.Accounts[i]
			if t.Pending { // apart, as SimpleFIN's are
				acc.Pending = append(acc.Pending, row)
				continue
			}
			acc.Transactions = append(acc.Transactions, row)
		}
		if read += len(got.Transactions); len(got.Transactions) == 0 || read >= got.Total {
			break
		}
	}
	for i := range out.Accounts {
		l := out.Accounts[i].Transactions
		sort.SliceStable(l, func(a, b int) bool { return l[a].Date < l[b].Date })
	}
	return out, nil
}

func first(s ...string) string {
	for _, x := range s {
		if x = strings.TrimSpace(x); x != "" {
			return x
		}
	}
	return ""
}

// kindOf is an account's kind here (finance.Account.Kind) by Plaid's type
// and subtype; "" when they don't say.
func kindOf(kind, sub string) string {
	switch kind {
	case "depository":
		switch sub {
		case "savings", "money market", "cd", "hsa":
			return "savings"
		}
		return "checking"
	case "credit":
		return "card"
	case "loan":
		return "loan"
	case "investment", "brokerage":
		for _, s := range []string{"ira", "401", "403", "457", "roth", "pension", "retirement", "keogh", "thrift"} {
			if strings.Contains(sub, s) {
				return "retirement"
			}
		}
		return "investment"
	}
	return ""
}
