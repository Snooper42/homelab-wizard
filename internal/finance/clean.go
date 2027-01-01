package finance

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

var notID = regexp.MustCompile(`[^a-z0-9]+`)

// accountGroup is a kind of account in Plan.AccountOrder, by the screens' key.
var accountGroup = regexp.MustCompile(`^group:(cash|cards|investments|property|collectibles|other|loans)$`)

// Clean trims names, gives anything without an ID one, and says what is
// wrong: a name left empty, an unknown kind or schedule, an account that
// does not exist.
func Clean(p Plan) (Plan, error) {
	c := &cleaner{p: &p, used: map[string]bool{}, taken: idsOf(p)}
	// The order matters: accounts get their IDs before anything points at
	// them, and people theirs before payments name who is paid.
	for _, step := range []func() error{
		c.cleanAccounts,
		c.cleanOrder,
		func() error { return cleanCurrencies(c.p) },
		func() error { return cleanGoals(c.p, c.id) },
		c.cleanSettings,
		c.cleanQuiet,
		c.cleanRules,
		c.cleanCancelled,
		c.cleanLoans,
		c.cleanPeople,
		c.cleanWhose,
		c.cleanScores,
		c.cleanEvents,
		c.cleanPayments,
		c.cleanSkipped,
		c.cleanRest,
	} {
		if err := step(); err != nil {
			return p, err
		}
	}
	return p, nil
}

// idsOf is every ID the plan has already. The ledger, the skipped days and
// the goals name things by them, so a new account called as a payment is
// never takes the payment's.
func idsOf(p Plan) map[string]bool {
	out := map[string]bool{}
	for _, a := range p.Accounts {
		out[a.ID] = true
	}
	for _, x := range p.Collection {
		out[x.ID] = true
	}
	for _, g := range p.Goals {
		out[g.ID] = true
	}
	for _, e := range p.Events {
		out[e.ID] = true
	}
	for _, s := range p.Scores {
		out[s.ID] = true
	}
	for _, e := range p.People {
		out[e.ID] = true
	}
	for _, x := range p.Payments {
		out[x.ID] = true
	}
	return out
}

// cleaner is one Clean: the plan being cleaned, the IDs given so far, those
// it came with, and the accounts by ID once they are settled.
type cleaner struct {
	p        *Plan
	used     map[string]bool
	taken    map[string]bool
	accounts map[string]Account
}

// id keeps have when it is free, or makes one from name (or prefix).
func (c *cleaner) id(have, name, prefix string) string {
	if have != "" && !c.used[have] {
		c.used[have] = true
		return have
	}
	base := strings.Trim(notID.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = prefix
	}
	out := base
	for i := 2; c.used[out] || c.taken[out]; i++ {
		out = fmt.Sprintf("%s-%d", base, i)
	}
	c.used[out] = true
	return out
}

func (c *cleaner) cleanAccounts() error {
	p := c.p
	// The accounts keep their IDs first, so the cards know theirs.
	for i := range p.Accounts {
		if a := &p.Accounts[i]; strings.TrimSpace(a.Name) != "" {
			a.ID = c.id(a.ID, a.Name, "account")
		}
	}
	held, priced, err := cleanCollection(p, c.id)
	if err != nil {
		return err
	}
	for i := range p.Accounts {
		a := &p.Accounts[i]
		a.Name = strings.TrimSpace(a.Name)
		if a.Name == "" {
			return fmt.Errorf("an account has no name")
		}
		// A collectible account with cards in it is worth what they are, as of the last price set.
		if worth, ok := held[a.ID]; ok && a.Kind == Collectible {
			a.Balance = math.Round(worth*100) / 100
			if priced[a.ID] > a.Updated {
				a.Updated = priced[a.ID]
			}
		}
		if !kinds[a.Kind] {
			return fmt.Errorf("%s: unknown kind %q", a.Name, a.Kind)
		}
		// Paid off with each paycheck is a card's alone; spending is never below nothing.
		if a.Kind != Card {
			a.PaidEach, a.Spend = false, 0
		}
		if err := cleanRewards(a); err != nil {
			return err
		}
		a.Spend = math.Max(0, a.Spend)
		if err := cleanCar(a); err != nil {
			return err
		}
		if err := cleanHoldings(a); err != nil {
			return err
		}
		if err := cleanUnposted(a); err != nil {
			return err
		}
		sort.SliceStable(a.History, func(i, j int) bool { return a.History[i].Date < a.History[j].Date })
		a.record()
	}
	return nil
}

