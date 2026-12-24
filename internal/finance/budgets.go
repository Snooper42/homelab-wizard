package finance

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Budget is how much a category may take each month, or each pay period
// (from one payday into checking to the next). A group's budget counts
// its own categories too. With Rollover, what was left last time (or
// spent beyond it) is added to this time's.
type Budget struct {
	Category string  `json:"category"`
	Amount   float64 `json:"amount"`
	// Per is "month" (the default) or "paycheck".
	Per      string `json:"per,omitempty"`
	Rollover bool   `json:"rollover,omitempty"`
	// Since is a day in the month or pay period Rollover was turned on in:
	// each one's from it on rolls into the next, adding up. With none (a
	// plan from before it was kept), only last time's rolls over.
	Since string `json:"since,omitempty"`
}

// BudgetMove is money one budget gave another on a day: it counts in the
// month, or the pay period, of each that the day is in.
type BudgetMove struct {
	Day    string  `json:"day"`
	From   string  `json:"from"`
	To     string  `json:"to"`
	Amount float64 `json:"amount"`
}

// cleanMoves keeps the moves between two budgets there still are, each of
// more than nothing on a day.
func cleanMoves(in []BudgetMove, budgets []Budget) []BudgetMove {
	named := map[string]string{}
	for _, b := range budgets {
		named[strings.ToLower(b.Category)] = b.Category
	}
	var out []BudgetMove
	for _, m := range in {
		m.From, m.To = named[strings.ToLower(strings.TrimSpace(m.From))], named[strings.ToLower(strings.TrimSpace(m.To))]
		m.Amount = cents(m.Amount)
		if _, err := day(m.Day, time.UTC); err != nil || m.From == "" || m.To == "" || m.From == m.To || m.Amount <= 0 {
			continue
		}
		out = append(out, m)
	}
	return out
}

// movedInto is what a budget was given, less what it gave, from one day to
// another, both kept.
func (p Plan) movedInto(budget, from, to string) float64 {
	sum := 0.0
	for _, m := range p.BudgetMoves {
		if m.Day < from || m.Day > to {
			continue
		}
		if strings.EqualFold(m.To, budget) {
			sum += m.Amount
		}
		if strings.EqualFold(m.From, budget) {
			sum -= m.Amount
		}
	}
	return cents(sum)
}

// BudgetRest is this month's spending in what no budget covers (Budgets'
// Everything else): money out less refunds, splits by their parts,
// transfers and money in never.
type BudgetRest struct {
	Start string  `json:"start"`
	Last  string  `json:"last"`
	Spent float64 `json:"spent"`
	// Categories are each category in it, the most spent first; one with
	// none is "".
	Categories []CategorySpend `json:"categories"`
}

// CategorySpend is what a category took.
type CategorySpend struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
}

// BudgetNow is a budget in the month or pay period today is in.
type BudgetNow struct {
	Category string `json:"category"`
	Per      string `json:"per"`
	Start    string `json:"start"` // its first day
	Last     string `json:"last"`  // its last day
	// Amount is what it may take this time: the budget, what rolled over, and
	// what other budgets gave it (less what it gave them).
	Amount float64 `json:"amount"`
	Rolled float64 `json:"rolled,omitempty"`
	Moved  float64 `json:"moved,omitempty"`
	Spent  float64 `json:"spent"`
	Left   float64 `json:"left"`
	// Pace is what would be spent by today at an even pace through it.
	Pace float64 `json:"pace"`
}

