package servecmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Amounts as Finances' screen writes them, in the plan's currency.
func TestMoneyIn(t *testing.T) {
	for _, c := range []struct {
		code string
		n    float64
		want string
	}{
		{"", 0, "$0.00"}, {"USD", 1234.5, "$1,234.50"}, {"usd", -12, "−$12.00"}, {"EUR", 1234567.891, "€1,234,567.89"},
		{"GBP", 999.999, "£1,000.00"}, {"CHF", 5, "CHF 5.00"}, {"USD", 100, "$100.00"}, {"USD", 100000, "$100,000.00"},
	} {
		if got := moneyIn(c.code)(c.n); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.code, c.n, got, c.want)
		}
	}
}

// From the nightly job: no plan, nothing; with one, today's reminders,
// once a day; and the weekly summary's Finances lines.
func TestSendFinanceReminders(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	out := &bytes.Buffer{}
	h, err := newCmd(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	oct31 := time.Date(2026, 10, 31, 3, 30, 0, 0, time.Local)
	h.SendFinanceReminders(context.Background(), oct31)
	if strings.Contains(out.String(), "Finances") || h.FinanceLines(oct31) != nil {
		t.Fatalf("with no plan: %s", out)
	}
	plan := finance.Plan{Updated: "2026-10-30",
		Accounts: []finance.Account{{Name: "Checking", Kind: finance.Checking, Balance: 5000}},
		People:   []finance.Earner{{Name: "Alex", Net: 2000, Schedule: finance.Schedule{Every: finance.Biweekly, Start: "2026-11-06"}}},
		Payments: []finance.Payment{{Name: "Mortgage", Amount: 1845, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-01"}}}}
	if _, err := finance.Save(finance.Path(root), plan); err != nil {
		t.Fatal(err)
	}
	h.SendFinanceReminders(context.Background(), oct31)
	h.SendFinanceReminders(context.Background(), oct31.Add(time.Hour))
	if n := strings.Count(out.String(), "Finances: Due tomorrow: Mortgage $1,845.00"); n != 1 {
		t.Fatalf("sent %d times:\n%s", n, out)
	}
	if data, err := os.ReadFile(filepath.Join(h.LogsDir(), "finance-reminders.json")); err != nil || !strings.Contains(string(data), "2026-10-31") {
		t.Errorf("the day sent: %s %v", data, err)
	}
	lines := h.FinanceLines(oct31)
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "Finances: the paycheck on Fri, Nov 6 leaves checking at $") || lines[1] != "Before it: Mortgage $1,845.00" {
		t.Errorf("the weekly lines: %q", lines)
	}
	if strings.Contains(strings.Join(lines, "\n"), "Spent this week") {
		t.Errorf("spent with no transactions: %q", lines)
	}
	// With transactions, what went out this week closes them.
	saved, err := finance.Load(finance.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := finance.SaveLedger(finance.LedgerPath(root), finance.Ledger{Transactions: []finance.Transaction{{Date: "2026-10-29", Account: saved.Accounts[0].ID, Amount: -48.2, Payee: "Shell"}}}, saved); err != nil {
		t.Fatal(err)
	}
	if lines := h.FinanceLines(oct31); lines[len(lines)-1] != "Spent this week: $48.20 in 1 transaction" {
		t.Errorf("with a transaction: %q", lines)
	}
}

// homelab serve's calendar: the plan's key and nothing else, the paydays
// and bills in it, amounts only when the plan says so; no key, no feed.
func TestFinanceCalendar(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.financeCalendar(""); ok {
		t.Fatal("a feed with no plan")
	}
	key := strings.Repeat("k3y", 12)
	// Paid every two weeks, so the plan reads weeks ahead whatever day the test runs on.
	plan := finance.Plan{Accounts: []finance.Account{{Name: "Checking", Kind: finance.Checking, Balance: 5000}},
		People:   []finance.Earner{{Name: "Alex", Net: 2000, Schedule: finance.Schedule{Every: finance.Biweekly, Start: "2026-01-02"}}},
		Payments: []finance.Payment{{Name: "Mortgage", Amount: 1845, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-01"}}}}
	first, err := finance.Save(finance.Path(root), plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.financeCalendar(""); ok {
		t.Error("a feed with no key in the plan")
	}
	plan.CalendarKey, plan.Rev = key, first.Rev
	keyed, err := finance.Save(finance.Path(root), plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{"", key[:len(key)-1], key + "x", strings.ToUpper(key)} {
		if _, ok := h.financeCalendar(wrong); ok {
			t.Errorf("%q opened it", wrong)
		}
	}
	ics, ok := h.financeCalendar(key)
	if !ok || !strings.Contains(string(ics), "SUMMARY:Mortgage\r\n") || strings.Contains(string(ics), "$") {
		t.Fatalf("the feed: %v\n%s", ok, ics)
	}
	plan.CalendarAmounts, plan.Rev = true, keyed.Rev
	if _, err := finance.Save(finance.Path(root), plan); err != nil {
		t.Fatal(err)
	}
	// iCalendar escapes the comma; a calendar app shows $1,845.00.
	if ics, _ := h.financeCalendar(key); !strings.Contains(string(ics), "SUMMARY:Mortgage $1\\,845.00\r\n") {
		t.Errorf("with amounts:\n%s", ics)
	}
}

// With Hide amounts on, what goes to the phones' alerts (today's
// reminders, the weekly summary's Finances lines) carries no amount: a
// lock screen shows them, and ntfy keeps them. Finances' own promise is
// every amount hidden, on the phones too.
func TestHiddenAmountsStayHiddenInAlerts(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	out := &bytes.Buffer{}
	h, err := newCmd(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	oct31 := time.Date(2026, 10, 31, 3, 30, 0, 0, time.Local)
	plan := finance.Plan{Updated: "2026-10-30", HideAmounts: true,
		Accounts: []finance.Account{{Name: "Checking", Kind: finance.Checking, Balance: 5000}},
		People:   []finance.Earner{{Name: "Alex", Net: 2000, Schedule: finance.Schedule{Every: finance.Biweekly, Start: "2026-11-06"}}},
		Payments: []finance.Payment{{Name: "Mortgage", Amount: 1845, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-01"}}}}
	if _, err := finance.Save(finance.Path(root), plan); err != nil {
		t.Fatal(err)
	}
	h.SendFinanceReminders(context.Background(), oct31)
	sent := out.String() + strings.Join(h.FinanceLines(oct31), "\n")
	if strings.Contains(sent, "1,845") || strings.Contains(sent, "5,0") || !strings.Contains(sent, "Mortgage $•••") {
		t.Fatalf("amounts went out with Hide amounts on:\n%s", sent)
	}
}
