package finance

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Reminders are what Finances tells the household through the homelab's
// ntfy, each kind on one day only so a nightly run sends it once: a bill
// or card due tomorrow; three days before a paycheck that will leave
// checking under the cushion; a yearly payment renewing in a week; and,
// weekly from the seventh day, balances not typed in since; and what to
// chase, a free trial about to be charged for and a refund that's late. A
// kind named in Plan.Quiet is not sent.
const (
	RemindDue      = "due"
	RemindCushion  = "cushion"
	RemindRenewal  = "renewal"
	RemindBalances = "balances"
	RemindChase    = "chase"
)

// RemindKinds are the kinds, in the order Finances lists them.
var RemindKinds = []string{RemindDue, RemindCushion, RemindRenewal, RemindBalances, RemindChase}

// Reminder is one message: its kind, a title, and its words.
type Reminder struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// cushionAhead is how many days before a paycheck the cushion warning comes.
const cushionAhead = 3

// renewalAhead is how many days before a payment made yearly, or every two years, its reminder comes.
const renewalAhead = 7

// Reminders reads what to tell the household today from a view of the
// plan (ProjectWith for today). Amounts are written by money ("$15.49").
func Reminders(v View, today time.Time, money func(float64) string) []Reminder {
	quiet := map[string]bool{}
	for _, k := range v.Plan.Quiet {
		quiet[k] = true
	}
	day0 := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	on := func(n int) string { return dateOf(day0.AddDate(0, 0, n)) }
	payments := map[string]Payment{}
	for _, x := range v.Plan.WithCards() {
		payments[x.ID] = x
	}
	var out []Reminder
	if !quiet[RemindDue] {
		var due []string
		total := 0.0
		for _, per := range v.Periods {
			for _, r := range per.Rows {
				x, ok := payments[r.Payment]
				if r.Date != on(1) || !ok || r.Saved || r.Into {
					continue
				}
				due = append(due, fmt.Sprintf("%s %s", x.Name, money(r.Amount)))
				total += r.Amount
			}
		}
		if len(due) == 1 {
			out = append(out, Reminder{RemindDue, "Due tomorrow: " + due[0], "It comes out tomorrow."})
		} else if len(due) > 1 {
			out = append(out, Reminder{RemindDue, fmt.Sprintf("%d payments due tomorrow, %s", len(due), money(total)), strings.Join(due, ", ") + "."})
		}
	}
	if !quiet[RemindCushion] && v.Plan.Cushion > 0 {
		for _, per := range v.Periods {
			if per.Pay == nil || per.Pay.Date != on(cushionAhead) || per.Left >= v.Plan.Cushion {
				continue
			}
			out = append(out, Reminder{RemindCushion, fmt.Sprintf("Checking under %s after the paycheck in %d days", money(v.Plan.Cushion), cushionAhead),
				fmt.Sprintf("After the paycheck on %s and its bills, checking is %s, under your %s cushion.", day0.AddDate(0, 0, cushionAhead).Format("Mon, Jan 2"), money(per.Left), money(v.Plan.Cushion))})
		}
	}
	if !quiet[RemindRenewal] {
		var names []string
		how := ""
		for id, next := range v.Next {
			// One with a notice was told of in time to cancel it (chase): "cancel before then" would be too late.
			if x, ok := payments[id]; ok && x.Notice == 0 && (x.Schedule.Every == Yearly || x.Schedule.Every == TwoYears) && next == on(renewalAhead) {
				said := "Yearly, on "
				if x.Schedule.Every == TwoYears {
					said = "Every 2 years, on "
				}
				if how != "" && how != said {
					said = "On " // some of each
				}
				how = said
				names = append(names, fmt.Sprintf("%s (%s)", x.Name, money(x.Amount)))
			}
		}
		sort.Strings(names)
		if len(names) > 0 {
			out = append(out, Reminder{RemindRenewal, "Renewing in a week: " + strings.Join(names, ", "), how + day0.AddDate(0, 0, renewalAhead).Format("Mon, Jan 2") + ". Cancel before then if you no longer use it."})
		}
	}
	if !quiet[RemindBalances] {
		if last, err := day(lastTyped(v.Plan), today.Location()); err == nil {
			if days := int(day0.Sub(last).Hours()/24 + 0.5); days >= 7 && days%7 == 0 {
				out = append(out, Reminder{RemindBalances, fmt.Sprintf("Balances last updated %d days ago", days), "Finances reads ahead from them: Update balances when you can."})
			}
		}
	}
	if !quiet[RemindChase] {
		out = append(out, chase(v, day0, money)...)
	}
	return out
}

