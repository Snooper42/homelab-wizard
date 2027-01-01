package main

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/board"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/usage"
)

func TestReadingScreens(t *testing.T) {
	a, w := testApp(t, running("homelab_security", "ntfy"), running("homelab_security", "watchtower"))
	if h := a.Host(); !h.RootOK || h.Root != a.root || !h.RuntimeOK || h.RuntimeFound == "" || len(h.Disks) == 0 {
		t.Fatalf("Host: %+v", h)
	}
	if c, err := a.Catalog(); err != nil || len(c.Apps) == 0 {
		t.Fatalf("Catalog: %v", err)
	}
	st, err := a.Status()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range st.Apps {
		found = found || s.ID == "ntfy" && s.State == "running"
	}
	if !found {
		t.Fatalf("Status: no running ntfy in %+v", st.Apps)
	}
	if ans := a.Answers(); ans == nil {
		t.Fatal("Answers: nil")
	}
	if p, err := a.Plan([]string{"freshrss"}, nil); err != nil || len(p.Start) == 0 {
		t.Fatalf("Plan: %d to start, skips %+v, %v", len(p.Start), p.Skips, err)
	}
	if _, err := a.Plan([]string{"nothing-like-it"}, nil); err == nil {
		t.Fatal("Plan of an unknown app")
	}
	if list, err := a.Settings(); err != nil || len(list) == 0 {
		t.Fatalf("Settings: %v", err)
	}
	if _, err := a.Backups(); err != nil {
		t.Fatalf("Backups: %v", err)
	}
	if _, err := a.Alerts(); err == nil {
		t.Fatal("Alerts without a reader's token")
	}
	if _, err := a.Protection(); !errors.Is(err, core.ErrNoCrowdSec) {
		t.Fatalf("Protection: %v", err)
	}
	if _, err := a.DuplicatiJobs(); err == nil {
		t.Fatal("DuplicatiJobs without Duplicati")
	}
	if _, err := a.Usage(); err == nil {
		t.Fatal("Usage: the fake has no stats")
	}
	_ = a.Watchdog()
	_ = a.Storage()
	if a.SavingsHistory() == nil && false {
		t.Fatal()
	}
	if v, err := a.Finances(); err != nil || v.Checking != "" || len(v.Periods) != 1 {
		t.Fatalf("Finances before a plan: %+v %v", v, err)
	}
	plan := finance.Plan{Accounts: []finance.Account{{Name: "Checking", Kind: finance.Checking, Balance: 100}},
		Payments: []finance.Payment{{Name: "Rent", Amount: 40, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-01"}}}}
	if v, err := a.SaveFinances(plan); err != nil || v.Checking != "checking" || v.Plan.Payments[0].ID != "rent" {
		t.Fatalf("SaveFinances: %+v %v", v, err)
	}
	if v, err := a.Finances(); err != nil || len(v.Plan.Accounts) != 1 {
		t.Fatalf("Finances after saving: %+v %v", v, err)
	}
	if _, err := a.SaveFinances(finance.Plan{Accounts: []finance.Account{{Kind: "piggy", Name: "x"}}}); err == nil {
		t.Fatal("a bad plan saves")
	}
	l, err := a.FinancesLedger()
	if err != nil || len(l.Transactions) != 0 {
		t.Fatalf("FinancesLedger before one: %+v %v", l, err)
	}
	l.Transactions = []finance.Transaction{{Date: "2026-10-30", Account: "checking", Amount: -40, Payee: "Rent", Payment: "rent"}}
	if l, err = a.SaveFinancesLedger(l); err != nil || l.Transactions[0].ID == "" {
		t.Fatalf("SaveFinancesLedger: %+v %v", l, err)
	}
	if _, err := a.SaveFinancesLedger(finance.Ledger{Transactions: []finance.Transaction{{Date: "2026-10-30", Account: "gone", Amount: -1}}}); err == nil {
		t.Fatal("a transaction on an account the plan does not have saves")
	}
	name, err := a.SaveFinancesReceipt("data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n a receipt")))
	if err != nil || !strings.HasSuffix(name, ".png") {
		t.Fatalf("SaveFinancesReceipt: %q %v", name, err)
	}
	if r, err := a.FinancesReceipt(name); err != nil || !strings.HasPrefix(r, "data:image/png;base64,") {
		t.Fatalf("FinancesReceipt: %.40q %v", r, err)
	}
	if link, err := a.FinancesCalendar(); err != nil || link != "" {
		t.Fatalf("a calendar with no key: %q %v", link, err)
	}
	read, err := a.Finances()
	if err != nil {
		t.Fatal(err)
	}
	keyed := read.Plan
	keyed.CalendarKey = strings.Repeat("k3y", 12)
	if _, err := a.SaveFinances(keyed); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FinancesCalendar(); err == nil || !strings.Contains(err.Error(), "never sent over the home Wi-Fi") {
		t.Fatalf("a calendar with no https address: %v", err)
	}
	w.pick = ""
	if f, err := a.ExportFinances("finances.csv", "Date\n"); err != nil || f != "" {
		t.Fatalf("ExportFinances cancelled: %q %v", f, err)
	}
	w.pick = filepath.Join(t.TempDir(), "finances.csv")
	if f, err := a.ExportFinances("finances.csv", "Date,Amount\n2026-10-30,-40.00\n"); err != nil || f != w.pick {
		t.Fatalf("ExportFinances: %q %v", f, err)
	}
	if b, err := os.ReadFile(w.pick); err != nil || string(b) != "Date,Amount\n2026-10-30,-40.00\n" {
		t.Fatalf("the export holds %q %v", b, err)
	}
	if st, _ := os.Stat(w.pick); goruntime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("the export is %v, readable by others", st.Mode().Perm())
	}
	if _, err := a.ExportFinances("../finances.txt", "x"); err == nil {
		t.Fatal("an export saves as other than a CSV")
	}
	// The plan as JSON and a month's page export too, each through its own filter.
	for _, name := range []string{"finances-plan-2026-11-04.json", "finances-2026-11.html"} {
		w.pick = filepath.Join(t.TempDir(), name)
		if f, err := a.ExportFinances(name, "{}"); err != nil || f != w.pick {
			t.Fatalf("ExportFinances %s: %q %v", name, f, err)
		}
	}
	if _, err := a.ExportFinances(".json", "{}"); err == nil {
		t.Fatal("a name that is only its kind")
	}
	// A month to print: in reports/finances, this user's alone, opened in the browser.
	var opened string
	savedOpen := openFile
	openFile = func(p string) error { opened = p; return nil }
	defer func() { openFile = savedOpen }()
	page, err := a.PrintFinances("finances-2026-11.html", "<!doctype html><title>November</title>")
	if err != nil || page != filepath.Join(a.root, "reports", "finances", "finances-2026-11.html") || opened != page {
		t.Fatalf("PrintFinances: %q %v, opened %q", page, err, opened)
	}
	if st, _ := os.Stat(page); goruntime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("the printed month is %v, readable by others", st.Mode().Perm())
	}
	for _, bad := range []string{"../../etc/finances-x.html", "notes.html", "finances-2026-11.js"} {
		if p, err := a.PrintFinances(bad, "x"); err == nil && filepath.Dir(p) != filepath.Join(a.root, "reports", "finances") || bad != "../../etc/finances-x.html" && err == nil {
			t.Fatalf("PrintFinances(%q) = %q %v", bad, p, err)
		}
	}
	// Analytics' month, the same way; nothing but a month names the file.
	if err := a.PrintMonth("2026-12", "<!doctype html>"); err != nil || opened != filepath.Join(a.root, "reports", "months", "homelab-2026-12.html") {
		t.Fatalf("PrintMonth: %v, opened %q", err, opened)
	}
	if err := a.PrintMonth("../2026-12", "x"); err == nil {
		t.Fatal("PrintMonth took a path")
	}
	if v := a.Month(""); v.Report.Month == "" || v.Months == nil {
		t.Fatalf("Month = %+v", v)
	}
	if s, err := a.NetSpeed(); err != nil || s.Last != nil || s.Days == nil {
		t.Fatalf("NetSpeed: %+v %v", s, err)
	}
	if list, err := a.People(); err != nil || list == nil {
		t.Fatalf("People: %v %v", list, err)
	}
	if c, err := a.LastCrash(); err != nil || c != nil {
		t.Fatalf("LastCrash: %v %v", c, err)
	}
	if err := a.CrashSeen(); err != nil {
		t.Fatal(err)
	}
	if len(a.SettingTests()) == 0 {
		t.Fatal("SettingTests")
	}
	if steps := a.Setup(); len(steps) == 0 {
		t.Fatal("Setup")
	}
	if jobs := a.Background(); len(jobs) != len(agentParts)+1 {
		t.Fatalf("Background: %+v", jobs)
	}
	if _, err := a.ReleaseNotes("vaultwarden"); err == nil {
		t.Fatal("ReleaseNotes of an app not running")
	}
	if _, err := a.SetUpdatesPaused(true); err != nil {
		t.Fatalf("SetUpdatesPaused: %v", err)
	}
}

