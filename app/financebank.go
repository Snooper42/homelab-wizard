package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/plaid"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// bankKey keeps SimpleFIN's access link in .env (0600): it holds the
// password SimpleFIN gave this homelab, so it is a secret, never on a page,
// a log, an error, or the phone.
const bankKey = banksync.Key

// FinancesBank says whether a bank is connected.
func (a *App) FinancesBank() banksync.BankState {
	return banksync.StateOf(a.root, bankLinks(a.root))
}

// FinancesConnectBank claims a SimpleFIN setup code for its access link
// and keeps the link in .env. Only at the computer (companion.OnlyOnHost):
// the code and the link never pass through a page or a phone.
func (a *App) FinancesConnectBank(code string) (banksync.BankState, error) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return banksync.ReadForScreen(ctx, a.root, bankLinks(a.root), time.Now())
}

// FinancesSync is the daily read of the banks, now (read), or only how it
// stands: what is new waits under To review. A phone may ask it too.
func (a *App) FinancesSync(read bool) (banksync.Quick, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	q, err := banksync.SyncNow(ctx, a.root, bankLinks(a.root), time.Now(), read)
	if q.Added > 0 {
		history.Record(a.root, history.Entry{Kind: "finances", Who: history.ThisComputer, Text: "Synced the bank"})
	}
	return q, err
}

// FinancesTurnOffBank forgets the access link: nothing is asked of
// SimpleFIN again until a new setup code. What came in stays.
func (a *App) FinancesTurnOffBank() (banksync.BankState, error) {
	if err := setBankLink(a.root, ""); err != nil {
		return a.FinancesBank(), err
	}
	return a.FinancesBank(), nil
}

// FinancesPlaidKeys keeps the household's Plaid keys in .env. Only at the
// computer, as every secret typed in; a sign-in says when Plaid refuses them.
func (a *App) FinancesPlaidKeys(client, secret string) (banksync.BankState, error) {
	keys := plaid.Keys{Client: strings.TrimSpace(client), Secret: strings.TrimSpace(secret)}
	if !keys.Set() || strings.ContainsAny(keys.Client+keys.Secret, " \t\r\n") {
		return a.FinancesBank(), errors.New("paste both keys from dashboard.plaid.com")
	}
	if err := setBankEnv(a.root, plaid.ClientKey, keys.Client); err != nil {
		return a.FinancesBank(), err
	}
	err := setBankEnv(a.root, plaid.SecretKey, keys.Secret)
	return a.FinancesBank(), err
}

// FinancesPlaidSignIn gives Plaid's page: to connect a bank on, or, with a
// connected one's ID, to sign in to it again. The screen opens it beside
// itself; none means one signed in to earlier is picked up (FinancesPlaidCheck).
func (a *App) FinancesPlaidSignIn(bank string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return a.signIn.Begin(ctx, a.root, bankLinks(a.root), core.Env(a.root)[banksync.LinkKey], bank, a.setBankEnv)
}

// FinancesPlaidCheck asks how the sign-in under way went, and keeps the bank
// once it is over. The screen asks every few seconds while it waits.
func (a *App) FinancesPlaidCheck() (banksync.BankSignIn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := a.signIn.Check(ctx, a.root, bankLinks(a.root), a.setBankEnv)
	if out.Over {
		out.State = a.FinancesBank()
	}
	return out, err
}

func (a *App) setBankEnv(key, value string) error { return setBankEnv(a.root, key, value) }

// FinancesPlaidDisconnect ends one bank's connection. What came in stays.
func (a *App) FinancesPlaidDisconnect(bank string) (banksync.BankState, error) {
	banks := bankLinks(a.root)
	b, ok := banks.PlaidBank(bank)
	if !ok {
		return a.FinancesBank(), banksync.ErrBankGone
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := plaid.Remove(ctx, banks.Keys, b.Access); err != nil {
		return a.FinancesBank(), err
	}
	left := slices.DeleteFunc(banks.Plaid, func(x plaid.Bank) bool { return x.Institution == bank })
	err := setBankEnv(a.root, plaid.BanksKey, plaid.Write(left))
	return a.FinancesBank(), err
}

// claimBank is SimpleFIN's; the tests answer for it.
var claimBank = simplefin.Claim

// setBankLink writes the access link into .env, or empties it.
func setBankLink(root, access string) error { return setBankEnv(root, bankKey, access) }

// setBankEnv keeps one of the bank connection's secrets in .env (0600).
func setBankEnv(root, key, value string) error {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return err
	}
	if !env.Exists() {
		return errors.New(".env does not exist yet; start the homelab first")
	}
	env.Set(key, value)
	if err := env.Save(); err != nil {
		return errors.New("couldn't keep the bank connection in .env")
	}
	return nil
}
