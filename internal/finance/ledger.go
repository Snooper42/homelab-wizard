package finance

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Ledger is what actually happened to the household's money, a
// transaction at a time, beside the plan that reads it forward. It is a
// file of its own (LedgerPath), so the plan stays small however long the
// ledger grows; the nightly backup copies it off-site with the plan, as it
// does every data/*.json. Rev works as the plan's does: a save from a
// device that read an older ledger is refused.
type Ledger struct {
	Transactions []Transaction `json:"transactions"`
	Rev          string        `json:"rev,omitempty"`
}

// Transaction is one movement of money on an account, on a day.
type Transaction struct {
	ID   string `json:"id"`
	Date string `json:"date"` // YYYY-MM-DD
	// Account is the plan's account it happened on, by ID.
	Account string `json:"account"`
	// Amount is signed as the account sees it: money in is a plus, money
	// out a minus. On a card a charge is a minus (it owes more) and a
	// payment to it a plus.
	Amount float64 `json:"amount"`
	// Payee is who was paid, or who paid ("Netflix", "Alex's paycheck").
	Payee string `json:"payee,omitempty"`
	// Institution is the payee's logo when one was picked ("netflix");
	// none, the screen reads it from the payee's name.
	Institution string `json:"institution,omitempty"`
	Category    string `json:"category,omitempty"`
	Note        string `json:"note,omitempty"`
	// Payment is the planned payment it pays, by ID, when it pays one.
	Payment string `json:"payment,omitempty"`
	// Pay is whose paycheck it is, by the person's ID, when the household
	// said (matchPay finds the rest).
	Pay string `json:"pay,omitempty"`
	// NotPlanned is one the household said pays no planned payment, though
	// it looked like one: it is not offered as one again.
	NotPlanned bool `json:"notPlanned,omitempty"`
	// Extra is one that pays more than its planned payment (a loan's share,
	// paid over), which the household said to count all of: a loan's page
	// asks about it no more.
	Extra bool `json:"extra,omitempty"`
	// ToBank is the bank's own ID for a transfer's arriving half, when it
	// was joined from a row on each account: that statement brought in
	// again does not bring it back.
	ToBank string `json:"toBank,omitempty"`
	// Apart is one the household said is not half of a transfer, though a
	// row on another account looked like the other half.
	Apart bool `json:"apart,omitempty"`
	// To is the account a transfer goes into: Amount leaves Account (a
	// minus) and the same arrives in To. It is one transaction, not two.
	To string `json:"to,omitempty"`
	// Splits divide it across categories; together they come to Amount.
	Splits []Split  `json:"splits,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	// Bank is the bank's own ID for it (an OFX statement's FITID), when it
	// came from the bank's file: the same one is not brought in twice.
	Bank string `json:"bank,omitempty"`
	// Receipt is the picture or PDF kept with it, by its file's name in
	// data/finance-receipts/ (SaveReceipt).
	Receipt string `json:"receipt,omitempty"`
	// Paperless is its document in Paperless-ngx, by the document's number
	// there; never an address, which can change.
	Paperless int `json:"paperless,omitempty"`
	// Back is money the household waits to have back from it (a return, a
	// refund), and BackBy the day it should be here by: waitingFor.
	Back   float64 `json:"back,omitempty"`
	BackBy string  `json:"backBy,omitempty"`
	// Review is one brought in from a bank's file that the household has
	// not looked over yet: it waits under To review until its category is
	// taken or fixed.
	Review bool `json:"review,omitempty"`
	// At is the moment it was added (RFC 3339, UTC), for one the balance
	// typed in that day doesn't have unless it was typed in later
	// (Account.TypedAt). None: a balance typed in that day has it.
	At string `json:"at,omitempty"`
	// Tap is the card Apple Pay said paid it, by its name in Wallet, when
	// the phone added it (internal/tapadd): the next tap with it goes on the
	// same account. Unsure is one whose account was a guess.
	Tap    string `json:"tap,omitempty"`
	Unsure bool   `json:"unsure,omitempty"`
}

// Split is a part of a transaction in a category of its own.
type Split struct {
	Category string  `json:"category"`
	Amount   float64 `json:"amount"`
	Note     string  `json:"note,omitempty"`
}

// LedgerPath is the ledger in the homelab folder, beside the plan.
func LedgerPath(root string) string { return filepath.Join(root, "data", "finance-ledger.json") }

// LoadLedger reads the ledger; none yet is an empty one.
func LoadLedger(path string) (Ledger, error) {
	l := Ledger{Transactions: []Transaction{}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		l.Rev = noFile
		return l, nil
	}
	if err != nil {
		return l, err
	}
	return ParseLedger(data)
}

// LedgerOrNone is the ledger kept in the homelab folder at root, or none
// when it can't be read: the plan still reads forward without it, and the
// ledger's own reading (Transactions) says why.
func LedgerOrNone(root string) Ledger {
	l, err := LoadLedger(LedgerPath(root))
	if err != nil {
		return Ledger{}
	}
	return l
}

// ParseLedger reads a ledger from what its file holds, as LoadLedger does.
func ParseLedger(data []byte) (Ledger, error) {
	var l Ledger
	err := json.Unmarshal(data, &l)
	if l.Transactions == nil {
		l.Transactions = []Transaction{}
	}
	l.Rev = rev(data)
	return l, err
}

// SaveLedger checks the ledger against the plan and writes it, owner-only
// and whole, as Save does the plan: one read before another device saved
// is refused with ErrChanged, and the ledger saved comes back with its new
// Rev.
//
// A transaction kept already may pay a payment the plan has no more: it is
// linked again, or to nothing (mendLinks), never a reason to refuse the rest.
func SaveLedger(path string, l Ledger, p Plan) (Ledger, error) {
	if kept, err := LoadLedger(path); err == nil {
		had := map[string]string{}
		for _, t := range kept.Transactions {
			had[t.ID] = t.Payment
		}
		l = mendLinks(l, p, func(t Transaction) bool { return t.ID != "" && had[t.ID] == t.Payment })
	}
	l, err := CleanLedger(l, p)
	if err != nil {
		return l, err
	}
	was := l.Rev
	l.Rev = ""
	data, err := encode(l)
	if err != nil {
		l.Rev = was
		return l, err
	}
	l.Rev, err = write(path, was, data)
	if err != nil {
		l.Rev = was
		return l, err
	}
	// Receipts no transaction names any more go after a day; failing to
	// remove one leaves it for the next save.
	_ = pruneReceipts(receiptsBeside(path), l, time.Now())
	return l, nil
}

// mendLinks is the ledger with each link to a payment the plan has no more
// put right: to the payment of the transaction's own name (the one of its
// amount, of several), as a payment once lost its ID to an account named
// the same; else to none, for one kept says the ledger had already. Any
// other stays as it is, for CleanLedger to refuse.
func mendLinks(l Ledger, p Plan, kept func(Transaction) bool) Ledger {
	have := map[string]bool{}
	for _, x := range p.WithCards() {
		have[x.ID] = true
	}
	var out []Transaction
	for i, t := range l.Transactions {
		if t.Payment == "" || have[t.Payment] {
			continue
		}
		if out == nil {
			out = slices.Clone(l.Transactions)
		}
		var named, same []string
		for _, x := range p.Payments {
			if strings.EqualFold(strings.TrimSpace(x.Name), strings.TrimSpace(t.Payee)) {
				named = append(named, x.ID)
				if math.Abs(cents(x.Amount)-math.Abs(cents(t.Amount))) < 0.005 {
					same = append(same, x.ID)
				}
			}
		}
		if len(named) != 1 {
			named = same
		}
		if len(named) == 1 {
			out[i].Payment = named[0]
		} else if kept(t) {
			out[i].Payment = ""
		}
	}
	if out != nil {
		l.Transactions = out
	}
	return l
}

// CleanLedger checks each transaction against the plan and tidies it: a
// day, an account the plan has, an amount that is not nothing, a transfer
// into another account, splits that come to the whole, and a planned
// payment that exists, and a receipt by its file's name. It trims the words, keeps tags once each in lower
// case, gives each an ID of its own, and keeps them oldest first (by day,
// then as entered). It says which is wrong rather than guess.
func CleanLedger(l Ledger, p Plan) (Ledger, error) {
	accounts := map[string]bool{}
	currency := map[string]string{}
	for _, a := range p.Accounts {
		accounts[a.ID] = true
		if c := strings.ToUpper(a.Currency); c != p.home() {
			currency[a.ID] = c
		}
	}
	payments := map[string]bool{}
	for _, x := range p.WithCards() {
		payments[x.ID] = true
	}
	used := map[string]bool{}
	out := make([]Transaction, 0, len(l.Transactions))
	for i, t := range l.Transactions {
		t.Payee, t.Note, t.Category, t.Bank = strings.TrimSpace(t.Payee), strings.TrimSpace(t.Note), strings.TrimSpace(t.Category), strings.TrimSpace(t.Bank)
		what := t.Payee
		if what == "" {
			what = fmt.Sprintf("transaction %d", i+1)
		}
		if _, err := day(t.Date, time.UTC); err != nil || len(t.Date) != 10 {
			return l, fmt.Errorf("%s: no date (YYYY-MM-DD)", what)
		}
		if t.Receipt = strings.TrimSpace(t.Receipt); t.Receipt != "" && !receiptName.MatchString(t.Receipt) {
			return l, fmt.Errorf("%s: no receipt %q", what, t.Receipt)
		}
		if t.Paperless < 0 {
			return l, fmt.Errorf("%s: no Paperless document %d", what, t.Paperless)
		}
		if !accounts[t.Account] {
			return l, fmt.Errorf("%s: no account %q", what, t.Account)
		}
		t.Amount = cents(t.Amount)
		if t.Amount == 0 {
			return l, fmt.Errorf("%s: no amount", what)
		}
		if t.To != "" {
			if !accounts[t.To] {
				return l, fmt.Errorf("%s: no account %q to move it into", what, t.To)
			}
			if t.To == t.Account {
				return l, fmt.Errorf("%s: a transfer goes into another account", what)
			}
			// One amount leaves and the same arrives: between two currencies
			// it would not, so such a move is two transactions, out and in.
			if currency[t.To] != currency[t.Account] {
				return l, fmt.Errorf("%s: a transfer between accounts in two currencies is two transactions, one out and one in", what)
			}
			if t.Amount > 0 {
				return l, fmt.Errorf("%s: a transfer leaves its account: type it as a minus", what)
			}
		}
		if t.Payment != "" && !payments[t.Payment] {
			return l, fmt.Errorf("%s: no planned payment %q", what, t.Payment)
		}
		// A paycheck is money in, to somebody the plan has, and pays nothing planned.
		if t.Amount <= 0 || t.To != "" || t.Payment != "" || !slices.ContainsFunc(p.People, func(e Earner) bool { return e.ID == t.Pay }) {
			t.Pay = ""
		}
		// Linked, it pays one.
		t.NotPlanned = t.NotPlanned && t.Payment == ""
		// Counted in full only says something of one that pays a planned payment.
		t.Extra = t.Extra && t.Payment != ""
		// A transfer's arriving half is its To's; one that is no transfer is apart.
		t.ToBank = strings.TrimSpace(t.ToBank)
		if t.To == "" {
			t.ToBank = ""
		}
		t.Apart = t.Apart && t.To == ""
		if len(t.Splits) > 0 {
			sum := 0.0
			for j := range t.Splits {
				sp := &t.Splits[j]
				sp.Category, sp.Note, sp.Amount = strings.TrimSpace(sp.Category), strings.TrimSpace(sp.Note), cents(sp.Amount)
				if sp.Category == "" {
					return l, fmt.Errorf("%s: a part with no category", what)
				}
				sum += sp.Amount
			}
			if math.Abs(sum-t.Amount) >= 0.005 {
				return l, fmt.Errorf("%s: its parts come to %.2f, not %.2f", what, sum, t.Amount)
			}
			// Split, the categories are the parts'.
			t.Category = ""
		}
		// Only money out, and no more than went out, can come back.
		if t.Back = cents(t.Back); t.Back <= 0 || t.Amount >= 0 || t.To != "" {
			t.Back, t.BackBy = 0, ""
		} else if t.Back > -t.Amount+0.005 {
			return l, fmt.Errorf("%s: %.2f back is more than it cost", what, t.Back)
		}
		if t.BackBy = strings.TrimSpace(t.BackBy); t.BackBy != "" {
			if _, err := day(t.BackBy, time.UTC); err != nil || len(t.BackBy) != 10 {
				return l, fmt.Errorf("%s: no day %q to have it back by", what, t.BackBy)
			}
		}
		t.Tap = strings.TrimSpace(t.Tap)
		if _, err := time.Parse(time.RFC3339, t.At); err != nil {
			t.At = ""
		}
		t.Unsure = t.Unsure && t.Review // Looked over, it is sure.
		t.Tags = tags(t.Tags)
		t.ID = ledgerID(t.ID, used)
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	l.Transactions = out
	return l, nil
}

// tags are kept once each, in lower case, trimmed, in the order first given.
func tags(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// ledgerID keeps a transaction's ID when it is its own, else gives it the
// next free "t<n>".
func ledgerID(have string, used map[string]bool) string {
	if have != "" && !used[have] {
		used[have] = true
		return have
	}
	for n := len(used) + 1; ; n++ {
		if id := fmt.Sprintf("t%d", n); !used[id] {
			used[id] = true
			return id
		}
	}
}

// from is the ledger counting from day on (Plan.TrackFrom, YYYY-MM-DD):
// the transactions dated before it left out, as no chart or total counts
// them. Only ever read: the ledger saved keeps them all. None: all of it.
func (l Ledger) from(day string) Ledger {
	if day == "" {
		return l
	}
	kept := make([]Transaction, 0, len(l.Transactions))
	for _, t := range l.Transactions {
		if t.Date >= day {
			kept = append(kept, t)
		}
	}
	l.Transactions = kept
	return l
}
