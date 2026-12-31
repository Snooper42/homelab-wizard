package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/cardprice"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/ghostfolio"
	"github.com/Snooper42/homelab-wizard/internal/receiptread"
)

// phoneFinances are the phone methods for Finances, as far as each phone's finances level reaches.
func (h *Cmd) phoneFinances() map[string]companion.Method {
	root := h.Root
	// Its token never leaves the homelab: the phone gets the page's address.
	var signIn banksync.SignIn
	banks := func() banksync.Banks { return banksync.BanksOf(core.Env(root)) }
	return map[string]companion.Method{
		// Finances, for the phones allowed them (Settings › Phones): the
		// same plan the computer keeps, read forward the same way. A phone
		// that may only look gets it marked read-only, so it offers no Edit.
		"Finances": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			p, err := finance.Load(finance.Path(froot))
			l := finance.LedgerOrNone(froot) // Transactions says why
			v := finance.ProjectWith(p, l, time.Now(), finance.Ahead)
			d, _ := companion.Caller(ctx)
			v.ReadOnly = !companion.FinancesAllow(d.Finances, companion.FinancesEdit)
			return v, nil, err
		}},
		// The money card, for a wall screen allowed it (or any phone that
		// sees Finances): a few facts, never the plan, and no amount at all
		// while Hide amounts is on.
		"FinancesWall": {Member: true, Finances: companion.FinancesCard, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			p, err := finance.Load(finance.Path(froot))
			if err != nil {
				return nil, nil, err
			}
			l := finance.LedgerOrNone(froot)
			return finance.WallCard(finance.ProjectWith(p, l, time.Now(), finance.Ahead), 3), nil, nil
		}},
		// A save from a phone is refused, as on the computer, when the
		// plan changed after the phone read it (finance.ErrChanged).
		"SaveFinances": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceWrite(ctx)
			if err != nil {
				return nil, nil, err
			}
			var p finance.Plan
			if len(args) < 1 || json.Unmarshal(args[0], &p) != nil {
				return nil, nil, errors.New("SaveFinances takes the plan")
			}
			l := finance.LedgerOrNone(froot)
			saved, err := finance.Save(finance.Path(froot), finance.Remember(p, l, time.Now()))
			if err != nil {
				return nil, nil, err
			}
			h.RecordFinances(froot, cli.WhoAsked(ctx), "Changed the Finances plan")
			return finance.ProjectWith(saved, l, time.Now(), finance.Ahead), nil, nil
		}},
		// Sync now: the homelab reads its banks as it does each day. The phone gets counts, never a link or a key.
		// The household's only, so never a member's.
		"FinancesSync": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var read bool
			if len(args) != 1 || json.Unmarshal(args[0], &read) != nil {
				return nil, nil, errors.New("FinancesSync takes whether to read")
			}
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			q, err := banksync.SyncNow(ctx, root, banksync.BanksOf(core.Env(root)), time.Now(), read)
			if q.Added > 0 {
				h.RecordFinances(root, cli.WhoAsked(ctx), "Synced the bank")
			}
			return q, nil, err
		}},
		// Connect a bank from a phone or a page: how the banks stand, Plaid's
		// own page to sign in on, how that went, and what the banks have, to
		// match each account once. The household's only, and only for one that
		// may change Finances. A key, a setup code, and Disconnect stay on the
		// host (companion.OnlyOnHost).
		"FinancesBank": {Finances: companion.FinancesEdit, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return banksync.StateOf(root, banks()), nil, nil
		}},
		"FinancesPlaidSignIn": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var bank string
			if len(args) != 1 || json.Unmarshal(args[0], &bank) != nil {
				return nil, nil, errors.New("FinancesPlaidSignIn takes the bank, or none for a new one")
			}
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			url, err := signIn.Begin(ctx, root, banks(), core.Env(root)[banksync.LinkKey], bank, h.SetEnv)
			return url, nil, err
		}},
		"FinancesPlaidCheck": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			// A phone put away while it waits must not lose a bank just signed in to.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			out, err := signIn.Check(ctx, root, banks(), h.SetEnv)
			if out.Over {
				out.State = banksync.StateOf(root, banks())
				for _, name := range out.Names {
					h.RecordFinances(root, cli.WhoAsked(ctx), "Connected "+name+" through Plaid")
				}
			}
			return out, nil, err
		}},
		"FinancesReadBank": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			read, err := banksync.ReadForScreen(ctx, root, banks(), time.Now())
			return read, nil, err
		}},
		// Try a change: the plan sent, read forward and kept nowhere.
		"TryFinances": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceWrite(ctx)
			if err != nil {
				return nil, nil, err
			}
			var p finance.Plan
			if len(args) < 1 || json.Unmarshal(args[0], &p) != nil {
				return nil, nil, errors.New("TryFinances takes the plan")
			}
			if p, err = finance.Clean(p); err != nil {
				return nil, nil, err
			}
			return finance.ProjectWith(p, finance.LedgerOrNone(froot), time.Now(), finance.Ahead), nil, nil
		}},
		// A made-up household, sent by the page that holds it and read
		// forward: nothing kept here is read or written.
		"FinancesDemo": {Member: true, Finances: companion.FinancesView, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			var p finance.Plan
			var l finance.Ledger
			if len(args) < 2 || json.Unmarshal(args[0], &p) != nil || json.Unmarshal(args[1], &l) != nil {
				return nil, nil, errors.New("FinancesDemo takes the plan and what happened")
			}
			d, err := finance.Demonstrate(p, l, time.Now())
			return d, nil, err
		}},
		// The household's money a member's phone may see, to look at: only
		// what the owner shares (homelab person share), names, amounts and
		// days, never an account or the ledger (member.go).
		"FinancesShared": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			p, isMember, err := h.member(ctx)
			if err != nil {
				return nil, nil, err
			}
			if !isMember {
				return nil, nil, errors.New("the household's own Finances are on this phone already")
			}
			if len(p.Shares) == 0 {
				return memberShared{Shares: []string{}}, nil, nil
			}
			plan, err := finance.Load(finance.Path(root))
			if err != nil {
				return nil, nil, err
			}
			l := finance.LedgerOrNone(root)
			now := time.Now()
			return SharedFor(finance.ProjectWith(plan, l, now, finance.Ahead), p, now), nil, nil
		}},
		// The ledger, what actually happened, goes to the same phones the
		// plan does, at the same levels, and is refused when stale as it is.
		"FinancesLedger": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			l, err := finance.LoadLedger(finance.LedgerPath(froot))
			return l, nil, err
		}},
		"SaveFinancesLedger": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceWrite(ctx)
			if err != nil {
				return nil, nil, err
			}
			var l finance.Ledger
			if len(args) < 1 || json.Unmarshal(args[0], &l) != nil {
				return nil, nil, errors.New("SaveFinancesLedger takes the ledger")
			}
			p, err := finance.Load(finance.Path(froot))
			if err != nil {
				return nil, nil, err
			}
			saved, err := finance.SaveLedger(finance.LedgerPath(froot), l, p)
			if err != nil {
				return nil, nil, err
			}
			h.RecordFinances(froot, cli.WhoAsked(ctx), "Changed Finances' transactions")
			return saved, nil, nil
		}},
		// Investments, as the card on the computer has them (internal/ghostfolio):
		// Read now, a ticker looked up, and a buy or a sale put into Ghostfolio.
		// Each writes the plan (or Ghostfolio), so a phone needs Finances' edit
		// level, over the https link, as for any save. Read now answers as the
		// app's does: the plan read forward, the Ghostfolio accounts nothing
		// matched, and how many accounts and holdings Ghostfolio has.
		"FinancesReadInvestments": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			r, err := ghostfolio.ReadInto(ctx, root)
			if err != nil {
				return nil, nil, err
			}
			return investmentsRead(root, r), nil, nil
		}},
		"FinancesFindSymbol": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var query string
			if len(args) < 1 || json.Unmarshal(args[0], &query) != nil {
				return nil, nil, errors.New("FinancesFindSymbol takes what was typed: a ticker or a name")
			}
			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			found, err := ghostfolio.FindSymbol(ctx, core.Env(root), query)
			return found, nil, err
		}},
		"FinancesAddInvestment": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var add ghostfolio.Add
			if len(args) < 1 || json.Unmarshal(args[0], &add) != nil {
				return nil, nil, errors.New("FinancesAddInvestment takes the buy or sale: account (or newName), symbol, dataSource, currency, shares, total, date, sold")
			}
			ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			if err := ghostfolio.AddInvestment(ctx, root, add); err != nil {
				return nil, nil, err
			}
			r, err := ghostfolio.ReadInto(ctx, root)
			if err != nil {
				return nil, nil, err
			}
			return investmentsRead(root, r), nil, nil
		}},
		// The Watchlist: a ticker FindSymbol found, followed (priced by
		// Ghostfolio now and at each read), as the card on the computer
		// does. It writes the plan, so a phone needs Finances' edit level.
		"FinancesFollow": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var sym ghostfolio.Symbol
			if len(args) < 1 || json.Unmarshal(args[0], &sym) != nil || strings.TrimSpace(sym.Symbol) == "" {
				return nil, nil, errors.New("FinancesFollow takes the ticker found: symbol, name, currency, dataSource")
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			p, err := ghostfolio.FollowInto(ctx, root, sym)
			if err != nil {
				return nil, nil, err
			}
			l := finance.LedgerOrNone(root)
			return finance.ProjectWith(p, l, time.Now(), finance.Ahead), nil, nil
		}},
		// A buy or a sale typed wrong, put right from the card: listed under
		// its holding, changed, or deleted in Ghostfolio, then read again.
		"FinancesInvestmentTrades": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var account, symbol string
			if len(args) < 2 || json.Unmarshal(args[0], &account) != nil || json.Unmarshal(args[1], &symbol) != nil {
				return nil, nil, errors.New("FinancesInvestmentTrades takes the account's id and the holding's symbol")
			}
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			list, err := ghostfolio.Trades(ctx, root, account, symbol)
			return list, nil, err
		}},
		"FinancesChangeInvestment": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var t ghostfolio.Trade
			if len(args) < 1 || json.Unmarshal(args[0], &t) != nil {
				return nil, nil, errors.New("FinancesChangeInvestment takes the buy or sale: id, account, shares, total, date, sold")
			}
			ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			if err := ghostfolio.ChangeTrade(ctx, root, t); err != nil {
				return nil, nil, err
			}
			r, err := ghostfolio.ReadInto(ctx, root)
			if err != nil {
				return nil, nil, err
			}
			return investmentsRead(root, r), nil, nil
		}},
		"FinancesDeleteInvestment": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var account, id string
			if len(args) < 2 || json.Unmarshal(args[0], &account) != nil || json.Unmarshal(args[1], &id) != nil {
				return nil, nil, errors.New("FinancesDeleteInvestment takes the account's id and the buy or sale's id")
			}
			ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			if err := ghostfolio.DeleteTrade(ctx, root, account, id); err != nil {
				return nil, nil, err
			}
			r, err := ghostfolio.ReadInto(ctx, root)
			if err != nil {
				return nil, nil, err
			}
			return investmentsRead(root, r), nil, nil
		}},
		// Receipts go with the ledger: a phone that may change it may keep one
		// (from its camera), and one that may only look may see them.
		"FinancesReceipt": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			var name string
			if len(args) < 1 || json.Unmarshal(args[0], &name) != nil {
				return nil, nil, errors.New("FinancesReceipt takes the receipt's name")
			}
			r, err := finance.ReadReceipt(finance.ReceiptsDir(froot), name)
			return r, nil, err
		}},
		"SaveFinancesReceipt": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceWrite(ctx)
			if err != nil {
				return nil, nil, err
			}
			var data string
			if len(args) < 1 || json.Unmarshal(args[0], &data) != nil {
				return nil, nil, errors.New("SaveFinancesReceipt takes the receipt")
			}
			name, err := finance.SaveReceipt(finance.ReceiptsDir(froot), data)
			return name, nil, err
		}},
		// The words on a receipt's photo, read here and sent nowhere, to fill
		// in the transaction it is for.
		"ReadFinancesReceipt": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.plainFinanceRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			var name string
			if len(args) < 1 || json.Unmarshal(args[0], &name) != nil {
				return nil, nil, errors.New("ReadFinancesReceipt takes the receipt's name")
			}
			path, err := finance.ReceiptFile(finance.ReceiptsDir(froot), name)
			if err != nil {
				return nil, nil, err
			}
			r, err := receiptread.Read(ctx, path)
			return r, nil, err
		}},
		// A member's private Finances (private-finances.md 3.3): sealed on her
		// phone, kept here as one envelope the computer can't open, and only
		// for her own phone (sealedRoot). The computer checks the envelope's
		// shape and size, never what is inside.
		"FinancesSealed": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			froot, err := h.sealedRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			e, ok, err := finance.LoadSealed(finance.SealedPath(froot))
			if err != nil || !ok {
				return nil, nil, err
			}
			return e, nil, nil
		}},
		// SaveFinancesSealed(rev, envelope): "new" turns privacy on, and then,
		// only once the envelope is written, her plain Finances are removed.
		"SaveFinancesSealed": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.sealedRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			var was string
			if len(args) < 2 || json.Unmarshal(args[0], &was) != nil {
				return nil, nil, errors.New("SaveFinancesSealed takes the rev it was read at and the sealed Finances")
			}
			e, err := finance.ParseEnvelope(args[1])
			if err != nil {
				return nil, nil, err
			}
			saved, err := finance.SaveSealed(finance.SealedPath(froot), was, e)
			if err != nil {
				return nil, nil, err
			}
			if was == "new" {
				if err := finance.RemovePlainFinances(froot); err != nil {
					return SealedSaved{Rev: saved.Rev}, nil, fmt.Errorf("private now, but a plain file wasn't removed: %w", err)
				}
			}
			return SealedSaved{Rev: saved.Rev}, nil, nil
		}},
		// UnsealFinances(rev, plan, ledger): privacy turned off, from her phone
		// (which read her sealed receipts first, and sends them back plain):
		// her plain plan and ledger written, then the envelope and her sealed
		// receipts removed.
		"UnsealFinances": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.sealedRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			var was string
			var p finance.Plan
			var l finance.Ledger
			if len(args) < 3 || json.Unmarshal(args[0], &was) != nil || json.Unmarshal(args[1], &p) != nil || json.Unmarshal(args[2], &l) != nil {
				return nil, nil, errors.New("UnsealFinances takes the rev it was read at, the plan and the ledger")
			}
			e, ok, err := finance.LoadSealed(finance.SealedPath(froot))
			if err != nil {
				return nil, nil, err
			}
			if !ok || e.Rev != was {
				return nil, nil, finance.ErrChanged
			}
			// The sealed one is the one kept: plain files here are only what a switch cut short left, and are written over.
			p.Rev, l.Rev = "", ""
			if now, err := finance.Load(finance.Path(froot)); err == nil {
				p.Rev = now.Rev
			}
			if now, err := finance.LoadLedger(finance.LedgerPath(froot)); err == nil {
				l.Rev = now.Rev
			}
			saved, err := finance.Save(finance.Path(froot), p)
			if err != nil {
				return nil, nil, err
			}
			if _, err := finance.SaveLedger(finance.LedgerPath(froot), l, saved); err != nil {
				return nil, nil, err
			}
			// They asked for it plain: the computer may keep it so from here on.
			if d, _ := companion.Caller(ctx); d.Person != "" {
				if err := h.unlockForGood(d.Person); err != nil {
					return nil, nil, err
				}
			}
			if err := finance.RemoveSealed(finance.SealedPath(froot), was); err != nil {
				return nil, nil, err
			}
			return true, nil, finance.RemoveSealedReceipts(finance.ReceiptsDir(froot))
		}},
		"FinancesSealedReceipt": {Member: true, Finances: companion.FinancesView, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.sealedRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			var name string
			if len(args) < 1 || json.Unmarshal(args[0], &name) != nil {
				return nil, nil, errors.New("FinancesSealedReceipt takes the receipt's name")
			}
			r, err := finance.ReadSealedReceipt(finance.ReceiptsDir(froot), name)
			return r, nil, err
		}},
		"SaveFinancesSealedReceipt": {Member: true, Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			froot, err := h.sealedRoot(ctx)
			if err != nil {
				return nil, nil, err
			}
			var sealed string
			if len(args) < 1 || json.Unmarshal(args[0], &sealed) != nil {
				return nil, nil, errors.New("SaveFinancesSealedReceipt takes the sealed receipt")
			}
			name, err := finance.SaveSealedReceipt(finance.ReceiptsDir(froot), sealed)
			return name, nil, err
		}},
		// The Collection's pictures: a phone that sees Finances sees them, one
		// that may change them keeps a card's own photo. The owner's alone, as
		// the Collection is (a member's phone gets none of it).
		// Update prices (TCGdex, on the click that asks): a phone that may
		// change Finances may ask; each card's prices over time, one that sees them.
		"FinancesUpdatePrices": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			r, err := cardprice.Update(ctx, root, cardprice.Default(), time.Now())
			return r, nil, err
		}},
		"FinancesCardPrices": {Finances: companion.FinancesView, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			r, err := cardprice.LoadHistory(root)
			return r, nil, err
		}},
		"FinancesCardPicture": {Finances: companion.FinancesView, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var name string
			if len(args) < 1 || json.Unmarshal(args[0], &name) != nil {
				return nil, nil, errors.New("FinancesCardPicture takes the picture's name")
			}
			r, err := finance.ReadCardPicture(finance.CardPicturesDir(root), name)
			return r, nil, err
		}},
		"SaveFinancesCardPicture": {Finances: companion.FinancesEdit, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var data string
			if len(args) < 1 || json.Unmarshal(args[0], &data) != nil {
				return nil, nil, errors.New("SaveFinancesCardPicture takes the picture")
			}
			name, err := finance.SaveCardPicture(finance.CardPicturesDir(root), data)
			return name, nil, err
		}},
	}
}
