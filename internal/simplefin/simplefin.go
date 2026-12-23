// Package simplefin reads a person's bank through SimpleFIN Bridge
// (simplefin.org), opt-in: a setup code the person made there is claimed
// once for an access link, and the access link reads accounts, balances
// and transactions, read-only. The access link holds its own password: it
// is kept as a secret in .env (SIMPLEFIN_ACCESS_SECRET) and never appears
// in an error, a log or a page. docs/Bank Sync.md says why SimpleFIN.
package simplefin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Allowed is whether an address may be asked: https on SimpleFIN's own
// hosts only, so a pasted code can't send the homelab anywhere else. The
// tests answer for it.
var Allowed = func(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && (h == "simplefin.org" || strings.HasSuffix(h, ".simplefin.org"))
}

// Client asks SimpleFIN; the tests answer for it.
var Client = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var (
	// ErrCode is a setup code that isn't one: not base64 of a SimpleFIN address.
	ErrCode = errors.New("that isn't a SimpleFIN setup code: copy the whole code from simplefin.org")
	// ErrUsed is a setup code claimed before (SimpleFIN answers 403): each works once.
	ErrUsed = errors.New("SimpleFIN says that setup code was used already: make a new one at simplefin.org")
	// ErrRefused is the access link no longer let in (401, 403): turned off at simplefin.org.
	ErrRefused = errors.New("SimpleFIN no longer lets this homelab in: connect again with a new setup code")
	// ErrPayment is SimpleFIN asking for its subscription (402).
	ErrPayment = errors.New("SimpleFIN asks for its subscription to be paid, at simplefin.org")
)

// Claim swaps a setup code (base64 of a claim address on SimpleFIN) for
// the access link, once: SimpleFIN forgets the code then.
func Claim(ctx context.Context, code string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(code))
	if err != nil {
		if raw, err = base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(code), "=")); err != nil {
			return "", ErrCode
		}
	}
	claim, err := url.Parse(strings.TrimSpace(string(raw)))
	if err != nil || claim.Host == "" || !Allowed(claim) {
		return "", ErrCode
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, claim.String(), nil)
	if err != nil {
		return "", ErrCode
	}
	req.ContentLength = 0
	resp, err := Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("SimpleFIN didn't answer: try again in a minute")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusForbidden:
		return "", ErrUsed
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("SimpleFIN didn't take the setup code (%d): try again in a minute", resp.StatusCode)
	}
	access := strings.TrimSpace(string(body))
	if _, _, err := parseAccess(access); err != nil {
		return "", fmt.Errorf("SimpleFIN sent back something that isn't an access link")
	}
	return access, nil
}

// parseAccess splits an access link into its address and its user and
// password, refusing one that isn't SimpleFIN's.
func parseAccess(access string) (*url.URL, *url.Userinfo, error) {
	u, err := url.Parse(strings.TrimSpace(access))
	if err != nil || u.User == nil || u.Host == "" || !Allowed(u) {
		return nil, nil, errors.New("not a SimpleFIN access link")
	}
	who := u.User
	u.User = nil
	return u, who, nil
}

// Transaction is one of an account's, as SimpleFIN gives it: its own ID,
// the day it posted (the day it was made when it hasn't), the amount
// (money out below zero), and the bank's wording.
type Transaction struct {
	ID      string  `json:"id"`
	Date    string  `json:"date"`
	Amount  float64 `json:"amount"`
	Payee   string  `json:"payee"`
	Memo    string  `json:"memo,omitempty"`
	Pending bool    `json:"pending,omitempty"`
}

// Account is one of the bank's accounts SimpleFIN reads: its ID there (to
// match a Finances account once), its name and the bank's, its balance
// (below zero for what a card or loan owes) on its day, and its
// transactions, oldest first.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bank string `json:"bank,omitempty"`
	// Kind is what it is, where the bank says (Plaid): one of finance's
	// account kinds. SimpleFIN doesn't say.
	Kind         string        `json:"kind,omitempty"`
	Currency     string        `json:"currency,omitempty"`
	Balance      float64       `json:"balance"`
	BalanceDate  string        `json:"balanceDate,omitempty"`
	Transactions []Transaction `json:"transactions"`
	// Pending are the ones not posted yet, apart: a bank gives each another
	// ID, and often another day or amount, once it posts.
	Pending []Transaction `json:"pending,omitempty"`
}

// Read is what one read of SimpleFIN gave: each account, and what the
// bank or SimpleFIN said went wrong, in its words (a bank asking to sign
// in again at simplefin.org).
type Read struct {
	Accounts []Account `json:"accounts"`
	Problems []string  `json:"problems,omitempty"`
}

