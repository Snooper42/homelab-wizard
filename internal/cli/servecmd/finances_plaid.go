package servecmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/plaid"
)

// plaidLinkKey keeps a sign-in under way, so that one finished after this
// command stopped is still picked up: at Plaid it has used one of the 10.
const plaidLinkKey = "PLAID_LINK_SECRET"

// How often a sign-in is asked after, and for how long; the tests hurry it.
var plaidEvery, plaidFor = 3 * time.Second, 30 * time.Minute

// financesPlaid is `homelab finances plaid`: the banks connected through
// Plaid, connecting one, signing in to one again, and disconnecting one.
// Tokens are never said, only a bank's name.
func (h *Cmd) financesPlaid(ctx context.Context, args []string) error {
	env := h.EnvMap()
	keys, banks := plaid.KeysOf(env), plaid.BanksOf(env)
	if !keys.Set() {
		return plaid.ErrNoKeys
	}
	what, rest := "", args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		what, rest = args[0], args[1:]
	}
	fs := cli.NewFlags("finances plaid")
	apply := fs.Bool("apply", false, "")
	names, err := cli.ParseFlags(fs, rest)
	if err != nil {
		return err
	}
	name := strings.Join(names, " ")
	switch what {
	case "":
		return h.plaidList(banks)
	case "connect":
		return h.plaidConnect(ctx, keys, banks, env[plaidLinkKey])
	case "reconnect", "disconnect":
		b, called, err := h.plaidBank(banks, name)
		if err != nil {
			return err
		}
		if what == "reconnect" {
			return h.plaidReconnect(ctx, keys, b, called)
		}
		return h.plaidDisconnect(ctx, keys, banks, b, called, *apply)
	}
	return fmt.Errorf("no %q: homelab finances plaid connect, reconnect <bank>, or disconnect <bank>", what)
}

func (h *Cmd) plaidList(banks []plaid.Bank) error {
	s := banksync.Load(h.Root)
	names := []string{}
	for _, b := range banks {
		names = append(names, bankName(s, b.Institution))
	}
	if h.UI.JSON {
		cli.Emit(h.UI, "finances-plaid", map[string]any{"banks": names, "used": s.BanksEver, "most": plaid.MaxBanks})
		return nil
	}
	for _, n := range names {
		h.UI.OK("%s", n)
	}
	h.UI.Info("%s connected through Plaid; %d of the Trial plan's %d used", countOf(len(banks), "bank"), s.BanksEver, plaid.MaxBanks)
	return nil
}

func bankName(s banksync.State, institution string) string {
	if n := s.Banks[institution]; n != "" {
		return n
	}
	return institution
}

// plaidBank is the connected bank meant by name, or the only one.
func (h *Cmd) plaidBank(banks []plaid.Bank, name string) (plaid.Bank, string, error) {
	s := banksync.Load(h.Root)
	var hits []plaid.Bank
	for _, b := range banks {
		if strings.Contains(strings.ToLower(bankName(s, b.Institution)), strings.ToLower(name)) {
			hits = append(hits, b)
		}
	}
	switch {
	case len(banks) == 0:
		return plaid.Bank{}, "", errors.New("no bank is connected through Plaid: homelab finances plaid connect")
	case len(hits) == 0:
		return plaid.Bank{}, "", fmt.Errorf("no bank called %q is connected: homelab finances plaid lists them", name)
	case len(hits) > 1:
		return plaid.Bank{}, "", errors.New("which bank? homelab finances plaid lists them")
	}
	return hits[0], bankName(s, hits[0].Institution), nil
}

// plaidWait shows the page and waits for the sign-in on it to be over.
func (h *Cmd) plaidWait(ctx context.Context, keys plaid.Keys, l plaid.Link) ([]plaid.Signed, error) {
	if l.URL != "" {
		h.UI.Info("Sign in to the bank on Plaid's page, in your browser:")
		h.UI.Info("%s", l.URL)
	}
	ctx, cancel := context.WithTimeout(ctx, plaidFor)
	defer cancel()
	for {
		over, signed, err := plaid.Look(ctx, keys, l.Token)
		if over || errors.Is(err, plaid.ErrKeys) {
			return signed, err
		}
		select { // a hiccup is asked after again
		case <-ctx.Done():
			return nil, errors.New("the sign-in wasn't finished: run it again")
		case <-time.After(plaidEvery):
		}
	}
}