// lastTyped is the last day any balance was typed in: the plan's, or an
// account's own, whichever is later; empty with none.
func lastTyped(p Plan) string {
	last := p.Updated
	for _, a := range p.Accounts {
		if a.Updated > last {
			last = a.Updated
		}
	}
	return last
}

// WeekLines is Finances' lines for the weekly summary: what the next paycheck
// leaves in checking, the biggest bills before it, and net worth, with its
// change since a week ago when the balances' history reaches that far.
func WeekLines(v View, today time.Time, money func(float64) string) []string {
	var out []string
	payments := map[string]Payment{}
	for _, x := range v.Plan.WithCards() {
		payments[x.ID] = x
	}
	for i, per := range v.Periods {
		if per.Pay == nil {
			continue
		}
		pay, _ := day(per.Pay.Date, today.Location())
		out = append(out, fmt.Sprintf("Finances: the paycheck on %s leaves checking at %s after its bills", pay.Format("Mon, Jan 2"), money(per.Left)))
		// The bills between now and it: the stretch before.
		if i > 0 {
			rows := append([]Row{}, v.Periods[i-1].Rows...)
			sort.SliceStable(rows, func(a, b int) bool { return rows[a].Amount > rows[b].Amount })
			var big []string
			for _, r := range rows {
				if x, ok := payments[r.Payment]; ok && !r.Saved && !r.Into && len(big) < 3 {
					big = append(big, x.Name+" "+money(r.Amount))
				}
			}
			if len(big) > 0 {
				out = append(out, "Before it: "+strings.Join(big, ", "))
			}
		}
		break
	}
	// Net worth now, and a week ago from each account's history (today's where none reaches back).
	weekAgo := dateOf(time.Date(today.Year(), today.Month(), today.Day()-7, 0, 0, 0, 0, today.Location()))
	now, then, back := 0.0, 0.0, false
	for _, a := range v.Plan.inHome().Accounts {
		sign := 1.0
		if a.Kind == Card || a.Kind == Loan {
			sign = -1
		}
		bal, ok := v.Start[a.ID]
		if !ok {
			bal = a.Balance
		}
		was := bal
		for _, h := range a.History {
			if h.Date <= weekAgo {
				was, back = h.Amount, true
			}
		}
		now += sign * bal
		then += sign * was
	}
	if len(v.Plan.Accounts) > 0 {
		line := "Net worth " + money(now)
		if d := now - then; back && math.Abs(d) >= 0.5 {
			word := "up"
			if d < 0 {
				word = "down"
			}
			line += fmt.Sprintf(", %s %s since last week", word, money(math.Abs(d)))
		}
		out = append(out, line)
	}
	return out
}

// SpentLine is the weekly summary's line of what the ledger says went out
// in the seven days to today, today included: how much, in how many
// transactions, and the payee most of it went to ("Spent this week:
// $412.30 in 9 transactions, the most at Costco, $198.00"). A transfer
// between the household's own accounts is not spending (a loan's payment
// is), and money in is
// not counted against it. "" when nothing went out.
func SpentLine(p Plan, l Ledger, today time.Time, money func(float64) string) string {
	from := dateOf(time.Date(today.Year(), today.Month(), today.Day()-6, 0, 0, 0, 0, today.Location()))
	to := dateOf(today)
	total, n := 0.0, 0
	by := map[string]float64{}
	names := map[string]string{}
	for _, t := range l.inHome(p).asSpent(p, nil).Transactions {
		if t.To != "" || t.Amount >= 0 || t.Date < from || t.Date > to {
			continue
		}
		total -= t.Amount
		n++
		if name := strings.TrimSpace(t.Payee); name != "" {
			key := strings.ToLower(name)
			by[key] -= t.Amount
			if _, ok := names[key]; !ok {
				names[key] = name
			}
		}
	}
	if n == 0 {
		return ""
	}
	word := "transactions"
	if n == 1 {
		word = "transaction"
	}
	line := fmt.Sprintf("Spent this week: %s in %d %s", money(total), n, word)
	// The payee most went to, when there is more than one transaction to set it apart from; the first by name on a tie.
	if n > 1 {
		top, most := "", 0.0
		for key, amount := range by {
			if amount > most+0.005 || (math.Abs(amount-most) < 0.005 && key < top) {
				top, most = key, amount
			}
		}
		if top != "" {
			line += fmt.Sprintf(", the most at %s, %s", names[top], money(most))
		}
	}
	return line
}
