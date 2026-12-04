// Package finance is the household's money plan: who gets paid and when,
// the accounts, and the payments that repeat. It is typed in by hand (no
// bank connection) and kept in the homelab folder, so the nightly backup
// takes it off-site with the other records, encrypted. Project reads it
// forward: each paycheck, what it pays, and what every account holds after.
package finance

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Account kinds. Cards and loans hold what is owed; the rest what is there.
// A home, a car, and collectibles (cards, jewelry, art) are worth what is
// typed in, and no payment comes out of them or goes into them.
const (
	Checking    = "checking"
	Savings     = "savings"
	Card        = "card"
	Investment  = "investment"
	Retirement  = "retirement"
	Loan        = "loan"
	Home        = "home"
	Car         = "car"
	Collectible = "collectible"
	Other       = "other"
)

var kinds = map[string]bool{Checking: true, Savings: true, Card: true, Investment: true, Retirement: true, Loan: true, Home: true, Car: true, Collectible: true, Other: true}

// Owed reports whether an account of this kind holds a debt.
func Owed(kind string) bool { return kind == Card || kind == Loan }

// Plan is everything the household typed in.
type Plan struct {
	People   []Earner  `json:"people"`
	Accounts []Account `json:"accounts"`
	Payments []Payment `json:"payments"`
	// Cushion is the least checking should hold; a paycheck that leaves less is flagged.
	Cushion float64 `json:"cushion"`
	// TrackFrom is the day the household tracks its money from
	// (YYYY-MM-DD, "Track from"; the owner, Nov 16: Jan 1, 2026, so the
	// spending charts don't start with months of card spending and no
	// pay). No chart, total, average or report counts a transaction dated
	// before it, though the ledger keeps them all and Transactions lists
	// them; and net worth goes back to it, worked back from the first
	// balance typed in through the ledger (View.WorthEstimated), never
	// saved. None: every transaction counts, and net worth starts at the
	// first balance.
	TrackFrom string `json:"trackFrom,omitempty"`
	// Updated is the day the balances were last typed in (YYYY-MM-DD): an
	// account's own Updated, when it has one, says when its balance was.
	Updated string `json:"updated,omitempty"`
	// Currency is how amounts are written, an ISO 4217 code (USD when empty).
	Currency string `json:"currency,omitempty"`
	// Rates are how much of Currency one of another currency is, by its
	// code ({"EUR": 1.08}), typed in: for an account kept in that one.
	Rates map[string]float64 `json:"rates,omitempty"`
	// Holidays are the bank holidays a payday moves before: US (when
	// empty), UK (England and Wales), or None (weekends only).
	Holidays string `json:"holidays,omitempty"`
	// Waiting are paychecks and payments dated on or before today that the
	// balances do not have yet, by key (Past.Key): each comes today. Any
	// other paycheck dated on the day its balance was typed in is taken to
	// be in it (a payment comes out that day, unless InBalance says), and
	// one dated after that and before today to have happened.
	Waiting []string `json:"waiting,omitempty"`
	// NotYet is a payday whose checks were not in the balances that day
	// (YYYY-MM-DD): what Waiting was before it. It is still read.
	NotYet string `json:"notYet,omitempty"`
	// InBalance are payments dated on the day their balance was typed in
	// that the household says it has already, by key (Past.Key): nothing
	// more comes out for them. Any other payment that day still comes out.
	InBalance []string `json:"inBalance,omitempty"`
	// Logos are the household's own images for a brand, by its key ("chase"),
	// or for a payment or account with none, by "name:" and its name in
	// lower case: a small PNG, JPEG, or WebP as a data URL, made on the
	// device from a file picked there, so no logo is ever fetched.
	Logos map[string]string `json:"logos,omitempty"`
	// LogosAsked are the keys (as Logos') already asked of the logo
	// service (Logo.dev, opt-in), found or not: each is asked once, so a
	// logo taken away, or one the service hasn't, is never asked again.
	LogosAsked []string `json:"logosAsked,omitempty"`
	// Watch is the tickers followed without owning them (Investments'
	// Watchlist): priced by Ghostfolio, in no account and no worth.
	Watch []Watched `json:"watch,omitempty"`
	// Collection is the cards the household keeps (collection.go), each in
	// a collectible account that is worth what they are.
	Collection []Collected `json:"collection,omitempty"`
	// Categories are what transactions are sorted into, each named once,
	// some under a group (Groceries under Food), each with an icon. None
	// typed in, the screen offers DefaultCategories.
	Categories []Category `json:"categories,omitempty"`
	// Budgets are how much a category may take a month or a paycheck.
	Budgets []Budget `json:"budgets,omitempty"`
	// Goals are money put by for something, from shares of the accounts.
	Goals []Goal `json:"goals,omitempty"`
	// Withdraw is the share (percent) of what is invested that could be
	// spent each year (4 when empty), and Growth what it is taken to grow
	// a year after rising prices (5 when empty): the FIRE estimate's two
	// assumptions, the household's to change.
	Withdraw float64 `json:"withdraw,omitempty"`
	Growth   float64 `json:"growth,omitempty"`
	// Cancelled are payments the household stopped because an app on the
	// homelab does their job now: what each cost a year, the day, and the
	// apps. Recurring adds them up.
	Cancelled []Cancelled `json:"cancelled,omitempty"`
	// Rules are what to do with a payee as it comes in ("Always do this
	// for <payee>"): its name to give it, its category, or both. Each
	// import applies them before anything is guessed.
	Rules []Rule `json:"rules,omitempty"`
	// Quiet are the reminders the household turned off, by kind (due,
	// cushion, renewal, balances): reminders.go.
	Quiet []string `json:"quiet,omitempty"`
	// CalendarKey is the calendar feed's link's key (ics.go): none, no
	// feed; a new one, and the old link stops working. CalendarAmounts
	// puts the amounts in the events.
	CalendarKey     string `json:"calendarKey,omitempty"`
	CalendarAmounts bool   `json:"calendarAmounts,omitempty"`
	// HideAmounts writes every money figure as "$•••" on every screen
	// (⌘⇧H, the View menu, or the eye on Finances), the phones' too, for
	// a screenshot or a screen others can see. Kept in the plan so each
	// device that shows it follows; none (older files) shows them.
	HideAmounts bool `json:"hideAmounts,omitempty"`
	// HoldingsRead is when the investments were last read from Ghostfolio
	// (RFC 3339), none before the first Read now. After it, Finances reads
	// them again on opening once a day, unless ReadByHand.
	HoldingsRead string `json:"holdingsRead,omitempty"`
	ReadByHand   bool   `json:"readByHand,omitempty"`
	// Rev is the file as it was read (never written to it): Save refuses
	// a plan read before another device saved, so one edit cannot quietly
	// undo another. Empty skips the check.
	Rev string `json:"rev,omitempty"`
}

