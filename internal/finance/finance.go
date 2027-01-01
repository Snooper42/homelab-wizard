// Package finance is the household's money plan: who gets paid and when,
// the accounts, and the payments that repeat. It is typed in by hand (no
// bank connection) and kept in the homelab folder, so the nightly backup
// takes it off-site with the other records, encrypted. Project reads it
// forward: each paycheck, what it pays, and what every account holds after.
package finance

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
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
	// AccountOrder is the order the screens list them in, the household's
	// own: account IDs and "group:<kind of account>" (group:cash). The list
	// above keeps its order, which says which checking the plan reads.
	AccountOrder []string  `json:"accountOrder,omitempty"`
	Payments     []Payment `json:"payments"`
	// Cushion is the least checking should hold; a paycheck that leaves less is flagged.
	Cushion float64 `json:"cushion"`
	// TrackFrom is the day the household tracks its money from
	// (YYYY-MM-DD, "Track from", so the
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
	// Skipped are days a payment won't be paid (a bill waived, or paid
	// some other way), by key (Past.Key): nothing comes out for them, and
	// they aren't asked about.
	// A paycheck's ("pay:<person>:<date>") only says its transaction isn't
	// to be asked for: the plan counts it as ever.
	Skipped []string `json:"skipped,omitempty"`
	// Logos are the household's own images for a brand, by its key ("chase"),
	// or for a payment or account with none, by "name:" and its name in
	// lower case: a small PNG, JPEG, or WebP as a data URL, made on the
	// device from a file picked there, so no logo is ever fetched.
	Logos map[string]string `json:"logos,omitempty"`
	// LogosAsked are the keys (as Logos') already asked of the logo
	// service (Logo.dev, opt-in), found or not: each is asked once, so a
	// logo taken away, or one the service hasn't, is never asked again.
	LogosAsked []string `json:"logosAsked,omitempty"`
	// LogosTried are the keys the logo service is done with: asked at the
	// size kept now (sitelogo.LogoSize) and by every name worth trying, or
	// picked or taken away by hand. A key in LogosAsked alone was asked
	// before both, and is asked once more.
	LogosTried []string `json:"logosTried,omitempty"`
	// LogosPicked are the keys whose image was picked by hand since the app
	// draws brands itself: only these go over a drawn logo. An image kept
	// before then stays in Logos, unseen where its brand is drawn.
	LogosPicked []string `json:"logosPicked,omitempty"`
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
	// BudgetMoves are money one budget gave another, for one month or pay
	// period only: the budgets themselves stay as set.
	BudgetMoves []BudgetMove `json:"budgetMoves,omitempty"`
	// Goals are money put by for something, from shares of the accounts.
	Goals []Goal `json:"goals,omitempty"`
	// Scores are credit scores typed in by hand (scores.go).
	Scores []Score `json:"scores,omitempty"`
	// Events are what Net worth's long forecast counts, years off (events.go).
	Events []LifeEvent `json:"events,omitempty"`
	// Reports are the ones kept by name on Reports, to open again.
	Reports []SavedReport `json:"reports,omitempty"`
	// Withdraw is the share (percent) of what is invested that could be
	// spent each year (4 when empty), and Growth what it is taken to grow
	// a year after rising prices (5 when empty): the FIRE estimate's two
	// assumptions, the household's to change.
	Withdraw float64 `json:"withdraw,omitempty"`
	Growth   float64 `json:"growth,omitempty"`
	// What the estimate of financial independence reads in place of the
	// plan's own: the accounts that count (none, every investment and
	// retirement account), a month's spending, and what is put by a month.
	FireAccounts []string `json:"fireAccounts,omitempty"`
	FireSpend    float64  `json:"fireSpend,omitempty"`
	FireSave     *float64 `json:"fireSave,omitempty"`
	// Cancelled are payments the household stopped because an app on the
	// homelab does their job now: what each cost a year, the day, and the
	// apps. Recurring adds them up.
	Cancelled []Cancelled `json:"cancelled,omitempty"`
	// Rules are what to do with a payee as it comes in ("Always do this
	// for <payee>"): its name to give it, its category, or both. Each
	// import applies them before anything is guessed.
	Rules []Rule `json:"rules,omitempty"`
	// NarrowRules are those for only some amounts or one account, or that
	// add a tag. They are kept apart because the iPhone app writes Rules back
	// with the fields it knows: a rule for one amount would become one for all.
	NarrowRules []Rule `json:"narrowRules,omitempty"`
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
	// Said is what the plan said each paycheck would leave in checking,
	// kept at each save (said.go).
	Said []Said `json:"said,omitempty"`
	// HoldingsRead is when the investments were last read from Ghostfolio
	// (RFC 3339), none before the first Read now. After it, Finances reads
	// them again on opening once a day, unless ReadByHand.
	HoldingsRead string `json:"holdingsRead,omitempty"`
	ReadByHand   bool   `json:"readByHand,omitempty"`
	// Rev is the file as it was read (never written to it): Save refuses
	// a plan read before another device saved, so one edit cannot quietly
	// undo another. Empty skips the check.
	Rev string `json:"rev,omitempty"`
	// Split is how shared bills are divided between the people who are
	// paid: "" evenly, "income" by what each takes home.
	Split string `json:"split,omitempty"`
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
	// Changes are the pay from a day on (a raise, a new job), oldest first:
	// each holds from its day until the next. Net, Gross and the
	// deductions above are the pay before the first.
	Changes []PayChange `json:"changes,omitempty"`
}