// cleanBudgets keeps one budget per category (whatever its case), each
// for more than nothing, a month or a paycheck.
func cleanBudgets(in []Budget) ([]Budget, error) {
	if len(in) == 0 {
		return nil, nil
	}
	seen := map[string]string{} // by name in lower case: as first written
	out := make([]Budget, 0, len(in))
	for _, b := range in {
		b.Category, b.Amount = strings.TrimSpace(b.Category), cents(b.Amount)
		if b.Category == "" {
			return nil, fmt.Errorf("a budget has no category")
		}
		if first, ok := seen[strings.ToLower(b.Category)]; ok {
			return nil, fmt.Errorf("%s has two budgets", first)
		}
		seen[strings.ToLower(b.Category)] = b.Category
		if b.Amount <= 0 {
			return nil, fmt.Errorf("%s: a budget is more than nothing", b.Category)
		}
		if !b.Rollover {
			b.Since = ""
		} else if b.Since = strings.TrimSpace(b.Since); b.Since != "" {
			if _, err := time.Parse("2006-01-02", b.Since); err != nil {
				return nil, fmt.Errorf("%s: rolls over since %q, not a day", b.Category, b.Since)
			}
		}
		switch b.Per {
		case "", "month":
			b.Per = ""
		case Paycheck:
		default:
			return nil, fmt.Errorf("%s: a budget is a month's or a paycheck's, not %q", b.Category, b.Per)
		}
		out = append(out, b)
	}
	return out, nil
}

// spending is what the ledger's money out took in each category from one
// day to another, both kept: money out less refunds, splits by their
// parts, transfers never. A category is keyed in lower case.
func spending(l Ledger, from, to string) map[string]float64 {
	out := map[string]float64{}
	for _, t := range l.Transactions {
		if t.To != "" || t.Date < from || t.Date > to {
			continue
		}
		if len(t.Splits) > 0 {
			for _, sp := range t.Splits {
				out[strings.ToLower(strings.TrimSpace(sp.Category))] -= sp.Amount
			}
		} else {
			out[strings.ToLower(strings.TrimSpace(t.Category))] -= t.Amount
		}
	}
	return out
}

// loanCategory is what a payment into a loan is spent under: the mortgage's
// category, the car's, or Loans (the page's own rule, model.ts).
func (p Plan) loanCategory(cats []Category, t Transaction) string {
	if t.Category != "" {
		return t.Category
	}
	var kinds [3]string
	for _, x := range p.Payments {
		if x.ID == t.Payment {
			kinds[0] = x.Kind
		}
		if x.To == t.To && kinds[2] == "" {
			kinds[2] = x.Kind
		}
	}
	for _, a := range p.Accounts {
		if a.Loan == t.To {
			kinds[1] = a.Kind
		}
	}
	names := []string{"loans"}
	for _, k := range kinds {
		if k == "home" {
			names = []string{"mortgage or rent", "home", "loans"}
			break
		} else if k == "car" {
			names = []string{"car", "loans"}
			break
		}
	}
	for _, n := range names {
		for _, c := range cats {
			if strings.EqualFold(c.Name, n) {
				return c.Name
			}
		}
	}
	return "Loans"
}

// asSpent is the ledger with a payment into a loan spent rather than moved,
// as the plan counts it. A card paid off stays moved: what was bought on it
// is the spending.
func (l Ledger) asSpent(p Plan, cats []Category) Ledger {
	loan := map[string]bool{}
	for _, a := range p.Accounts {
		loan[a.ID] = a.Kind == Loan
	}
	out := make([]Transaction, len(l.Transactions))
	for i, t := range l.Transactions {
		if loan[t.To] && !loan[t.Account] {
			t.Category, t.To = p.loanCategory(cats, t), ""
		}
		out[i] = t
	}
	l.Transactions = out
	return l
}

// spender is spending with each whole month added up once: the budgets of
// a year's months, and what rolls between them, ask for the same few.
func spender(l Ledger) func(from, to string) map[string]float64 {
	months := map[string]map[string]float64{}
	return func(from, to string) map[string]float64 {
		first, err := time.Parse(time.DateOnly, from)
		if err != nil || first.Day() != 1 || first.AddDate(0, 1, -1).Format(time.DateOnly) != to {
			return spending(l, from, to)
		}
		if months[from] == nil {
			months[from] = spending(l, from, to)
		}
		return months[from]
	}
}

