package banksync

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/Snooper42/homelab-wizard/internal/plaid"
)

// BankState is how the household's banks are connected (docs/Bank Sync.md),
// for a screen: never a link, a key, or a token.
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

// StateOf is how the banks stand.
func StateOf(root string, b Banks) BankState {
	s := Load(root)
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

// ErrBankGone is a bank asked for that isn't connected.
var ErrBankGone = errors.New("that bank isn't connected any more")

// PlaidBank is one connected through Plaid, by its ID there.
func (b Banks) PlaidBank(id string) (plaid.Bank, bool) {
	i := slices.IndexFunc(b.Plaid, func(x plaid.Bank) bool { return x.Institution == id })
	if i < 0 {
		return plaid.Bank{}, false
	}
	return b.Plaid[i], true
}

// SignIn is the sign-in under way on Plaid's page, and the bank it is for
// ("", a new one). Its token stays here and in .env: a page or a phone is
// only given the page's address, good for one sign-in and half an hour.
type SignIn struct {
	sync.Mutex
	token, bank string
}

// Begin gives the page to connect a bank on, or, with a connected one's ID,
// to sign in to it again (Plaid's update mode: the same connection, never a
// second). No address: one signed in to after its screen was closed is
// picked up first, as it has used one of the Trial plan's banks.
func (s *SignIn) Begin(ctx context.Context, root string, banks Banks, last, bank string, save func(key, value string) error) (string, error) {
	if !banks.Keys.Set() {
		return "", plaid.ErrNoKeys
	}
	s.Lock()
	defer s.Unlock()
	if bank == "" && last != "" {
		if over, signed, err := plaid.Look(ctx, banks.Keys, last); err == nil && over && len(signed) > 0 {
			s.token, s.bank = last, ""
			return "", nil
		}
	}
	var l plaid.Link
	var err error
	if bank == "" {
		l, err = StartPlaid(ctx, root, banks, save)
	} else {
		b, ok := banks.PlaidBank(bank)
		if !ok {
			return "", ErrBankGone
		}
		l, err = plaid.Start(ctx, banks.Keys, b.Access)
	}
	if err != nil {
		return "", err
	}
	s.token, s.bank = l.Token, bank
	return l.URL, nil
}

// Check asks how the sign-in went, and keeps the bank once it is over. A
// screen asks every few seconds while it waits. State is the caller's to fill.
func (s *SignIn) Check(ctx context.Context, root string, banks Banks, save func(key, value string) error) (BankSignIn, error) {
	s.Lock()
	defer s.Unlock()
	out := BankSignIn{Names: []string{}}
	if s.token == "" {
		return out, errors.New("no sign-in under way")
	}
	over, signed, err := plaid.Look(ctx, banks.Keys, s.token)
	if errors.Is(err, plaid.ErrKeys) {
		return out, err
	}
	if err != nil || !over { // a hiccup is asked after again
		return out, nil
	}
	if s.bank != "" {
		s.token = ""
		b, ok := banks.PlaidBank(s.bank)
		if !ok {
			return out, ErrBankGone
		}
		if err := SignedAgain(ctx, root, banks.Keys, b); err != nil {
			return out, err
		}
		out.Over = true
		return out, nil
	}
	if len(signed) == 0 {
		s.token = ""
		_ = save(LinkKey, "")
		return out, errors.New("no bank was connected: the sign-in was closed")
	}
	joined, err := KeepSigned(ctx, root, banks, signed, save)
	if err != nil {
		return out, err // still under way: asked again, it is picked up
	}
	s.token = ""
	for _, j := range joined {
		out.Names = append(out.Names, j.Name)
	}
	out.Over = true
	return out, nil
}
