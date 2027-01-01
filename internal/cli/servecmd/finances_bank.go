package servecmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// Finances is `homelab finances bank [--apply]`: what the household's bank
// has that Finances doesn't, brought in with --apply. The agent runs it
// once a day. It says how many, never an amount, a payee or an account.
func (h *Cmd) Finances(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "plaid" {
		return h.financesPlaid(ctx, args[1:])
	}
	if len(args) == 0 || args[0] != "bank" {
		return errors.New("usage: homelab finances bank [--apply], or homelab finances plaid [connect | reconnect <bank> | disconnect <bank> --apply]")
	}
	fs := cli.NewFlags("finances bank")
	apply := fs.Bool("apply", false, "")
	yes := fs.Bool("y", false, "")
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	go_ := *apply || *yes
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := banksync.Sync(ctx, h.Root, banksync.BanksOf(h.EnvMap()), time.Now(), go_)
	h.bankAlerts(ctx, out)
	if err != nil && out.Result == (banksync.Result{}) {
		return err
	}
	// One bank can fail while the others' are in: both are said.
	if h.UI.JSON {
		cli.Emit(h.UI, "finances-bank", map[string]any{"applied": go_, "added": out.Added, "matched": out.Matched, "balances": out.Balances, "missing": out.Missing})
		return err
	}
	if out.Missing > 0 {
		h.UI.Warn("%s matched in Finances not at the bank any more: match again in From the bank", countOf(out.Missing, "account"))
	}
	what := fmt.Sprintf("%s to review, %s", countOf(out.Added, "new transaction"), countOf(out.Balances, "balance"))
	if !go_ {
		h.UI.Info("From the bank: %s. Nothing is saved yet: add --apply", what)
		return err
	}
	h.UI.OK("From the bank: %s", what)
	if out.Added > 0 {
		h.Record("finances", "", h.Who(), "Brought in "+countOf(out.Added, "transaction")+" from the bank")
	}
	return err
}

func countOf(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// bankAlerts tells the household, once each, that the bank needs them.
func (h *Cmd) bankAlerts(ctx context.Context, out banksync.Outcome) {
	m := notify.Message{Kind: notify.KindFinances, Priority: 3, Tags: []string{"bank"}}
	switch {
	case out.Reconnect:
		m.Title, m.Body = "Finances can't read your bank", "Connect it again: Finances › Transactions › From the bank."
	case out.SignIn:
		m.Title, m.Body = "A bank wants you to sign in", "At simplefin.org, or a Plaid bank in Finances › Transactions › Reconnect your bank. Finances reads the rest."
	default:
		return
	}
	h.UI.Warn("%s", m.Title)
	h.Alert(ctx, cli.DigestTopic, m)
}