func (c *cleaner) cleanSettings() error {
	p := c.p
	if p.Withdraw < 0 || p.Withdraw > 20 || math.IsNaN(p.Withdraw) {
		return fmt.Errorf("a share to spend a year of %v%%: between 0 and 20", p.Withdraw)
	}
	if p.Growth < -10 || p.Growth > 20 || math.IsNaN(p.Growth) {
		return fmt.Errorf("growth of %v%% a year: between -10 and 20", p.Growth)
	}
	if !(p.FireSpend >= 0) || math.IsInf(p.FireSpend, 0) {
		return fmt.Errorf("a month's spending is nothing or more")
	}
	if p.FireSave != nil && (!(*p.FireSave >= 0) || math.IsInf(*p.FireSave, 0)) {
		return fmt.Errorf("what is put by a month is nothing or more")
	}
	// An account that went counts no more.
	p.FireAccounts = slices.DeleteFunc(slices.Clone(p.FireAccounts), func(id string) bool {
		return !slices.ContainsFunc(p.Accounts, func(a Account) bool { return a.ID == id })
	})
	if _, err := time.Parse(time.RFC3339, p.HoldingsRead); p.HoldingsRead != "" && err != nil {
		return fmt.Errorf("investments read at %q, which is no time", p.HoldingsRead)
	}
	if err := calendarError(p.CalendarKey); err != nil {
		return err
	}
	if p.CalendarKey == "" {
		p.CalendarAmounts = false
	}
	return nil
}

// cleanOrder keeps each name in the accounts' order once: an account the plan
// has, or a group.
func (c *cleaner) cleanOrder() error {
	p := c.p
	have, seen := map[string]bool{}, map[string]bool{}
	for _, a := range p.Accounts {
		have[a.ID] = true
	}
	var kept []string
	for _, k := range p.AccountOrder {
		if seen[k] || !have[k] && !accountGroup.MatchString(k) {
			continue
		}
		seen[k] = true
		kept = append(kept, k)
	}
	p.AccountOrder = kept
	return nil
}

// cleanSkipped keeps each skipped day once, of a payment or a person the plan has.
func (c *cleaner) cleanSkipped() error {
	p := c.p
	have, seen := map[string]bool{}, map[string]bool{}
	for _, x := range p.Payments {
		have["payment:"+x.ID] = true
	}
	for _, e := range p.People {
		have["pay:"+e.ID] = true
	}
	var kept []string
	for _, k := range p.Skipped {
		at := strings.LastIndex(k, ":")
		if at < 0 || !have[k[:at]] || seen[k] {
			continue
		}
		if _, err := day(k[at+1:], time.UTC); err != nil {
			continue
		}
		seen[k] = true
		kept = append(kept, k)
	}
	p.Skipped = kept
	return nil
}

func (c *cleaner) cleanQuiet() error {
	p := c.p
	quiet := map[string]bool{}
	for _, k := range p.Quiet {
		known := false
		for _, r := range RemindKinds {
			known = known || k == r
		}
		if !known {
			return fmt.Errorf("no reminder %q to turn off", k)
		}
		quiet[k] = true
	}
	p.Quiet = nil
	for _, k := range RemindKinds {
		if quiet[k] {
			p.Quiet = append(p.Quiet, k)
		}
	}
	return nil
}