// Holiday calendars a payday can follow.
const (
	US       = "us"
	UK       = "uk"
	Weekends = "none"
)

var currency = regexp.MustCompile(`^[A-Z]{3}$`)

// Earner is someone who gets paid.
type Earner struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Schedule Schedule `json:"schedule"`
	// Net is the take-home pay on each check.
	Net float64 `json:"net"`
	// Gross and the deductions are the pay stub, when typed in.
	Gross      float64     `json:"gross,omitempty"`
	Deductions []Deduction `json:"deductions,omitempty"`
	// Account is where the check lands (the first checking account when empty).
	Account string `json:"account,omitempty"`
}

// Deduction is a line on the pay stub. One with an account (a 401(k))
// adds to it on each paycheck.
type Deduction struct {
	Name    string  `json:"name"`
	Amount  float64 `json:"amount"`
	Account string  `json:"account,omitempty"`
}

// Account is a bank account, a card, an investment, a loan, or a thing owned.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Institution names the bank or brand, for its logo ("chase", "toyota").
	Institution string `json:"institution,omitempty"`
	// Balance is what is there, or for a card or loan what is owed; for a
	// home or car, what it is worth.
	Balance float64 `json:"balance"`
	// Pending is a card's charges not posted yet; they are owed too.
	Pending float64 `json:"pending,omitempty"`
	// Rate is the yearly interest in percent: a savings account earns it;
	// a loan, and a card not paid in full each time, are charged it.
	Rate float64 `json:"rate,omitempty"`
	// Original is a loan's starting amount, for how much is paid.
	Original float64 `json:"original,omitempty"`
	// A loan's papers: the day its first payment was due (YYYY-MM-DD), each
	// payment a month, how many there are, and the finance charge they
	// state. With a first payment day and Original, what it owes is read
	// from them each day, not typed in (loanpapers.go). Payment, when none
	// is said, is what the plan pays into it a month; Term and Charge are
	// optional, and with both the first payment carries the interest for
	// the days before it, as lenders count it.
	FirstDue string  `json:"firstDue,omitempty"`
	Payment  float64 `json:"payment,omitempty"`
	Term     int     `json:"term,omitempty"`
	Charge   float64 `json:"charge,omitempty"`
	// Loan is the loan against a home or car, by its ID.
	Loan string `json:"loan,omitempty"`
	// Detail is a few words: the last four digits, a car's year and model, an address.
	Detail string `json:"detail,omitempty"`
	// Updated is the day the balance was last typed in (YYYY-MM-DD).
	Updated string `json:"updated,omitempty"`
	// History is the balance on each day one was typed in, oldest first:
	// what was there, or for a card or loan what was owed (pending
	// included). Clean keeps it, from Updated and the balance.
	History []Point `json:"history,omitempty"`
	// PaidEach is a card paid off in full with each paycheck into
	// checking, whoever is paid; Spend is about how much goes on it
	// between paychecks. The payoff is a payment of its own as Finances
	// reads ahead (Plan.WithCards), never one saved in the plan.
	PaidEach bool    `json:"paidEach,omitempty"`
	Spend    float64 `json:"spend,omitempty"`
	// Currency is the one it is kept in, when not the plan's (EUR): its
	// amounts, and its transactions', are in it (currency.go).
	Currency string `json:"currency,omitempty"`
	// Bought is what a car cost, BoughtOn the day, and Holds how well it
	// keeps its value ("holds", "fast", or none for most cars): Finances
	// reads its worth today from them (cars.go).
	Bought   float64 `json:"bought,omitempty"`
	BoughtOn string  `json:"boughtOn,omitempty"`
	Holds    string  `json:"holds,omitempty"`
	// Holdings are what an investment account holds, as Ghostfolio last
	// read them (holdings.go); Ghostfolio is the name of its account there
	// when the household matched it by hand, its own name not matching.
	Holdings   []Holding `json:"holdings,omitempty"`
	Ghostfolio string    `json:"ghostfolio,omitempty"`
	// SimpleFIN is the ID SimpleFIN Bridge gives this account at the bank,
	// matched once by hand (From the bank): its transactions and balance
	// come in here (internal/simplefin, opt-in).
	SimpleFIN string `json:"simplefin,omitempty"`
}

