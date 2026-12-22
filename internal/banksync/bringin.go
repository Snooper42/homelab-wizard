package banksync

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

const (
	// overlap is how many days before an account's newest transaction from
	// the bank are read again: a charge can post days after it was made.
	overlap = 5
	// moveDays is how far apart a transfer's two halves may be, matchDays
	// how far a row may be from the day of a payment it names, amountDays
	// from one it only has the amount of, unless that is bigAmount or
	// more: as the screen's import has them (importData.ts).
	moveDays   = 3
	matchDays  = 16
	amountDays = 5
	bigAmount  = 100
)

// Result is what one read brought in.
type Result struct {
	Added    int `json:"added"`    // new transactions, waiting under To review
	Matched  int `json:"matched"`  // ones in already, typed or from a file, now known by the bank's ID
	Balances int `json:"balances"` // balances set to the bank's
	Missing  int `json:"missing"`  // accounts matched here that the bank no longer lists
	Pending  int `json:"pending"`  // accounts whose pending charges changed
}

// row is one of the bank's transactions, its payee as a person writes it
// and, when that says less, the bank's own wording.
type row struct {
	simplefin.Transaction
	payee, raw string
	category   string // a rule's
}

// bringIn puts what the bank read into the ledger and the plan, as the
// screen's From the bank does, for each account matched to one of the
// bank's by hand (Account.SimpleFIN): a transaction in already is never
// brought in twice, and one that came in before (seen, by seenKey) and was
// deleted since stays deleted. seen gains what this read had. gone is whether
// an account not in the read is gone from its bank, not only unread.
func bringIn(p finance.Plan, l finance.Ledger, read simplefin.Read, gone func(string) bool, seen map[string]string, now time.Time) (finance.Plan, finance.Ledger, Result) {
	var res Result
	p.Accounts = append([]finance.Account{}, p.Accounts...)
	txs := append([]finance.Transaction{}, l.Transactions...)
	dues := finance.ProjectWith(p, l, now, 1).Dues
	for i := range p.Accounts {
		a := &p.Accounts[i]
		b := bankOf(read, a.SimpleFIN)
		if b == nil && a.SimpleFIN != "" && gone(a.SimpleFIN) {
			res.Missing++
		}
		if b == nil || !sameCurrency(p, *a, b.Currency) {
			continue
		}
		rows, from := rowsOf(p, txs, a.ID, *b)
		in := alreadyIn(rows, a.ID, txs, from)
		res.Matched += in.known
		var fresh []finance.Transaction
		pays := newPayer(p, txs, dues)
		for j, r := range rows {
			key := seenKey(b.ID, r.ID)
			_, before := seen[key]
			if r.ID != "" {
				seen[key] = r.Date
			}
			if in.at[j] || before {
				continue
			}
			fresh = append(fresh, transactionOf(r, a.ID, txs, pays))
		}
		txs = append(txs, fresh...)
		res.Added += len(fresh)
		took := takeBalance(a, *b)
		if took {
			res.Balances++
		}
		if takePending(a, *b, txs, took) {
			res.Pending++
		}
	}
	l.Transactions = txs
	return p, l, res
}

func seenKey(account, id string) string { return account + "/" + id }

func bankOf(read simplefin.Read, id string) *simplefin.Account {
	for i := range read.Accounts {
		if id != "" && read.Accounts[i].ID == id {
			return &read.Accounts[i]
		}
	}
	return nil
}

// sameCurrency is whether the bank keeps the account in the currency it is
// kept in here: one it doesn't is left to be brought in by hand.
func sameCurrency(p finance.Plan, a finance.Account, bank string) bool {
	first := func(s ...string) string {
		for _, c := range s {
			if c != "" {
				return strings.ToUpper(c)
			}
		}
		return ""
	}
	return bank == "" || strings.EqualFold(bank, first(a.Currency, p.Currency, "USD"))
}

// takeBalance sets the account's balance to the bank's when the bank's is
// of a later day than the one here: one typed in since stays. A loan read
// from its papers and an account Ghostfolio reads keep their own.
func takeBalance(a *finance.Account, b simplefin.Account) bool {
	if b.BalanceDate == "" || b.BalanceDate <= a.Updated || a.FirstDue != "" || len(a.Holdings) > 0 {
		return false
	}
	a.Balance = cents(b.Balance)
	if a.Kind == finance.Card || a.Kind == finance.Loan {
		a.Balance = cents(-b.Balance) // what is owed, which the bank writes below zero
	}
	a.Updated = b.BalanceDate
	return true
}

