package servecmd

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// moneyIn writes an amount as Finances' screen does (finance.MoneyIn).
var moneyIn = finance.MoneyIn

// financeView is Finances read forward for today, and its money writer;
// ok is false with no plan typed in yet.
func (h *Cmd) financeView(now time.Time) (finance.View, func(float64) string, bool) {
	path := finance.Path(h.Root)
	if _, err := os.Stat(path); err != nil {
		return finance.View{}, nil, false
	}
	p, err := finance.Load(path)
	if err != nil {
		h.UI.Warn("reading Finances: %v", err)
		return finance.View{}, nil, false
	}
	l := finance.LedgerOrNone(h.Root)
	return finance.ProjectWith(p, l, now, finance.Ahead), finance.AlertMoney(p), true
}

// SendFinanceReminders sends what Finances has to tell the household today
// (finance.Reminders), from the nightly job: to the weekly summary's
// topic, which the household's phones follow already, once a day.
func (h *Cmd) SendFinanceReminders(ctx context.Context, now time.Time) {
	h.memberReminders(ctx, now)
	if !core.SectionOn(h.EnvMap(), core.ShowFinancesKey) {
		return // a member's own above still go: they are theirs, not the household's
	}
	state := filepath.Join(h.LogsDir(), "finance-reminders.json")
	today := now.Format("2006-01-02")
	if sentOn(state) == today {
		return
	}
	v, money, ok := h.financeView(now)
	if !ok {
		return
	}
	for _, r := range finance.Reminders(v, now, money) {
		h.UI.Info("Finances: %s", r.Title)
		h.Alert(ctx, cli.DigestTopic, ReminderAlert(r))
	}
	h.NoteSent(state, "Finances' reminders", sentDay{today})
}

// sentDay is the last day reminders went out, as kept beside the logs.
type sentDay struct {
	Day string `json:"day"`
}

func sentOn(state string) string {
	var last sentDay
	if data, err := os.ReadFile(state); err == nil {
		_ = json.Unmarshal(data, &last)
	}
	return last.Day
}

// memberReminders sends each household member set up for it (homelab notify
// person) what their own Finances have to say, to the topic only they read.
// Straight to ntfy: this computer's screen, its record of alerts and this
// log are the household's, so none of them says more than that it went.
// Private Finances can't be read here, so theirs come from the phone.
func (h *Cmd) memberReminders(ctx context.Context, now time.Time) {
	env := h.EnvMap()
	// A day of its own: the household may have no Finances of its own to send.
	state := filepath.Join(h.LogsDir(), "finance-member-reminders.json")
	today := now.Format("2006-01-02")
	if env["NTFY_PUBLISH_TOKEN"] == "" || sentOn(state) == today {
		return
	}
	list, err := people.Load(people.Path(h.Root))
	if err != nil {
		h.UI.Warn("reading the household: %v", err)
		return
	}
	told := false
	for _, p := range list {
		if !p.Active() || !people.Valid(p.Username) || env[notify.PersonKey(p.Username)] == "" {
			continue
		}
		root := MemberRoot(h.Root, p.Username)
		if finance.HasSealed(root) {
			continue
		}
		if _, err := os.Stat(finance.Path(root)); err != nil {
			continue // nothing typed in yet
		}
		plan, err := finance.Load(finance.Path(root))
		if err != nil {
			h.UI.Warn("%s's Finances could not be read for reminders", p.Name)
			continue
		}
		v := finance.ProjectWith(plan, finance.LedgerOrNone(root), now, finance.Ahead)
		sent := 0
		for _, r := range finance.Reminders(v, now, finance.AlertMoney(plan)) {
			m := notify.Hush(ReminderAlert(r), env[notify.QuietHoursKey], cli.AlertNow())
			if err := h.Ntfy().Publish(ctx, notify.PersonTopic(p.Username), m); err != nil {
				h.UI.Warn("could not send %s's reminder: %v", p.Name, err)
				break
			}
			sent++
		}
		if sent > 0 {
			h.UI.Info("Finances: %s reminded", p.Name)
			told = true
		}
	}
	if told {
		h.NoteSent(state, "the household members' reminders", sentDay{today})
	}
}

// FinanceLines are Finances' lines for the weekly summary; none with no
// plan. After the plan's, what the transactions say went out this week.
func (h *Cmd) FinanceLines(now time.Time) []string {
	if !core.SectionOn(h.EnvMap(), core.ShowFinancesKey) {
		return nil
	}
	v, money, ok := h.financeView(now)
	if !ok {
		return nil
	}
	lines := finance.WeekLines(v, now, money)
	if l, err := finance.LoadLedger(finance.LedgerPath(h.Root)); err == nil {
		if spent := finance.SpentLine(v.Plan, l, now, money); spent != "" {
			lines = append(lines, spent)
		}
	}
	return lines
}

// financeCalendar is Finances' calendar feed for a link's key: the plan's
// key, compared in constant time, or nothing; none set, no feed.
func (h *Cmd) financeCalendar(key string) ([]byte, bool) {
	p, err := finance.Load(finance.Path(h.Root))
	if err != nil || p.CalendarKey == "" || subtle.ConstantTimeCompare([]byte(key), []byte(p.CalendarKey)) != 1 {
		return nil, false
	}
	l := finance.LedgerOrNone(h.Root)
	now := time.Now()
	return finance.ICS(finance.ProjectWith(p, l, now, finance.Ahead), p.CalendarAmounts, now, moneyIn(p.Currency)), true
}

// ReminderAlert is a Finances reminder as an alert; the record of alerts
// keeps only its plain line, since its title and body can carry amounts.
func ReminderAlert(r finance.Reminder) notify.Message {
	return notify.Message{Kind: notify.KindFinances, Title: r.Title, Body: r.Body, Priority: 3, Tags: []string{"moneybag"}, Kept: "A Finances reminder"}
}