// Rule is one "Always do this for <payee>": the payee's name as it comes
// in (as the import makes it from the bank's wording, any capitals), or
// its first words, and the name and the category to give it. At least one
// of the two.
type Rule struct {
	Match string `json:"match"`
	// Prefix: every payee whose name starts with Match's words (Truly
	// Nolen for Truly Nolen 80), not only the one by that name.
	Prefix   bool   `json:"prefix,omitempty"`
	Payee    string `json:"payee,omitempty"`
	Category string `json:"category,omitempty"`
}

// maxRules is as many rules as a plan keeps.
const maxRules = 500

// Cancelled is a payment stopped because an app on the homelab does its
// job: its name, what it cost a year, the day it was cancelled, and the
// apps (by name) that took it over.
type Cancelled struct {
	Name    string  `json:"name"`
	Annual  float64 `json:"annual"`
	Date    string  `json:"date"`
	Because string  `json:"because,omitempty"`
}

// Point is an amount on a day (YYYY-MM-DD).
type Point struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
}

// keptDays is how many days of an account's History are kept: ten years of daily updates.
const keptDays = 3660

// record puts the account's balance on its Updated day in its History,
// in place of what that day had.
func (a *Account) record() {
	if _, err := day(a.Updated, time.UTC); err != nil {
		return
	}
	amount := a.Balance
	if a.Kind == Card {
		amount = a.Owed()
	}
	pt := Point{a.Updated, amount}
	at := sort.Search(len(a.History), func(i int) bool { return a.History[i].Date >= a.Updated })
	switch {
	case at < len(a.History) && a.History[at].Date == a.Updated:
		a.History[at] = pt
	default:
		a.History = append(a.History, Point{})
		copy(a.History[at+1:], a.History[at:])
		a.History[at] = pt
	}
	if n := len(a.History); n > keptDays {
		a.History = a.History[n-keptDays:]
	}
}