// takePending replaces the account's pending charges with the bank's: one
// that posted is gone from them, and in the ledger by the same read. One
// typed in already isn't said twice. A card's are owed too (Pending),
// beside the bank's balance (took, or taken that day before): never beside
// one typed in since.
func takePending(a *finance.Account, b simplefin.Account, txs []finance.Transaction, took bool) bool {
	var list []finance.Unposted
	used, owes := map[int]bool{}, 0.0
	for _, t := range b.Pending {
		if t.Amount = cents(t.Amount); t.Amount == 0 || t.Date == "" || len(list) == pendingMost {
			continue
		}
		typed := -1
		for i, q := range txs {
			if !used[i] && q.Account == a.ID && q.Bank == "" && math.Abs(q.Amount-t.Amount) < 0.005 && apart(q.Date, t.Date) <= overlap {
				typed = i
				break
			}
		}
		if typed >= 0 {
			used[typed] = true
			continue
		}
		list = append(list, finance.Unposted{Date: t.Date, Amount: t.Amount, Payee: cut(cleanPayee(t.Payee))})
		owes -= t.Amount
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Date > list[j].Date })
	was, wasOwed := a.Unposted, a.Pending
	a.Unposted = list
	if a.Kind == finance.Card && (took || b.BalanceDate != "" && b.BalanceDate == a.Updated) && (len(list) > 0 || len(was) > 0 || took) {
		a.Pending = cents(max(owes, 0))
	}
	return !slices.Equal(was, list) || a.Pending != wasOwed
}

// pendingMost is as many pending as an account shows (finance keeps 100).
const pendingMost = 100

// cut keeps a payee to what the plan takes.
func cut(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60])
	}
	return s
}

// rowsOf are the bank's transactions on the account, from overlap days
// before the newest one it gave before (from); the first time all of them,
// from the first one's day.
func rowsOf(p finance.Plan, txs []finance.Transaction, account string, b simplefin.Account) (out []row, from string) {
	for _, q := range txs {
		if (q.Account == account && q.Bank != "" || q.To == account && q.ToBank != "") && q.Date > from {
			from = q.Date
		}
	}
	if d, err := time.Parse(time.DateOnly, from); err == nil {
		from = d.AddDate(0, 0, -overlap).Format(time.DateOnly)
	}
	renamed := renames(txs)
	for _, t := range b.Transactions {
		t.Amount = cents(t.Amount)
		if t.Amount == 0 || t.Pending || t.Date < from || t.Date == "" {
			continue
		}
		r := row{Transaction: t, payee: cleanPayee(t.Payee)}
		if said := one(t.Payee); !strings.EqualFold(said, r.payee) {
			r.raw = said
		}
		rule := ruleFor(p.Rules, r.payee)
		if name := renamed[strings.ToLower(r.payee)]; name != "" && r.raw != "" {
			r.payee = name
		}
		if rule != nil {
			r.category = rule.Category
			if rule.Payee != "" {
				r.payee = rule.Payee
			}
		}
		out = append(out, r)
	}
	if from == "" && len(out) > 0 {
		from = out[0].Date // the bank's are oldest first
	}
	return out, from
}

// inAlready are the rows in the ledger already, by their place; known is
// how many of those took the bank's ID now.
type inAlready struct {
	at    map[int]bool
	known int
}