// BudgetMonth is a month as its budgets saw it, at what they are now: each
// one's, all of them together, and what none covered.
type BudgetMonth struct {
	Month      string      `json:"month"` // YYYY-MM
	Budgets    []BudgetNow `json:"budgets"`
	Unbudgeted *BudgetRest `json:"unbudgeted,omitempty"`
	// Amount and Spent are all the budgets together, each category once: one
	// in a group with a budget of its own is in the group's.
	Amount float64 `json:"amount"`
	Spent  float64 `json:"spent"`
}

// monthsKept is as many months as the budgets look back, this one with them.
const monthsKept = 13

// budgetMonths are the months back to the ledger's first, this one first. A
// budget a paycheck has the pay periods that began in the month.
func budgetMonths(p Plan, cats []Category, l Ledger, today time.Time) []BudgetMonth {
	if len(p.Budgets) == 0 {
		return nil
	}
	first := ""
	for _, t := range l.Transactions {
		if first == "" || t.Date < first {
			first = t.Date
		}
	}
	spend, group, has := spender(l.asSpent(p, cats)), groupsOf(cats), map[string]bool{}
	for _, b := range p.Budgets {
		has[strings.ToLower(b.Category)] = true
	}
	var out []BudgetMonth
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	for i := range monthsKept {
		from := start.AddDate(0, -i, 0)
		last := from.AddDate(0, 1, -1)
		if i > 0 && dateOf(last) < first {
			break
		}
		at := last
		if i == 0 {
			at = today
		}
		m := BudgetMonth{Month: dateOf(from)[:7], Unbudgeted: budgetRest(p, cats, l, at, spend)}
		for _, b := range p.Budgets {
			n := budgetIn(p, b, group, spend, from, at)
			m.Budgets = append(m.Budgets, n)
			if g := group[strings.ToLower(b.Category)]; g == "" || !has[g] {
				m.Amount += n.Amount
				m.Spent += n.Spent
			}
		}
		m.Amount, m.Spent = cents(m.Amount), cents(m.Spent)
		out = append(out, m)
	}
	return out
}

// budgetIn is a budget in the month from starts, seen on the day at.
func budgetIn(p Plan, b Budget, group map[string]string, spend func(from, to string) map[string]float64, from, at time.Time) BudgetNow {
	if b.Per == Paycheck {
		pays := p.Dates(Schedule{Every: Paycheck}, from, from.AddDate(0, 1, 70))
		n := BudgetNow{Category: b.Category, Per: b.Per}
		for i := 0; i+1 < len(pays) && pays[i].Before(from.AddDate(0, 1, 0)); i++ {
			if n.Start == "" {
				n.Start = dateOf(pays[i])
			}
			n.Last = dateOf(pays[i+1].AddDate(0, 0, -1))
			n.Amount = cents(n.Amount + b.Amount)
		}
		if n.Start != "" {
			n.Spent = spentIn(b.Category, group, spend(n.Start, n.Last))
			n.Moved = p.movedInto(b.Category, n.Start, n.Last)
			n.Amount = cents(n.Amount + n.Moved)
			n.Left, n.Pace = cents(n.Amount-n.Spent), n.Amount
			return n
		}
		b.Per = ""
	}
	return budgetAt(p, b, group, spend, at)
}

// spentIn is what a budget's category took, and a group's own categories.
func spentIn(budget string, group map[string]string, by map[string]float64) float64 {
	budget = strings.ToLower(budget)
	sum := 0.0
	for cat, v := range by {
		if cat != "" && (cat == budget || group[cat] == budget) {
			sum += v
		}
	}
	return cents(sum)
}

// groupsOf is each category's group, both in lower case.
func groupsOf(cats []Category) map[string]string {
	group := map[string]string{}
	for _, c := range cats {
		group[strings.ToLower(c.Name)] = strings.ToLower(c.Parent)
	}
	return group
}