// Owed is what a card or loan account is owed now (pending included).
func (a Account) Owed() float64 { return a.Balance + a.Pending }

// Payment is something that comes out on a schedule: a bill, a
// subscription, a card's payment, a transfer to savings; or, with a
// Payer, money that comes in from someone outside the household.
type Payment struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Amount   float64  `json:"amount"`
	Schedule Schedule `json:"schedule"`
	// Kind is its category: home, utilities, car, subscriptions, loans, cards, spending, savings, other.
	Kind string `json:"kind,omitempty"`
	// Institution names the brand, for its logo ("netflix").
	Institution string `json:"institution,omitempty"`
	// Estimate marks an amount that changes (electric): about this much.
	Estimate bool `json:"estimate,omitempty"`
	// From is the account it comes out of (the first checking account when
	// empty), or a card it is charged to: the card owes it, and pays it.
	From string `json:"from,omitempty"`
	// To is an account it goes into: savings or a Roth IRA grow, a loan's debt shrinks.
	To string `json:"to,omitempty"`
	// Card is a card whose whole balance it pays: what the card owes on the
	// day. Amount is then the card's other spending, which the plan does not
	// list, from one payment to the next.
	Card string `json:"card,omitempty"`
	// Type is what a subscription is for: streaming, software, cloud,
	// gaming, news, fitness, food, phone, or other. Empty, the screen
	// suggests one from its brand or name. One this version does not know
	// is kept as it is, so a newer one's choice survives a save here.
	Type string `json:"type,omitempty"`
	// Payer is someone outside the household who sends it ("Jamie", for a
	// share of the mortgage): it comes into To (checking when empty) on its
	// day, out of none of the household's accounts, and starts no pay
	// period as a paycheck does.
	Payer string `json:"payer,omitempty"`
}

// Path is the plan in the homelab folder; the nightly backup copies data/*.json.
func Path(root string) string { return filepath.Join(root, "data", "finance.json") }

// Load reads the plan; none yet is an empty plan.
func Load(path string) (Plan, error) {
	var p Plan
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		p.Rev = noFile
		return p, nil
	}
	if err != nil {
		return p, err
	}
	return ParsePlan(data)
}

// ParsePlan reads a plan from what its file holds, as Load does: on the
// computer, or on a phone that keeps its plan sealed (mobile/finance).
func ParsePlan(data []byte) (Plan, error) {
	var p Plan
	err := json.Unmarshal(data, &p)
	p.Rev = rev(data)
	// One kept before a check it fails (N56) is not handed on.
	p.Logos = keptLogos(p.Logos)
	return p, err
}

// noFile is the Rev of a plan read before there was a file.
const noFile = "new"