// alreadyIn finds each row in the ledger, one transaction for each: by the
// bank's ID; by its day, amount and payee; by the bank's wording kept in a
// note; then one with no ID typed in within overlap days (typed the day it
// was bought, posted days later). That last one only from the day the rows
// start: before it, the bank's own row for it isn't here to claim it. What
// it finds takes the bank's ID.
func alreadyIn(rows []row, account string, txs []finance.Transaction, from string) inAlready {
	out := inAlready{at: map[int]bool{}}
	used := map[int]bool{}
	find := func(ok func(r row, q finance.Transaction) bool) {
		for i, r := range rows {
			if out.at[i] {
				continue
			}
			best, gap := -1, 0
			for j, q := range txs {
				if g := apart(q.Date, r.Date); !used[j] && ok(r, q) && (best < 0 || g < gap) {
					best, gap = j, g
				}
			}
			if best < 0 {
				continue
			}
			used[best], out.at[i] = true, true
			q := &txs[best]
			switch {
			case r.ID == "":
			case q.To == account && q.ToBank == "":
				q.ToBank = r.ID
				out.known++
			case q.Account == account && q.Bank == "":
				q.Bank = r.ID
				out.known++
			}
		}
	}
	amount := func(r row, q finance.Transaction) bool {
		if q.To == account {
			return math.Abs(q.Amount+r.Amount) < 0.005
		}
		return q.Account == account && math.Abs(q.Amount-r.Amount) < 0.005
	}
	who := func(r row, q finance.Transaction) bool {
		return q.Payee == "" || r.payee == "" || alike(q.Payee, r.payee) || r.raw != "" && alike(q.Payee, r.raw)
	}
	find(func(r row, q finance.Transaction) bool {
		return r.ID != "" && (q.Account == account && q.Bank == r.ID || q.To == account && q.ToBank == r.ID)
	})
	find(func(r row, q finance.Transaction) bool {
		if !amount(r, q) {
			return false
		}
		if q.To == account {
			return apart(q.Date, r.Date) <= moveDays && (who(r, q) || q.ToBank != "")
		}
		return q.Date == r.Date && who(r, q)
	})
	find(func(r row, q finance.Transaction) bool {
		said := r.raw
		if said == "" {
			said = r.payee
		}
		return said != "" && q.To == "" && q.Date == r.Date && amount(r, q) && strings.Contains(q.Note, said)
	})
	find(func(r row, q finance.Transaction) bool {
		return q.Account == account && q.Bank == "" && q.Payee != "" && r.payee != "" && amount(r, q) && who(r, q) &&
			q.Date >= from && q.Date <= r.Date && apart(q.Date, r.Date) <= overlap
	})
	return out
}

// transactionOf is a row as it goes in the ledger, waiting for a look: its
// category a rule's, else the one the payee had last; its logo the payee's.
func transactionOf(r row, account string, txs []finance.Transaction, pays *payer) finance.Transaction {
	t := finance.Transaction{Date: r.Date, Account: account, Amount: r.Amount, Payee: r.payee, Category: r.category, Note: r.Memo, Bank: r.ID, Review: true}
	if r.raw != "" {
		t.Note = r.raw
		if r.Memo != "" {
			t.Note = r.Memo + " (" + r.raw + ")"
		}
	}
	for i := len(txs) - 1; i >= 0 && r.payee != ""; i-- {
		if q := txs[i]; strings.EqualFold(q.Payee, r.payee) {
			if t.Category == "" {
				t.Category = q.Category
			}
			if t.Institution == "" {
				t.Institution = q.Institution
			}
		}
	}
	t.Payment = pays.paymentOf(r, account)
	return t
}

var bracketed = regexp.MustCompile(`\(([^()]+)\)\s*$`)

// renames are the payees renamed by hand, from the name the bank's wording
// (kept in the note) comes in as: HOA for Sunset Palms Eas.
func renames(txs []finance.Transaction) map[string]string {
	out := map[string]string{}
	for _, q := range txs {
		if q.Payee == "" || q.Note == "" || q.To != "" {
			continue
		}
		said := q.Note
		if m := bracketed.FindStringSubmatch(said); m != nil {
			said = m[1]
		}
		from := cleanPayee(said)
		if from == "" || strings.EqualFold(from, q.Payee) || strings.EqualFold(from, said) {
			continue
		}
		raw := words(flat(said))
		for _, w := range strings.Fields(flat(q.Payee)) {
			if !raw[w] {
				out[strings.ToLower(from)] = q.Payee
				break
			}
		}
	}
	return out
}

// ruleFor is the rule for a payee as it comes in: one for its name first,
// else the longest it starts with.
func ruleFor(rules []finance.Rule, payee string) *finance.Rule {
	want := strings.ToLower(strings.TrimSpace(payee))
	if want == "" {
		return nil
	}
	var best *finance.Rule
	size := 0
	for i := range rules {
		m := strings.ToLower(strings.TrimSpace(rules[i].Match))
		switch {
		case m == "":
		case !rules[i].Prefix && want == m:
			return &rules[i]
		case rules[i].Prefix && (want == m || strings.HasPrefix(want, m+" ")) && len(m) > size:
			best, size = &rules[i], len(m)
		}
	}
	return best
}