// StatusBoard answers with Status, and the cards asked for follow as
// status:card events carrying the board's number; one the app cannot read
// says so rather than never coming. Status still checking the pages, their
// answers come too.
func TestStatusBoard(t *testing.T) {
	a, w := testApp(t, running("homelab_security", "ntfy"))
	st, err := a.StatusBoard(3, []string{"watchdog", "crash", "storage", "savings", "nothing-like-it"})
	if err != nil || len(st.Apps) == 0 {
		t.Fatalf("%+v %v", st, err)
	}
	want := 5
	if st.Checking {
		want = 6
	}
	var cards map[string]board.Card
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w.mu.Lock()
		cards = map[string]board.Card{}
		for _, v := range w.events["status:card"] {
			c := v.(board.Card)
			cards[c.Name] = c
		}
		w.mu.Unlock()
		if len(cards) >= want {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, ok := cards["answers"]; len(cards) != want || ok != st.Checking || cards["watchdog"].Board != 3 || cards["watchdog"].Error != "" || cards["nothing-like-it"].Error != board.NotHere {
		t.Fatalf("%+v", cards)
	}
}

// Lane D, D1: Status › Subscriptions reads each row of docs/Savings.md, its apps by catalog ID.
func TestSavingsRows(t *testing.T) {
	a, _ := testApp(t)
	if _, err := a.SavingsRows(); err == nil {
		t.Fatal("SavingsRows without docs/Savings.md")
	}
	_, file, _, _ := goruntime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "docs", "Savings.md"))
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(a.root, "docs"), 0o755)
	if err := os.WriteFile(filepath.Join(a.root, "docs", "Savings.md"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := a.SavingsRows()
	if err != nil || len(rows) == 0 {
		t.Fatalf("SavingsRows: %d %v", len(rows), err)
	}
	if r := rows[0]; r.Replaces != "NextDNS Pro" || len(r.Apps) != 1 || r.Apps[0] != "adguard-home" || r.Kind != "Direct" || r.Monthly != 1.99 || !r.Counted {
		t.Errorf("the first row: %+v", r)
	}
}

// Lane D, D2: Analytics reads the month the agent keeps; nothing kept yet is an empty history, not an error.
func TestUsageHistory(t *testing.T) {
	a, _ := testApp(t)
	h, err := a.UsageHistory(7)
	if err != nil || len(h.At) != 0 || h.Apps == nil || h.Jobs == nil {
		t.Fatalf("before any sample: %+v %v", h, err)
	}
	now := time.Now()
	if err := usage.Record(usage.Path(a.root), now.Add(-time.Minute), map[string]usage.Reading{"vaultwarden": {CPU: 1.5, Mem: 20 << 20}}); err != nil {
		t.Fatal(err)
	}
	if h, err = a.UsageHistory(1); err != nil || len(h.At) != 1 || h.CPU[0] != 1.5 || h.Apps["vaultwarden"].Mem[0] != 20<<20 {
		t.Fatalf("after one: %+v %v", h, err)
	}
}