// rev names a version of the file: the start of its SHA-256.
func rev(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

var saving sync.Mutex

// ErrChanged is a save of a plan read before another device saved its own.
var ErrChanged = errors.New("Finances were changed on another device after this was read. The latest is shown now: check your change and save it again")

// Save checks the plan and writes it, readable by its owner only: it is
// the household's money. The file is replaced whole, so a write that
// fails partway leaves the last one. A plan whose Rev is not the file's
// is refused with ErrChanged; the plan saved comes back with its new Rev.
func Save(path string, p Plan) (Plan, error) {
	p, err := Clean(p)
	if err != nil {
		return p, err
	}
	was := p.Rev
	p.Rev = ""
	data, err := encode(p)
	if err != nil {
		p.Rev = was
		return p, err
	}
	p.Rev, err = write(path, was, data)
	if err != nil {
		p.Rev = was
		return p, err
	}
	// Pictures no card names any more go after a day; failing to remove one leaves it for the next save.
	_ = pruneCardPictures(filepath.Join(filepath.Dir(path), "finance-cards"), p, time.Now())
	return p, nil
}

// maxMoney is where a number stops being money: nothing a household keeps
// comes near a trillion, and kept as cents a number past it can become
// infinity, which can't be written (N43).
const maxMoney = 1e12

// ErrTooLarge is a plan or ledger with a number too large to be money.
var ErrTooLarge = errors.New("a number in it is too large to be money (a trillion or more): check what was typed or brought in")

// encode is a Finances file's contents, or ErrTooLarge when a number in it
// can't be money: one that can't be encoded, or a trillion or more. A save
// never writes what this refused, so what was there stays (N43: an amount
// of 1e308 once wrote an empty ledger over every transaction).
func encode(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, ErrTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var x any
	if err := dec.Decode(&x); err != nil || !money(x) {
		return nil, ErrTooLarge
	}
	return data, nil
}

// money reports whether every number in x, a decoded file, is under maxMoney.
func money(x any) bool {
	switch v := x.(type) {
	case json.Number:
		f, err := v.Float64()
		return err == nil && math.Abs(f) < maxMoney
	case map[string]any:
		for _, e := range v {
			if !money(e) {
				return false
			}
		}
	case []any:
		for _, e := range v {
			if !money(e) {
				return false
			}
		}
	}
	return true
}

// write replaces a Finances file with data, owner-only, when the file is
// still the one read (its rev was), or with no rev to check; it returns
// the new rev. The computer's app and the phones' server each save;
// within one, a save is checked and written before the next is.
func write(path, was string, data []byte) (string, error) {
	saving.Lock()
	defer saving.Unlock()
	data = append(data, '\n')
	// Checked and written under the lock beside the file, which the other
	// process (the app, or the phones' server) takes too.
	var refused error
	err := lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		if was != "" {
			now := noFile
			if old != nil {
				now = rev(old)
			}
			if now != was {
				refused = ErrChanged
				return nil, false
			}
		}
		return data, true
	})
	if err == nil {
		err = refused
	}
	if err != nil {
		return "", err
	}
	return rev(data), nil
}

var notID = regexp.MustCompile(`[^a-z0-9]+`)

