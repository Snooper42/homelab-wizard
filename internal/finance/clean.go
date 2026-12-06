package finance

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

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