// cleanRules keeps each payee's name once (and once as a start, and once
// for each amounts and account): a newer rule replaces the older, whatever
// its capitals. One for an account that is gone goes with it, never on to
// every account.
func (c *cleaner) cleanRules() error {
	p := c.p
	all := p.AllRules()
	if len(all) > maxRules {
		return fmt.Errorf("%d rules: at most %d", len(all), maxRules)
	}
	var rules []Rule
	at := map[string]int{}
	for _, r := range all {
		r.Match, r.Payee, r.Category = strings.TrimSpace(r.Match), strings.TrimSpace(r.Payee), strings.TrimSpace(r.Category)
		if r.Match == "" || len([]rune(r.Match)) > 100 || len([]rune(r.Payee)) > 100 || len([]rune(r.Category)) > 100 {
			return fmt.Errorf("a rule needs the payee's name as it comes in, up to 100 letters: %q", r.Match)
		}
		if of := tags([]string{r.Tag}); len(of) == 1 {
			r.Tag = of[0]
		} else {
			r.Tag = ""
		}
		if len([]rune(r.Tag)) > 100 {
			return fmt.Errorf("the rule for %s: its tag is over 100 letters", r.Match)
		}
		if r.Payee == "" && r.Category == "" && r.Tag == "" {
			return fmt.Errorf("the rule for %s does nothing: give it a name, a category or a tag", r.Match)
		}
		if r.Min < 0 || r.Max < 0 || math.IsNaN(r.Min+r.Max) || math.IsInf(r.Min+r.Max, 0) || r.Max > 0 && r.Max < r.Min {
			return fmt.Errorf("the rule for %s: its amounts go from the least to the most", r.Match)
		}
		if r.Account != "" && !slices.ContainsFunc(p.Accounts, func(a Account) bool { return a.ID == r.Account }) {
			continue
		}
		k := fmt.Sprintf("%s\x00%g\x00%g\x00%s", strings.ToLower(r.Match), r.Min, r.Max, r.Account)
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
	p.Rules, p.NarrowRules = nil, nil
	for _, r := range rules {
		if r.limits() > 0 || r.Tag != "" {
			p.NarrowRules = append(p.NarrowRules, r)
		} else {
			p.Rules = append(p.Rules, r)
		}
	}
	return nil
}

func (c *cleaner) cleanCancelled() error {
	for i := range c.p.Cancelled {
		x := &c.p.Cancelled[i]
		x.Name, x.Because = strings.TrimSpace(x.Name), strings.TrimSpace(x.Because)
		if x.Name == "" || !(x.Annual >= 0) || math.IsInf(x.Annual, 0) {
			return fmt.Errorf("a payment cancelled has no name or a cost of %v", x.Annual)
		}
		if _, err := day(x.Date, time.UTC); err != nil || len(x.Date) != 10 {
			return fmt.Errorf("%s: cancelled on no date %q (YYYY-MM-DD)", x.Name, x.Date)
		}
		x.Annual = cents(x.Annual)
	}
	return nil
}

// cleanLoans settles the accounts by ID, then checks each loan named exists.
func (c *cleaner) cleanLoans() error {
	c.accounts = map[string]Account{}
	for _, a := range c.p.Accounts {
		c.accounts[a.ID] = a
	}
	for _, a := range c.p.Accounts {
		if err := c.known(a.Name, a.Loan, Loan); err != nil {
			return err
		}
	}
	return nil
}

// known says what is wrong with ref, an account named by what: none by
// that ID, or not of a kind in want.
func (c *cleaner) known(what, ref string, want ...string) error {
	if ref == "" {
		return nil
	}
	a, ok := c.accounts[ref]
	if !ok {
		return fmt.Errorf("%s: no account %q", what, ref)
	}
	if len(want) > 0 && !contains(want, a.Kind) {
		return fmt.Errorf("%s: %s is not a %s", what, a.Name, strings.Join(want, " or "))
	}
	return nil
}

func (c *cleaner) cleanPeople() error {
	for i := range c.p.People {
		e := &c.p.People[i]
		e.Name = strings.TrimSpace(e.Name)
		if e.Name == "" {
			return fmt.Errorf("someone who gets paid has no name")
		}
		if err := e.Schedule.check(e.Name); err != nil || e.Schedule.Every == Paycheck {
			if err == nil {
				err = fmt.Errorf("%s: paid with each paycheck is no schedule", e.Name)
			}
			return err
		}
		if err := c.known(e.Name, e.Account); err != nil {
			return err
		}
		for _, d := range e.Deductions {
			if err := c.known(e.Name+"'s "+d.Name, d.Account); err != nil {
				return err
			}
		}
		if err := cleanChanges(e); err != nil {
			return err
		}
		e.ID = c.id(e.ID, e.Name, "person")
	}
	return nil
}

// cleanChanges checks each pay change has a day and a take-home, and puts
// them oldest first: two on one day would leave which one holds unclear.
func cleanUnposted(a *Account) error {
	if a.SimpleFIN == "" || len(a.Unposted) == 0 {
		a.Unposted = nil // the bank's alone
		return nil
	}
	if len(a.Unposted) > maxUnposted {
		return fmt.Errorf("%s: more than %d pending", a.Name, maxUnposted)
	}
	for _, u := range a.Unposted {
		if _, err := time.Parse(time.DateOnly, u.Date); err != nil || u.Amount == 0 || math.IsNaN(u.Amount) || math.IsInf(u.Amount, 0) || len(u.Payee) > 200 {
			return fmt.Errorf("%s: a pending charge that can't be read", a.Name)
		}
	}
	return nil
}

func cleanChanges(e *Earner) error {
	for i := range e.Changes {
		x := &e.Changes[i]
		if _, err := day(x.From, time.UTC); err != nil || len(x.From) != 10 {
			return fmt.Errorf("%s: a pay change on no date %q (YYYY-MM-DD)", e.Name, x.From)
		}
		if !(x.Net > 0) || math.IsInf(x.Net, 0) || !(x.Gross >= 0) || math.IsInf(x.Gross, 0) {
			return fmt.Errorf("%s: the pay from %s has no take-home", e.Name, x.From)
		}
		x.Net, x.Gross = cents(x.Net), cents(x.Gross)
	}
	sort.SliceStable(e.Changes, func(i, j int) bool { return e.Changes[i].From < e.Changes[j].From })
	for i := 1; i < len(e.Changes); i++ {
		if e.Changes[i].From == e.Changes[i-1].From {
			return fmt.Errorf("%s: two pay changes on %s", e.Name, e.Changes[i].From)
		}
	}
	return nil
}

// cleanWhose gives an account whose person has left the plan back to
// everyone, and checks how shared bills are split.
func (c *cleaner) cleanWhose() error {
	here := map[string]bool{}
	for _, e := range c.p.People {
		here[e.ID] = true
	}
	for i := range c.p.Accounts {
		if a := &c.p.Accounts[i]; !here[a.Whose] {
			a.Whose = ""
		}
	}
	if c.p.Split != "" && c.p.Split != "income" {
		return fmt.Errorf("shared bills split %q: evenly, or by income", c.p.Split)
	}
	return nil
}

func (c *cleaner) cleanPayments() error {
	paid := map[string]bool{}
	for _, e := range c.p.People {
		paid[e.ID] = true
	}
	for i := range c.p.Payments {
		x := &c.p.Payments[i]
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" {
			return fmt.Errorf("a payment has no name")
		}
		if err := x.Schedule.check(x.Name); err != nil {
			return err
		}
		if x.Schedule.Every == Paycheck && x.Schedule.Person != "" && !paid[x.Schedule.Person] {
			return fmt.Errorf("%s: no one %q is paid", x.Name, x.Schedule.Person)
		}
		for _, err := range []error{c.known(x.Name, x.From), c.known(x.Name, x.To), c.known(x.Name, x.Card, Card)} {
			if err != nil {
				return err
			}
		}
		if x.Card != "" && x.Card == x.From {
			return fmt.Errorf("%s: a card cannot pay itself off", x.Name)
		}
		x.Payer = strings.TrimSpace(x.Payer)
		if x.Payer != "" && (x.From != "" || x.Card != "") {
			return fmt.Errorf("%s: it comes from %s, so out of none of your accounts", x.Name, x.Payer)
		}
		if a := c.accounts[x.Card]; x.Card != "" && a.PaidEach {
			return fmt.Errorf("%s: %s is paid off with each paycheck already; turn that off on the card, or delete this payment", x.Name, a.Name)
		}
		// Someone else's money, or a card's balance, is never on trial.
		x.Trial = x.Trial && x.Payer == "" && x.Card == ""
		if x.Notice < 0 || x.Notice > maxNotice {
			return fmt.Errorf("%s: the notice to cancel is from 1 to %d days", x.Name, maxNotice)
		}
		if monthsApart[x.Schedule.Every] < 2 || x.Payer != "" || x.Card != "" {
			x.Notice = 0
		}
		if _, err := day(x.Kept, time.UTC); err != nil || x.Notice == 0 {
			x.Kept = ""
		}
		x.Type = strings.ToLower(strings.TrimSpace(x.Type))
		x.ID = c.id(x.ID, x.Name, "payment")
	}
	return nil
}