// Clean trims names, gives anything without an ID one, and says what is
// wrong: a name left empty, an unknown kind or schedule, an account that
// does not exist.
func Clean(p Plan) (Plan, error) {
	used := map[string]bool{}
	id := func(have, name, prefix string) string {
		if have != "" && !used[have] {
			used[have] = true
			return have
		}
		base := strings.Trim(notID.ReplaceAllString(strings.ToLower(name), "-"), "-")
		if base == "" {
			base = prefix
		}
		out := base
		for i := 2; used[out]; i++ {
			out = fmt.Sprintf("%s-%d", base, i)
		}
		used[out] = true
		return out
	}
	// The accounts keep their IDs first, so the cards know theirs.
	for i := range p.Accounts {
		if a := &p.Accounts[i]; strings.TrimSpace(a.Name) != "" {
			a.ID = id(a.ID, a.Name, "account")
		}
	}
	held, priced, err := cleanCollection(&p, id)
	if err != nil {
		return p, err
	}
	for i := range p.Accounts {
		a := &p.Accounts[i]
		a.Name = strings.TrimSpace(a.Name)
		if a.Name == "" {
			return p, fmt.Errorf("an account has no name")
		}
		// A collectible account with cards in it is worth what they are, as of the last price set.
		if worth, ok := held[a.ID]; ok && a.Kind == Collectible {
			a.Balance = math.Round(worth*100) / 100
			if priced[a.ID] > a.Updated {
				a.Updated = priced[a.ID]
			}
		}
		if !kinds[a.Kind] {
			return p, fmt.Errorf("%s: unknown kind %q", a.Name, a.Kind)
		}
		// Paid off with each paycheck is a card's alone; spending is never below nothing.
		if a.Kind != Card {
			a.PaidEach, a.Spend = false, 0
		}
		a.Spend = math.Max(0, a.Spend)
		if err := cleanCar(a); err != nil {
			return p, err
		}
		if err := cleanHoldings(a); err != nil {
			return p, err
		}
		sort.SliceStable(a.History, func(i, j int) bool { return a.History[i].Date < a.History[j].Date })
		a.record()
	}
	if err := cleanCurrencies(&p); err != nil {
		return p, err
	}
	if err := cleanGoals(&p, id); err != nil {
		return p, err
	}
	if p.Withdraw < 0 || p.Withdraw > 20 || math.IsNaN(p.Withdraw) {
		return p, fmt.Errorf("a share to spend a year of %v%%: between 0 and 20", p.Withdraw)
	}
	if p.Growth < -10 || p.Growth > 20 || math.IsNaN(p.Growth) {
		return p, fmt.Errorf("growth of %v%% a year: between -10 and 20", p.Growth)
	}
	if _, err := time.Parse(time.RFC3339, p.HoldingsRead); p.HoldingsRead != "" && err != nil {
		return p, fmt.Errorf("investments read at %q, which is no time", p.HoldingsRead)
	}
	if err := calendarError(p.CalendarKey); err != nil {
		return p, err
	}
	if p.CalendarKey == "" {
		p.CalendarAmounts = false
	}
	quiet := map[string]bool{}
	for _, k := range p.Quiet {
		known := false
		for _, r := range RemindKinds {
			known = known || k == r
		}
		if !known {
			return p, fmt.Errorf("no reminder %q to turn off", k)
		}
		quiet[k] = true
	}
	p.Quiet = nil
	for _, k := range RemindKinds {
		if quiet[k] {
			p.Quiet = append(p.Quiet, k)
		}
	}
	// Each payee's name once (and once as a start): a newer rule replaces the older, whatever its capitals.
	if len(p.Rules) > maxRules {
		return p, fmt.Errorf("%d rules: at most %d", len(p.Rules), maxRules)
	}
	var rules []Rule
	at := map[string]int{}
	for _, r := range p.Rules {
		r.Match, r.Payee, r.Category = strings.TrimSpace(r.Match), strings.TrimSpace(r.Payee), strings.TrimSpace(r.Category)
		if r.Match == "" || len([]rune(r.Match)) > 100 || len([]rune(r.Payee)) > 100 || len([]rune(r.Category)) > 100 {
			return p, fmt.Errorf("a rule needs the payee's name as it comes in, up to 100 letters: %q", r.Match)
		}
		if r.Payee == "" && r.Category == "" {
			return p, fmt.Errorf("the rule for %s does nothing: give it a name or a category", r.Match)
		}
		k := strings.ToLower(r.Match)
		if r.Prefix {
			k += "\x00…"
		}
		if i, ok := at[k]; ok {
			rules = append(rules[:i], rules[i+1:]...)
			for m, j := range at {
				if j > i {
					at[m] = j - 1
				}
			}
		}
		at[k] = len(rules)
		rules = append(rules, r)
	}
	p.Rules = rules
	for i := range p.Cancelled {
		c := &p.Cancelled[i]
		c.Name, c.Because = strings.TrimSpace(c.Name), strings.TrimSpace(c.Because)
		if c.Name == "" || !(c.Annual >= 0) || math.IsInf(c.Annual, 0) {
			return p, fmt.Errorf("a payment cancelled has no name or a cost of %v", c.Annual)
		}
		if _, err := day(c.Date, time.UTC); err != nil || len(c.Date) != 10 {
			return p, fmt.Errorf("%s: cancelled on no date %q (YYYY-MM-DD)", c.Name, c.Date)
		}
		c.Annual = cents(c.Annual)
	}
	accounts := map[string]Account{}
	for _, a := range p.Accounts {
		accounts[a.ID] = a
	}
	known := func(what, ref string, want ...string) error {
		if ref == "" {
			return nil
		}
		a, ok := accounts[ref]
		if !ok {
			return fmt.Errorf("%s: no account %q", what, ref)
		}
		if len(want) > 0 && !contains(want, a.Kind) {
			return fmt.Errorf("%s: %s is not a %s", what, a.Name, strings.Join(want, " or "))
		}
		return nil
	}
	for _, a := range p.Accounts {
		if err := known(a.Name, a.Loan, Loan); err != nil {
			return p, err
		}
	}
	for i := range p.People {
		e := &p.People[i]
		e.Name = strings.TrimSpace(e.Name)
		if e.Name == "" {
			return p, fmt.Errorf("someone who gets paid has no name")
		}
		if err := e.Schedule.check(e.Name); err != nil || e.Schedule.Every == Paycheck {
			if err == nil {
				err = fmt.Errorf("%s: paid with each paycheck is no schedule", e.Name)
			}
			return p, err
		}
		if err := known(e.Name, e.Account); err != nil {
			return p, err
		}
		for _, d := range e.Deductions {
			if err := known(e.Name+"'s "+d.Name, d.Account); err != nil {
				return p, err
			}
		}
		e.ID = id(e.ID, e.Name, "person")
	}
	paid := map[string]bool{}
	for _, e := range p.People {
		paid[e.ID] = true
	}
	for i := range p.Payments {
		x := &p.Payments[i]
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" {
			return p, fmt.Errorf("a payment has no name")
		}
		if err := x.Schedule.check(x.Name); err != nil {
			return p, err
		}
		if x.Schedule.Every == Paycheck && x.Schedule.Person != "" && !paid[x.Schedule.Person] {
			return p, fmt.Errorf("%s: no one %q is paid", x.Name, x.Schedule.Person)
		}
		for _, err := range []error{known(x.Name, x.From), known(x.Name, x.To), known(x.Name, x.Card, Card)} {
			if err != nil {
				return p, err
			}
		}
		if x.Card != "" && x.Card == x.From {
			return p, fmt.Errorf("%s: a card cannot pay itself off", x.Name)
		}
		x.Payer = strings.TrimSpace(x.Payer)
		if x.Payer != "" && (x.From != "" || x.Card != "") {
			return p, fmt.Errorf("%s: it comes from %s, so out of none of your accounts", x.Name, x.Payer)
		}
		if a := accounts[x.Card]; x.Card != "" && a.PaidEach {
			return p, fmt.Errorf("%s: %s is paid off with each paycheck already; turn that off on the card, or delete this payment", x.Name, a.Name)
		}
		x.Type = strings.ToLower(strings.TrimSpace(x.Type))
		x.ID = id(x.ID, x.Name, "payment")
	}
	if p.Cushion < 0 {
		p.Cushion = 0
	}
	p.Logos = keptLogos(p.Logos)
	p.LogosAsked = keptAsked(p.LogosAsked)
	p.Watch = cleanWatch(p.Watch)
	cats, err := cleanCategories(p.Categories)
	if err != nil {
		return p, err
	}
	p.Categories = cats
	if p.Budgets, err = cleanBudgets(p.Budgets); err != nil {
		return p, err
	}
	if _, err := day(p.TrackFrom, time.UTC); p.TrackFrom != "" && err != nil {
		return p, fmt.Errorf("track from: %q is not a day", p.TrackFrom)
	}
	if p.Holidays != "" && p.Holidays != US && p.Holidays != UK && p.Holidays != Weekends {
		return p, fmt.Errorf("unknown bank holidays %q", p.Holidays)
	}
	p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
	if p.Currency != "" && !currency.MatchString(p.Currency) {
		return p, fmt.Errorf("unknown currency %q", p.Currency)
	}
	return p, nil
}