// PayChange is the pay on each check from a day on. A gross left out is
// kept from before it; the deductions are kept as they were.
type PayChange struct {
	From  string  `json:"from"`
	Net   float64 `json:"net"`
	Gross float64 `json:"gross,omitempty"`
}

// On is the earner as paid on a day: the last change on or before it,
// over the pay before any.
func (e *Earner) On(day time.Time) *Earner {
	k := dateOf(day)
	if len(e.Changes) == 0 || e.Changes[0].From > k {
		return e
	}
	o := *e
	for _, c := range e.Changes {
		if c.From > k {
			break
		}
		o.Net = c.Net
		if c.Gross > 0 {
			o.Gross = c.Gross
		}
	}
	return &o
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
	// Whose is the person (Earner.ID) it belongs to; "" is everyone's.
	Whose string `json:"whose,omitempty"`
	// Updated is the day the balance was last typed in (YYYY-MM-DD), and
	// TypedAt the moment (RFC 3339, UTC): what is added later that day
	// (Transaction.At) comes on top of it.
	Updated string `json:"updated,omitempty"`
	TypedAt string `json:"typedAt,omitempty"`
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
	// Rewards are what a card gives back, for which to use where.
	Rewards []Reward `json:"rewards,omitempty"`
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
	// PaidIn is what had been paid into it on each day Ghostfolio was read,
	// oldest first: its buys less its sales and dividends, and its cash
	// (ghostfolio.putInto), so a sale at a profit is none. Beside History, it tells money put in from money made.
	PaidIn []Point `json:"paidIn,omitempty"`
	// SimpleFIN is the ID SimpleFIN Bridge gives this account at the bank,
	// matched once by hand (From the bank): its transactions and balance
	// come in here (internal/simplefin, opt-in).
	SimpleFIN string `json:"simplefin,omitempty"`
	// Unposted are its charges and deposits the bank hasn't posted yet, as
	// it last said: replaced whole at each read, and never in the ledger,
	// where each comes in once posted. A card's are in Pending.
	Unposted []Unposted `json:"unposted,omitempty"`
}

// Unposted is one the bank still shows as pending: money out below zero.
type Unposted struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	Payee  string  `json:"payee"`
}

// maxUnposted is as many as an account keeps.
const maxUnposted = 100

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
	// Min and Max are the least and the most it is for, money in or out
	// (Costco from 30 to 60 is its gas); none, any amount.
	Min float64 `json:"min,omitempty"`
	Max float64 `json:"max,omitempty"`
	// Account is the only account it is for, by ID; none, every one.
	Account string `json:"account,omitempty"`
	// Tag is one to add.
	Tag string `json:"tag,omitempty"`
}

// holds is whether the rule's amounts and account are the transaction's.
func (r Rule) holds(amount float64, account string) bool {
	size := math.Round(math.Abs(amount)*100) / 100
	return size >= r.Min && (r.Max == 0 || size <= r.Max) && (r.Account == "" || r.Account == account)
}

// limits is how much narrower than its name the rule is.
func (r Rule) limits() int {
	n := 0
	for _, on := range []bool{r.Min > 0, r.Max > 0, r.Account != ""} {
		if on {
			n++
		}
	}
	return n
}

// AllRules are the plan's rules, the narrower ones too.
func (p Plan) AllRules() []Rule { return slices.Concat(p.Rules, p.NarrowRules) }

// RuleFor is the rule for a payee as it comes in, on an account and for an
// amount: one for its name before one it starts with, the longest start
// first; of two alike, the narrower. importData.ts's ruleFor is the same.
func RuleFor(rules []Rule, payee string, amount float64, account string) *Rule {
	want := strings.ToLower(strings.TrimSpace(payee))
	if want == "" {
		return nil
	}
	var best *Rule
	var top [2]int
	for i := range rules {
		r := &rules[i]
		m := strings.ToLower(strings.TrimSpace(r.Match))
		if m == "" || want != m && !(r.Prefix && strings.HasPrefix(want, m+" ")) || !r.holds(amount, account) {
			continue
		}
		name := len([]rune(m))
		if !r.Prefix {
			name = math.MaxInt
		}
		if rank := [2]int{name, r.limits()}; best == nil || slices.Compare(rank[:], top[:]) > 0 {
			best, top = r, rank
		}
	}
	return best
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
	// Trial is a free trial: its first payment, on Schedule.Start, is the
	// first one charged, and there is time to cancel until then.
	Trial bool `json:"trial,omitempty"`
	// Notice is how many days before it renews it must be cancelled (a gym, an insurance): 0, it can be cancelled up to
	// the day. Only one that comes every 2 months or more seldom has it.
	Notice int `json:"notice,omitempty"`
	// Kept is the renewal (YYYY-MM-DD) the household has decided to keep it past, so nothing asks about that one again.
	Kept string `json:"kept,omitempty"`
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