// budgetsNow is each budget in the month, or the pay period, today is in:
// what was spent in its category (and, for a group, its own categories),
// money out less refunds, splits by their parts, transfers never.
func budgetsNow(p Plan, cats []Category, l Ledger, today time.Time) []BudgetNow {
	if len(p.Budgets) == 0 {
		return nil
	}
	group := groupsOf(cats)
	spend := spender(l.asSpent(p, cats))
	var out []BudgetNow
	for _, b := range p.Budgets {
		out = append(out, budgetAt(p, b, group, spend, today))
	}
	return out
}

// budgetAt is a budget in the month, or the pay period, a day is in.
func budgetAt(p Plan, b Budget, group map[string]string, spend func(from, to string) map[string]float64, today time.Time) BudgetNow {
	spent := func(budget string, from, to time.Time) float64 {
		return spentIn(budget, group, spend(dateOf(from), dateOf(to)))
	}
	start, last, prevStart, prevLast := budgetSpan(p, b.Per, today)
	n := BudgetNow{Category: b.Category, Per: b.Per, Start: dateOf(start), Last: dateOf(last), Amount: b.Amount}
	if n.Per == "" {
		n.Per = "month"
	}
	if b.Rollover {
		// Each time before this one that rolls: from the one Since is in, or last time's alone.
		spans := [][2]time.Time{{prevStart, prevLast}}
		if since, err := day(b.Since, today.Location()); err == nil {
			spans = budgetSpans(p, b.Per, since, start)
		}
		for _, sp := range spans {
			if !sp[0].IsZero() {
				n.Rolled += b.Amount + p.movedInto(b.Category, dateOf(sp[0]), dateOf(sp[1])) - spent(b.Category, sp[0], sp[1])
			}
		}
		n.Rolled = cents(n.Rolled)
		n.Amount = cents(n.Amount + n.Rolled)
	}
	n.Moved = p.movedInto(b.Category, n.Start, n.Last)
	n.Amount = cents(n.Amount + n.Moved)
	n.Spent = spent(b.Category, start, last)
	n.Left = cents(n.Amount - n.Spent)
	days := last.Sub(start).Hours()/24 + 1
	gone := today.Sub(start).Hours()/24 + 1
	n.Pace = cents(math.Max(0, n.Amount) * math.Min(1, gone/days))
	return n
}

// budgetSpans are the months, or the pay periods, from the one since is in
// to the one before the one starting on until, oldest first: what a
// budget rolling since then carries. Pay periods with too few paydays
// around them are months, as budgetSpan's are.
func budgetSpans(p Plan, per string, since, until time.Time) [][2]time.Time {
	var out [][2]time.Time
	if per == Paycheck {
		pays := p.Dates(Schedule{Every: Paycheck}, since.AddDate(0, 0, -70), until)
		for i := 0; i+1 < len(pays); i++ {
			from, to := pays[i], pays[i+1].AddDate(0, 0, -1)
			if to.Before(since) || !from.Before(until) {
				continue
			}
			out = append(out, [2]time.Time{from, to})
		}
		if len(out) > 0 || len(pays) > 1 {
			return out
		}
	}
	for m := time.Date(since.Year(), since.Month(), 1, 0, 0, 0, 0, since.Location()); m.Before(until); m = m.AddDate(0, 1, 0) {
		out = append(out, [2]time.Time{m, m.AddDate(0, 1, -1)})
	}
	return out
}