// payer finds the planned payment a row pays, no day of one paid twice.
type payer struct {
	payments []finance.Payment
	checking string
	dues     map[string][]string
	taken    map[string]bool
	learned  map[string]bool
}

func newPayer(p finance.Plan, txs []finance.Transaction, dues map[string][]string) *payer {
	y := &payer{payments: p.Payments, dues: dues, taken: map[string]bool{}, learned: map[string]bool{}}
	for _, a := range p.Accounts {
		if a.Kind == finance.Checking {
			y.checking = a.ID
			break
		}
	}
	for _, q := range txs {
		if q.Payment == "" {
			continue
		}
		if q.Payee != "" && q.To == "" {
			y.learned[payeeKey(q.Payee)+"\x00"+q.Payment] = true
		}
		best, gap := "", matchDays+1
		for _, d := range dues[q.Payment] {
			if g := apart(d, q.Date); g < gap {
				best, gap = d, g
			}
		}
		if best != "" {
			y.taken[q.Payment+" "+best] = true
		}
	}
	return y
}

func payeeKey(s string) string { return strings.ToLower(cleanPayee(s)) }

// paymentOf is the payment a row pays, by its name (or a payee that paid it
// before) and an amount near it, or by its amount to the cent when only
// one payment has it; "" when none does, or two do as well.
func (y *payer) paymentOf(r row, account string) string {
	if r.payee == "" {
		return ""
	}
	type hit struct {
		payment, due string
		gap          int
		off          float64
	}
	paid := math.Abs(r.Amount)
	var byName, byAmount []hit
	for _, x := range y.payments {
		if x.Card != "" || x.Amount <= 0 || !y.side(x, r.Amount, account) {
			continue
		}
		off := math.Abs(paid - x.Amount)
		by := x.Name
		if x.Payer != "" {
			by = x.Payer
		}
		tolerance := x.Amount * 0.1
		if x.Estimate || x.Kind == "utilities" {
			tolerance = x.Amount * 0.4
		}
		known := off <= tolerance+0.005 && (alike(r.payee, by) || y.learned[payeeKey(r.payee)+"\x00"+x.ID])
		for _, due := range y.dues[x.ID] {
			h := hit{x.ID, due, apart(due, r.Date), off}
			if h.gap > matchDays || y.taken[x.ID+" "+due] {
				continue
			}
			if known {
				byName = append(byName, h)
			}
			if off < 0.005 && (h.gap <= amountDays || x.Amount >= bigAmount) {
				byAmount = append(byAmount, h)
			}
		}
	}
	nearest := func(l []hit) {
		sort.SliceStable(l, func(i, j int) bool { return l[i].gap < l[j].gap || l[i].gap == l[j].gap && l[i].off < l[j].off })
	}
	var got hit
	if nearest(byName); len(byName) > 0 {
		got = byName[0]
		for _, h := range byName[1:] {
			if h.payment != got.payment && h.gap == got.gap && h.off == got.off {
				return ""
			}
		}
	} else if nearest(byAmount); len(byAmount) > 0 {
		got = byAmount[0]
		for _, h := range byAmount[1:] {
			if h.payment != got.payment {
				return ""
			}
		}
	} else {
		return ""
	}
	y.taken[got.payment+" "+got.due] = true
	return got.payment
}

// side is whether money moving that way on the account could pay x: out of
// the account it comes from, or from outside into the one it goes to.
func (y *payer) side(x finance.Payment, amount float64, account string) bool {
	at := x.From
	if x.Payer != "" {
		at = x.To
	}
	if at == "" {
		at = y.checking
	}
	return at == account && (amount > 0) == (x.Payer != "")
}

// apart is how many days are between two (YYYY-MM-DD); far when either isn't one.
func apart(a, b string) int {
	x, err := time.Parse(time.DateOnly, a)
	y, err2 := time.Parse(time.DateOnly, b)
	if err != nil || err2 != nil {
		return math.MaxInt32
	}
	return int(math.Abs(x.Sub(y).Hours() / 24))
}

func cents(f float64) float64 { return math.Round(f*100) / 100 }
