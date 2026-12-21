package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// bankKey keeps SimpleFIN's access link in .env (0600): it holds the
// password SimpleFIN gave this homelab, so it is a secret, never on a page,
// a log, an error, or the phone.
const bankKey = banksync.Key

// BankState is whether the household's bank is connected through
// SimpleFIN Bridge (opt-in; docs/Bank Sync.md).
type BankState struct {
	On bool `json:"on"`
}

// FinancesBank says whether a bank is connected.
func (a *App) FinancesBank() BankState {
	return BankState{On: bankLinks(a.root).On()}
}

// FinancesConnectBank claims a SimpleFIN setup code for its access link
// and keeps the link in .env. Only at the computer (companion.OnlyOnHost):
// the code and the link never pass through a page or a phone.
func (a *App) FinancesConnectBank(code string) (BankState, error) {
	if strings.TrimSpace(code) == "" {
		return a.FinancesBank(), errors.New("paste the setup code from simplefin.org")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	access, err := claimBank(ctx, code)
	if err != nil {
		return a.FinancesBank(), err
	}
	if err := setBankLink(a.root, access); err != nil {
		return a.FinancesBank(), err
	}
	// The daily read, stopped if SimpleFIN had refused the last link, starts
	// again. The link is kept whatever becomes of this: it works only once.
	_ = banksync.Connected(a.root)
	return a.FinancesBank(), nil
}

// bankLinks are the banks connected: through SimpleFIN, and through Plaid
// (homelab finances plaid connect).
func bankLinks(root string) banksync.Banks { return banksync.BanksOf(core.Env(root)) }

// FinancesReadBank reads every account SimpleFIN and Plaid see, with its balance
// and the last 90 days of posted transactions, for From the bank to bring
// in as a bank's file is (duplicates skipped, rules, planned bills).
func (a *App) FinancesReadBank() (simplefin.Read, error) {
	banks := bankLinks(a.root)
	if !banks.On() {
		return simplefin.Read{}, errors.New("no bank connected: connect one with a SimpleFIN setup code")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	read, simple, others := banksync.ReadAll(ctx, a.root, banks, time.Now())
	bad := errors.Join(simple, others)
	if len(read.Accounts) == 0 && bad != nil {
		return simplefin.Read{}, bad
	}
	if bad != nil { // the others' are shown, and why one isn't
		read.Problems = append(read.Problems, bad.Error())
	}
	return read, nil
}

// FinancesTurnOffBank forgets the access link: nothing is asked of
// SimpleFIN again until a new setup code. What came in stays.
func (a *App) FinancesTurnOffBank() (BankState, error) {
	if err := setBankLink(a.root, ""); err != nil {
		return a.FinancesBank(), err
	}
	if bankLinks(a.root).On() {
		return a.FinancesBank(), errors.New("SimpleFIN is off. Plaid's banks stay on: homelab finances plaid disconnect")
	}
	return a.FinancesBank(), nil
}

// claimBank is SimpleFIN's; the tests answer for it.
var claimBank = simplefin.Claim

// setBankLink writes the access link into .env, or empties it.
func setBankLink(root, access string) error {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return err
	}
	if !env.Exists() {
		return errors.New(".env does not exist yet; start the homelab first")
	}
	env.Set(bankKey, access)
	if err := env.Save(); err != nil {
		return errors.New("couldn't keep the bank connection in .env")
	}
	return nil
}