// The JSON SimpleFIN answers /accounts with (its protocol, version 1 and
// 2): amounts and balances are strings, days Unix seconds.
type wire struct {
	Errors  []string `json:"errors"`
	Errlist []struct {
		Msg string `json:"msg"`
	} `json:"errlist"`
	Connections []struct {
		ConnID string `json:"conn_id"`
		Name   string `json:"name"`
	} `json:"connections"`
	Accounts []struct {
		Org struct {
			Name   string `json:"name"`
			Domain string `json:"domain"`
		} `json:"org"`
		ConnID       string      `json:"conn_id"`
		ID           string      `json:"id"`
		Name         string      `json:"name"`
		Currency     string      `json:"currency"`
		Balance      json.Number `json:"balance"`
		BalanceDate  int64       `json:"balance-date"`
		Transactions []struct {
			ID           string      `json:"id"`
			Posted       int64       `json:"posted"`
			TransactedAt int64       `json:"transacted_at"`
			Amount       json.Number `json:"amount"`
			Description  string      `json:"description"`
			Payee        string      `json:"payee"`
			Memo         string      `json:"memo"`
			Pending      bool        `json:"pending"`
		} `json:"transactions"`
	} `json:"accounts"`
}

// Fetch reads every account with its transactions since a day, through
// the access link, in the local time zone loc for each day. Pending ones
// are kept apart (Account.Pending).
func Fetch(ctx context.Context, access string, since time.Time, loc *time.Location) (Read, error) {
	base, who, err := parseAccess(access)
	if err != nil {
		return Read{}, ErrRefused
	}
	u := *base
	u.Path = strings.TrimRight(u.Path, "/") + "/accounts"
	u.RawQuery = url.Values{"start-date": {strconv.FormatInt(since.Unix(), 10)}, "pending": {"1"}, "version": {"2"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Read{}, ErrRefused
	}
	pass, _ := who.Password()
	req.SetBasicAuth(who.Username(), pass)
	resp, err := Client.Do(req)
	if err != nil {
		// The error would name the address; say it plainly instead.
		return Read{}, errors.New("SimpleFIN didn't answer: try again in a minute")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return Read{}, ErrRefused
	case http.StatusPaymentRequired:
		return Read{}, ErrPayment
	default:
		return Read{}, fmt.Errorf("SimpleFIN didn't answer as it should (%d): try again later", resp.StatusCode)
	}
	var w wire
	dec := json.NewDecoder(io.LimitReader(resp.Body, 32<<20))
	dec.UseNumber()
	if err := dec.Decode(&w); err != nil {
		return Read{}, errors.New("SimpleFIN sent something that couldn't be read")
	}
	conn := map[string]string{}
	for _, c := range w.Connections {
		conn[c.ConnID] = c.Name
	}
	day := func(s int64) string {
		if s <= 0 {
			return ""
		}
		return time.Unix(s, 0).In(loc).Format("2006-01-02")
	}
	out := Read{Accounts: []Account{}}
	out.Problems = append(out.Problems, w.Errors...)
	for _, e := range w.Errlist {
		if e.Msg != "" {
			out.Problems = append(out.Problems, e.Msg)
		}
	}
	for _, a := range w.Accounts {
		bal, _ := a.Balance.Float64()
		acc := Account{ID: a.ID, Name: strings.TrimSpace(a.Name), Bank: a.Org.Name, Currency: a.Currency, Balance: bal, BalanceDate: day(a.BalanceDate), Transactions: []Transaction{}}
		if acc.Bank == "" {
			acc.Bank = conn[a.ConnID]
		}
		if acc.Bank == "" {
			acc.Bank = a.Org.Domain
		}
		for _, t := range a.Transactions {
			amt, err := t.Amount.Float64()
			if err != nil {
				continue
			}
			payee := strings.TrimSpace(t.Description)
			if payee == "" {
				payee = strings.TrimSpace(t.Payee)
			}
			row := Transaction{ID: t.ID, Date: day(t.Posted), Amount: amt, Payee: payee, Memo: strings.TrimSpace(t.Memo)}
			if t.Pending || t.Posted <= 0 {
				row.Pending, row.Date = true, day(max(t.TransactedAt, t.Posted))
				acc.Pending = append(acc.Pending, row)
				continue
			}
			acc.Transactions = append(acc.Transactions, row)
		}
		sort.SliceStable(acc.Transactions, func(i, j int) bool { return acc.Transactions[i].Date < acc.Transactions[j].Date })
		out.Accounts = append(out.Accounts, acc)
	}
	return out, nil
}