// budgetRest is this month's spending in what no budget covers (none
// with no budgets): a category no budget names, nor its group's.
func budgetRest(p Plan, cats []Category, l Ledger, today time.Time, spend func(from, to string) map[string]float64) *BudgetRest {
	if len(p.Budgets) == 0 {
		return nil
	}
	group := groupsOf(cats)
	covered, income, name := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, b := range p.Budgets {
		covered[strings.ToLower(b.Category)] = true
	}
	for _, c := range cats {
		name[strings.ToLower(c.Name)] = c.Name
		income[strings.ToLower(c.Name)] = c.Income
	}
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	last := start.AddDate(0, 1, -1)
	r := &BudgetRest{Start: dateOf(start), Last: dateOf(last), Categories: []CategorySpend{}}
	// As first written in the ledger, for a category the plan doesn't have.
	for _, t := range l.Transactions {
		for _, c := range append([]string{t.Category}, splitCategories(t)...) {
			if k := strings.ToLower(strings.TrimSpace(c)); name[k] == "" {
				name[k] = strings.TrimSpace(c)
			}
		}
	}
	for cat, v := range spend(r.Start, r.Last) {
		if v = cents(v); v <= 0 || income[cat] || (cat != "" && (covered[cat] || covered[group[cat]])) {
			continue
		}
		r.Categories = append(r.Categories, CategorySpend{Category: name[cat], Spent: v})
		r.Spent += v
	}
	r.Spent = cents(r.Spent)
	sort.Slice(r.Categories, func(i, j int) bool {
		a, b := r.Categories[i], r.Categories[j]
		if a.Spent != b.Spent {
			return a.Spent > b.Spent
		}
		return a.Category < b.Category
	})
	return r
}

func splitCategories(t Transaction) []string {
	out := make([]string, 0, len(t.Splits))
	for _, sp := range t.Splits {
		out = append(out, sp.Category)
	}
	return out
}

// budgetIdeas are budgets made from what was spent: each spending group's,
// or lone category's, average a month over the last three whole months the
// ledger holds (fewer if it holds fewer; a month is whole after the one its
// first transaction is in, and before today's), rounded up to ten, the most
// first. None from a ledger without a whole month.
func budgetIdeas(cats []Category, l Ledger, today time.Time) []Budget {
	first := ""
	for _, t := range l.Transactions {
		if first == "" || t.Date < first {
			first = t.Date
		}
	}
	from, err := day(first, today.Location())
	if err != nil {
		return nil
	}
	from = time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, today.Location()).AddDate(0, 1, 0)
	until := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	if back := until.AddDate(0, -3, 0); from.Before(back) {
		from = back
	}
	months := (until.Year()-from.Year())*12 + int(until.Month()-from.Month())
	if months < 1 {
		return nil
	}
	group, top := groupsOf(cats), map[string]Category{}
	for _, c := range cats {
		if c.Parent == "" && !c.Income {
			top[strings.ToLower(c.Name)] = c
		}
	}
	sums := map[string]float64{}
	for cat, v := range spending(l, dateOf(from), dateOf(until.AddDate(0, 0, -1))) {
		if _, ok := top[cat]; ok {
			sums[cat] += v
		} else if _, ok := top[group[cat]]; ok {
			sums[group[cat]] += v
		}
	}
	var out []Budget
	for cat, sum := range sums {
		if avg := cents(sum / float64(months)); avg > 0 {
			out = append(out, Budget{Category: top[cat].Name, Amount: math.Ceil(avg/10-1e-9) * 10})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Amount != out[j].Amount {
			return out[i].Amount > out[j].Amount
		}
		return out[i].Category < out[j].Category
	})
	return out
}

// budgetSpan is the month, or the pay period, today is in, and the one
// before it: a pay period runs from a payday into checking to the day
// before the next. With no paydays, a paycheck's budget is a month's.
func budgetSpan(p Plan, per string, today time.Time) (start, last, prevStart, prevLast time.Time) {
	if per == Paycheck {
		pays := p.Dates(Schedule{Every: Paycheck}, today.AddDate(0, 0, -70), today.AddDate(0, 0, 70))
		var before, after []time.Time
		for _, d := range pays {
			if d.After(today) {
				after = append(after, d)
			} else {
				before = append(before, d)
			}
		}
		if len(before) > 0 && len(after) > 0 {
			start, last = before[len(before)-1], after[0].AddDate(0, 0, -1)
			if len(before) > 1 {
				prevStart, prevLast = before[len(before)-2], start.AddDate(0, 0, -1)
			}
			return
		}
	}
	start = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	last = start.AddDate(0, 1, -1)
	prevStart, prevLast = start.AddDate(0, -1, 0), start.AddDate(0, 0, -1)
	return
}
