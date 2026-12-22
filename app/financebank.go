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

// BankState is whether the household's bank is connected through
// SimpleFIN Bridge (opt-in; docs/Bank Sync.md).
type BankState struct {
	On bool `json:"on"`
	// SimpleFIN is whether its link is there, and Refused that it no longer
	// lets this homelab in: a new setup code connects it again.
	SimpleFIN bool `json:"simplefin"`
	Refused   bool `json:"refused,omitempty"`
	// Plaid is whether the household's keys are in .env (never the keys),
	// Left how many banks its Trial plan still takes, and Banks the ones connected.
	Plaid bool       `json:"plaid"`
	Left  int        `json:"left"`
	Banks []BankLink `json:"banks"`
}

// BankLink is a bank connected through Plaid.
type BankLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Again: it wants to be signed in to again.
	Again bool `json:"again,omitempty"`
}

// BankSignIn is how a sign-in on Plaid's page went: over yet, and the banks it connected.
type BankSignIn struct {
	Over  bool      `json:"over"`
	Names []string  `json:"names"`
	State BankState `json:"state"`
}

// FinancesBank says whether a bank is connected.
func (a *App) FinancesBank() BankState {
	b, s := bankLinks(a.root), banksync.Load(a.root)
	st := BankState{On: b.On(), SimpleFIN: b.SimpleFIN != "", Refused: b.SimpleFIN != "" && s.Refused, Plaid: b.Keys.Set(),
		Left: max(0, plaid.MaxBanks-max(s.BanksEver, len(b.Plaid))), Banks: []BankLink{}}
	for _, p := range b.Plaid {
		name := s.Banks[p.Institution]
		if name == "" {
			name = "A bank"
		}
		st.Banks = append(st.Banks, BankLink{ID: p.Institution, Name: name, Again: s.Again[p.Institution]})
	}
	return st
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
func (a *App) FinancesTurnOffBank() (BankState, error) {
	if err := setBankLink(a.root, ""); err != nil {
		return a.FinancesBank(), err
	}
	return a.FinancesBank(), nil
}

// FinancesPlaidKeys keeps the household's Plaid keys in .env. Only at the
// computer, as every secret typed in; a sign-in says when Plaid refuses them.
func (a *App) FinancesPlaidKeys(client, secret string) (BankState, error) {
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

// FinancesPlaidSignIn opens Plaid's page in the browser: to connect a bank,
// or, with a connected one's ID, to sign in to it again (Plaid's update
// mode: the same connection, never a second).
func (a *App) FinancesPlaidSignIn(bank string) error {
	banks := bankLinks(a.root)
	if !banks.Keys.Set() {
		return plaid.ErrNoKeys
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var l plaid.Link
	var err error
	if last := core.Env(a.root)[banksync.LinkKey]; bank == "" && last != "" {
		// One signed in to after its screen was closed has used one of the 10: it is kept first.
		if over, signed, err := plaid.Look(ctx, banks.Keys, last); err == nil && over && len(signed) > 0 {
			a.signIn.Lock()
			a.signIn.token, a.signIn.bank = last, ""
			a.signIn.Unlock()
			return nil
		}
	}
	if bank == "" {
		l, err = banksync.StartPlaid(ctx, a.root, banks, func(k, v string) error { return setBankEnv(a.root, k, v) })
	} else {
		b, ok := plaidBank(banks, bank)
		if !ok {
			return errors.New("that bank isn't connected any more")
		}
		l, err = plaid.Start(ctx, banks.Keys, b.Access)
	}
	if err != nil {
		return err
	}
	a.signIn.Lock()
	a.signIn.token, a.signIn.bank = l.Token, bank
	a.signIn.Unlock()
	openURL(a.ctx, l.URL)
	return nil
}

// FinancesPlaidCheck asks how the sign-in under way went, and keeps the bank
// once it is over. The screen asks every few seconds while it waits.
func (a *App) FinancesPlaidCheck() (BankSignIn, error) {
	a.signIn.Lock()
	defer a.signIn.Unlock()
	out := BankSignIn{Names: []string{}}
	if a.signIn.token == "" {
		return out, errors.New("no sign-in under way")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	banks := bankLinks(a.root)
	over, signed, err := plaid.Look(ctx, banks.Keys, a.signIn.token)
	if errors.Is(err, plaid.ErrKeys) {
		return out, err
	}
	if err != nil || !over { // a hiccup is asked after again
		return out, nil
	}
	bank := a.signIn.bank
	save := func(k, v string) error { return setBankEnv(a.root, k, v) }
	if bank != "" {
		a.signIn.token = ""
		b, ok := plaidBank(banks, bank)
		if !ok {
			return out, errors.New("that bank isn't connected any more")
		}
		if err := banksync.SignedAgain(ctx, a.root, banks.Keys, b); err != nil {
			return out, err
		}
	} else {
		if len(signed) == 0 {
			a.signIn.token = ""
			_ = save(banksync.LinkKey, "")
			return out, errors.New("no bank was connected: the sign-in was closed")
		}
		joined, err := banksync.KeepSigned(ctx, a.root, banks, signed, save)
		if err != nil {
			return out, err // still under way: asked again, it is picked up
		}
		a.signIn.token = ""
		for _, j := range joined {
			out.Names = append(out.Names, j.Name)
		}
	}
	out.Over, out.State = true, a.FinancesBank()
	return out, nil
}

// FinancesPlaidDisconnect ends one bank's connection. What came in stays.
func (a *App) FinancesPlaidDisconnect(bank string) (BankState, error) {
	banks := bankLinks(a.root)
	b, ok := plaidBank(banks, bank)
	if !ok {
		return a.FinancesBank(), errors.New("that bank isn't connected any more")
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

func plaidBank(banks banksync.Banks, id string) (plaid.Bank, bool) {
	i := slices.IndexFunc(banks.Plaid, func(b plaid.Bank) bool { return b.Institution == id })
	if i < 0 {
		return plaid.Bank{}, false
	}
	return banks.Plaid[i], true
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