// cleanRest covers the plan's own settings: cushion, logos, watch list,
// categories, budgets, tracking start, bank holidays and currency.
func (c *cleaner) cleanRest() error {
	p := c.p
	if p.Cushion < 0 {
		p.Cushion = 0
	}
	p.Logos = keptLogos(p.Logos)
	p.LogosAsked = keptAsked(p.LogosAsked)
	p.LogosTried = keptAsked(p.LogosTried)
	p.LogosPicked = keptAsked(p.LogosPicked)
	p.Watch = cleanWatch(p.Watch)
	p.Reports = cleanReports(p.Reports, p.Accounts)
	cats, err := cleanCategories(p.Categories)
	if err != nil {
		return err
	}
	p.Categories = cats
	if p.Budgets, err = cleanBudgets(p.Budgets); err != nil {
		return err
	}
	p.BudgetMoves = cleanMoves(p.BudgetMoves, p.Budgets)
	if _, err := day(p.TrackFrom, time.UTC); p.TrackFrom != "" && err != nil {
		return fmt.Errorf("track from: %q is not a day", p.TrackFrom)
	}
	if p.Holidays != "" && p.Holidays != US && p.Holidays != UK && p.Holidays != Weekends {
		return fmt.Errorf("unknown bank holidays %q", p.Holidays)
	}
	p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
	if p.Currency != "" && !currency.MatchString(p.Currency) {
		return fmt.Errorf("unknown currency %q", p.Currency)
	}
	return nil
}