// Dates are the days a schedule comes from from through to: its own, or
// with each paycheck, the days that person is paid (moved before a weekend
// or holiday).
func (p Plan) Dates(s Schedule, from, to time.Time) []time.Time {
	if s.Every != Paycheck {
		return s.Dates(from, to)
	}
	if until, ok := s.until(from.Location()); ok && until.Before(to) {
		to = until
	}
	checking := ""
	for _, a := range p.Accounts {
		if a.Kind == Checking {
			checking = a.ID
			break
		}
	}
	var out []time.Time
	seen := map[time.Time]bool{}
	for _, e := range p.People {
		// Someone's own, or with no one named, each paycheck into checking (two on a day are one day).
		if s.Person != "" && e.ID != s.Person || s.Person == "" && e.Account != "" && e.Account != checking {
			continue
		}
		for _, due := range e.Schedule.Dates(from.AddDate(0, 0, -10), to) {
			if d, _ := BankDayIn(due, p.Holidays); !d.Before(from) && !d.After(to) && !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// MaxLogo is the most an image of one's own may take in the file: the
// screen makes it 96 pixels square, which comes to far less.
const MaxLogo = 64 << 10

// ownLogo is an image of one's own: a PNG, JPEG, or WebP data URL, nothing that can run.
var ownLogo = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/]+=*$`)

// MaxLogoSide is the most pixels an image of one's own may be on a side
// (N56). The screen draws each one into 96 pixels square before keeping it,
// so a real one is far smaller; a few kilobytes can say 20,000 pixels
// square, which a phone or a browser then sets out to unpack into
// gigabytes.
const MaxLogoSide = 1024

// keptLogos are the images of one's own that are small pictures as data
// URLs; the rest are dropped (in a map of its own: the caller's stays as it
// was), and none kept is nil.
func keptLogos(in map[string]string) map[string]string {
	var logos map[string]string
	for k, img := range in {
		if strings.TrimSpace(k) != "" && len(img) <= MaxLogo && ownLogo.MatchString(img) && logoFits(img) {
			if logos == nil {
				logos = map[string]string{}
			}
			logos[k] = img
		}
	}
	return logos
}

// logoFits reports whether a data URL ownLogo matched is an image of the
// type it says, at most MaxLogoSide pixels on each side, read from its
// header alone.
func logoFits(url string) bool {
	head, data, _ := strings.Cut(url, ",")
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return false
	}
	var w, h int
	switch head {
	case "data:image/png;base64":
		c, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return false
		}
		w, h = c.Width, c.Height
	case "data:image/jpeg;base64":
		c, err := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return false
		}
		w, h = c.Width, c.Height
	case "data:image/webp;base64":
		var ok bool
		if w, h, ok = webpSize(b); !ok {
			return false
		}
	default:
		return false
	}
	return w > 0 && h > 0 && w <= MaxLogoSide && h <= MaxLogoSide
}

// webpSize reads a still WebP's size from its header: a lossy or lossless
// image alone, or one with an alpha channel (VP8X), where the image inside
// must be no larger than the canvas it names. An animation is refused.
func webpSize(b []byte) (w, h int, ok bool) {
	if len(b) < 30 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, false
	}
	if string(b[12:16]) != "VP8X" {
		return webpFrame(string(b[12:16]), b[20:])
	}
	if b[20]&0x02 != 0 { // animated
		return 0, 0, false
	}
	w = 1 + (int(b[24]) | int(b[25])<<8 | int(b[26])<<16)
	h = 1 + (int(b[27]) | int(b[28])<<8 | int(b[29])<<16)
	for pos := 30; pos+8 <= len(b); {
		fourcc, size := string(b[pos:pos+4]), int(binary.LittleEndian.Uint32(b[pos+4:pos+8]))
		if size < 0 || size > len(b)-pos-8 {
			return 0, 0, false
		}
		if fourcc == "VP8 " || fourcc == "VP8L" {
			fw, fh, ok := webpFrame(fourcc, b[pos+8:pos+8+size])
			return w, h, ok && fw <= w && fh <= h
		}
		pos += 8 + size + size%2
	}
	return 0, 0, false
}

// webpFrame reads a lossy ("VP8 ") or lossless ("VP8L") image's size from
// the start of its bitstream.
func webpFrame(fourcc string, p []byte) (w, h int, ok bool) {
	switch {
	case fourcc == "VP8L" && len(p) >= 5 && p[0] == 0x2f:
		bits := binary.LittleEndian.Uint32(p[1:5])
		return 1 + int(bits&0x3fff), 1 + int(bits>>14&0x3fff), true
	case fourcc == "VP8 " && len(p) >= 10 && p[3] == 0x9d && p[4] == 0x01 && p[5] == 0x2a:
		return int(binary.LittleEndian.Uint16(p[6:8]) & 0x3fff), int(binary.LittleEndian.Uint16(p[8:10]) & 0x3fff), true
	}
	return 0, 0, false
}

// CardID is the ID of a card's payoff with each paycheck (Account.PaidEach).
func CardID(card string) string { return "card:" + card }

// WithCards is the plan's payments and, for each card paid off in full
// with each paycheck, its payoff: the card's whole balance on each payday
// into checking, its spending in between estimated at Spend.
func (p Plan) WithCards() []Payment {
	out := append([]Payment{}, p.Payments...)
	for _, a := range p.Accounts {
		if a.Kind == Card && a.PaidEach {
			out = append(out, Payment{ID: CardID(a.ID), Name: a.Name, Amount: a.Spend, Kind: "cards", Institution: a.Institution, Card: a.ID, Schedule: Schedule{Every: Paycheck}})
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// day reads a YYYY-MM-DD date at midnight in loc.
func day(s string, loc *time.Location) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", s, loc)
}

// dateOf is t's day, YYYY-MM-DD.
func dateOf(t time.Time) string { return t.Format("2006-01-02") }