func (h *Cmd) plaidConnect(ctx context.Context, keys plaid.Keys, banks []plaid.Bank, under string) error {
	if under != "" { // one from before, finished since?
		if over, signed, err := plaid.Look(ctx, keys, under); err == nil && over && len(signed) > 0 {
			return h.plaidKeep(ctx, keys, banks, signed)
		}
	}
	if used := max(banksync.Load(h.Root).BanksEver, len(banks)); used >= plaid.MaxBanks {
		return fmt.Errorf("Plaid's Trial plan takes %d banks ever, and all are used", plaid.MaxBanks)
	}
	l, err := plaid.Start(ctx, keys, "")
	if err != nil {
		return err
	}
	if err := h.SetEnv(plaidLinkKey, l.Token); err != nil {
		return err
	}
	signed, err := h.plaidWait(ctx, keys, l)
	if err != nil {
		return err
	}
	if len(signed) == 0 {
		_ = h.SetEnv(plaidLinkKey, "")
		return errors.New("no bank was connected: the sign-in was closed")
	}
	return h.plaidKeep(ctx, keys, banks, signed)
}

// plaidKeep takes the access token of each bank signed in to, and keeps it
// at once: lost, its place in the Trial plan is gone. A bank connected
// already isn't connected twice.
func (h *Cmd) plaidKeep(ctx context.Context, keys plaid.Keys, banks []plaid.Bank, signed []plaid.Signed) error {
	var bad error
	added := false
	for _, s := range signed {
		if slices.ContainsFunc(banks, func(b plaid.Bank) bool { return b.Institution == s.Institution }) {
			h.UI.Warn("%s is connected already: kept as it was", s.Name)
			continue
		}
		access, err := plaid.Exchange(ctx, keys, s.Public)
		if err != nil {
			bad = errors.Join(bad, err)
			continue
		}
		banks = append(banks, plaid.Bank{Institution: s.Institution, Access: access})
		if err := h.SetEnv(plaid.BanksKey, plaid.Write(banks)); err != nil {
			return errors.Join(bad, err)
		}
		added = true
		_ = banksync.NoteBank(h.Root, s.Institution, s.Name, true)
		h.UI.OK("%s is connected: %s", s.Name, countOf(s.Accounts, "account"))
		h.Record("finances", "", h.Who(), "Connected "+s.Name+" through Plaid")
	}
	if bad != nil {
		return bad // the sign-in stays kept: connect again picks it up
	}
	if added {
		h.UI.Info("In Finances › Transactions › From the bank, bring each account in once. After that it's read every day.")
	}
	return h.SetEnv(plaidLinkKey, "")
}

func (h *Cmd) plaidReconnect(ctx context.Context, keys plaid.Keys, b plaid.Bank, name string) error {
	l, err := plaid.Start(ctx, keys, b.Access)
	if err != nil {
		return err
	}
	if _, err := h.plaidWait(ctx, keys, l); err != nil {
		return err
	}
	now := time.Now()
	if _, err := banksync.FetchPlaid(ctx, keys, b.Access, now.AddDate(0, 0, -1), now); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	h.UI.OK("%s is read again", name)
	return nil
}

func (h *Cmd) plaidDisconnect(ctx context.Context, keys plaid.Keys, banks []plaid.Bank, b plaid.Bank, name string, apply bool) error {
	if !apply {
		h.UI.Info("This stops reading %s, and its place in the Trial plan's %d doesn't come back. What came in stays. To do it, add --apply", name, plaid.MaxBanks)
		return nil
	}
	if err := plaid.Remove(ctx, keys, b.Access); err != nil {
		return err
	}
	left := slices.DeleteFunc(slices.Clone(banks), func(x plaid.Bank) bool { return x.Access == b.Access })
	if err := h.SetEnv(plaid.BanksKey, plaid.Write(left)); err != nil {
		return err
	}
	h.UI.OK("%s is disconnected", name)
	h.Record("finances", "", h.Who(), "Disconnected "+name+" from Plaid")
	return nil
}
