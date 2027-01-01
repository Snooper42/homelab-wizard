package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/appicon"
	"github.com/Snooper42/homelab-wizard/internal/board"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/servicelogo"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	usagehistory "github.com/Snooper42/homelab-wizard/internal/usage"
)

// phoneReads are the phone methods for what every paired phone may read: Home, the logs, the history.
func (h *Cmd) phoneReads() map[string]companion.Method {
	root, read, member, run := h.Root, phoneRead, phoneMember, h.phoneRun
	return map[string]companion.Method{
		"Host": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			p := host.Current()
			_, _, err := core.Containers(ctx)
			return PhoneHost{OS: p.Name, Machine: p.Machine, Runtime: p.Runtime, Scheduler: p.Scheduler, Supported: p.Supported, RootOK: true, RuntimeOK: err == nil, Version: cli.Version}, nil
		}),
		// Settings › Storage's disks, on the owner's devices: what is free on each and what takes it.
		"Disks": {Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			home, _ := os.UserHomeDir()
			return diskspace.Disks(root, home, core.Env(root), nil), nil, nil
		}},
		// The page theirs opens on, for a member who picked one.
		"Screen": member(read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			p, isMember, err := h.member(ctx)
			if err != nil || !isMember {
				return "status", err
			}
			return startScreen(people.LoadHome(root, p.Username).Start), nil
		})),
		// Which sections the homelab uses (Settings › General). A member's
		// own Finances are theirs, whatever the household uses.
		"Sections": member(read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			s := core.SectionsOf(root)
			_, isMember, err := h.member(ctx)
			if isMember {
				s = core.Sections{Library: true, Finances: true}
			}
			return s, err
		})),
		// The agent's last reading, drawn at once while Status reads a fresh one.
		"LastStatus": member(read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			if r, ok := core.LastStatus(ctx, root); ok {
				st, err := h.ForCaller(ctx, r.Status)
				r.Status = st
				return &r, err
			}
			return nil, nil
		})),
		"Catalog": member(read(func(context.Context, []json.RawMessage) (any, error) {
			c, err := core.Catalog(root)
			if err != nil {
				return nil, err
			}
			return api.CatalogOf(c), nil
		})),
		// A household member's phone gets only the apps they use (member.go).
		"Status": member(read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			st, err := core.Status(ctx, root)
			if err != nil {
				return st, err
			}
			return h.ForCaller(ctx, st)
		})),
		// Status with the cards beside it in one request, each sent as it
		// is read; the cards the phone does not show say so.
		"StatusBoard": {Member: true, Stream: func(ctx context.Context, args []json.RawMessage, result func(any, error), event func(string, any)) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			var n int
			var want []string
			if len(args) == 2 {
				_ = json.Unmarshal(args[0], &n)
				_ = json.Unmarshal(args[1], &want)
			}
			st, err := core.Status(ctx, root)
			if err == nil {
				st, err = h.ForCaller(ctx, st)
			}
			result(st, err)
			if err != nil {
				return
			}
			// A member's phone: their apps, and none of the homelab's cards.
			if _, isMember, _ := h.member(ctx); isMember {
				for _, name := range want {
					event("status:card", board.Card{Board: n, Name: name, Error: board.NotHere})
				}
				return
			}
			// The phone's cards, from the agent when it serves them; the
			// others say they are not read here.
			all, phone := core.Cards(root), board.Readers{}
			// usage and storage: each app's memory, processor and folder.
			// downloads: the Downloads card in the computer's words (arr item 6).
			// machine: the room on the homelab folder's disk and the power, for Status' This Mac card.
			for _, name := range []string{"watchdog", "savings", "protection", "alerts", "usage", "storage", "downloads", "machine"} {
				phone[name] = all[name]
			}
			send := func(c board.Card) {
				// Read here or by the agent, the storage card goes without the household's names and addresses.
				if c.Name == "storage" && c.Error == "" {
					c.Data = PhoneStorage(c.Data)
				}
				// On a wall screen, the Downloads card goes without what's being downloaded.
				if c.Name == "downloads" && c.Error == "" && kiosk(ctx) {
					c.Data = phoneDownloads(c.Data)
				}
				event("status:card", c)
			}
			var shown []string
			for _, name := range want {
				if _, ok := phone[name]; ok {
					shown = append(shown, name)
				} else {
					send(board.Card{Board: n, Name: name, Error: board.NotHere})
				}
			}
			core.ReadCards(ctx, root, n, shown, phone, send)
		}},
		// Status's Downloads card on its own (arr item 6): its lines in the
		// computer's words and the drive's warning. The owner's phones and a
		// wall screen, which gets it without what's being downloaded.
		"Downloads": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			c, err := core.Downloads(ctx, root)
			if kiosk(ctx) {
				c = c.WithoutNames()
			}
			return c, err
		}),
		// What Fix it would do (homelab fix --json), for its sheet's rows on a phone that may run it: it only reads.
		"FixPlan": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			lines, err := h.runSelfFor(ctx, 2*time.Minute, "--json", "fix")
			for _, line := range lines {
				var l struct {
					Type string      `json:"type"`
					Data api.FixPlan `json:"data"`
				}
				if json.Unmarshal([]byte(line), &l) == nil && l.Type == "fix" {
					if l.Data.Items == nil {
						l.Data.Items = []api.FixItem{}
					}
					return l.Data, nil
				}
			}
			if err == nil {
				err = errors.New("Fix it said nothing")
			}
			return nil, err
		}),
		// What Update apps would update (homelab update --all --json), for its sheet's rows on a phone that may run it:
		// it only reads.
		"UpdatePlan": read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return h.readUpdates(ctx, "--all") }),
		// The same for one app, from its page.
		"AppUpdatePlan": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			if err := h.containerApp(id); err != nil {
				return nil, err
			}
			return h.readUpdates(ctx, id, "--check")
		}),
		// Which apps running outside the homelab can move in (homelab adopt --all --json): it only reads.
		"MoveInPlan": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			lines, err := h.runSelfFor(ctx, time.Minute, "--json", "adopt", "--all")
			for _, line := range lines {
				var l struct {
					Type string         `json:"type"`
					Data api.MoveInPlan `json:"data"`
				}
				if json.Unmarshal([]byte(line), &l) == nil && l.Type == "movein-plan" {
					if l.Data.Apps == nil {
						l.Data.Apps = []api.MoveInApp{}
					}
					return l.Data, nil
				}
			}
			if err == nil {
				err = errors.New("homelab adopt said nothing about which apps can move in")
			}
			return nil, err
		}),
		// Which old containers Remove old containers would remove (homelab cleanup --json), for its sheet's rows: it
		// only reads. Volumes are never in it (deleting data stays on the computer).
		"CleanupPlan": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			lines, err := h.runSelfFor(ctx, time.Minute, "--json", "cleanup")
			for _, line := range lines {
				var l struct {
					Type string          `json:"type"`
					Data api.CleanupPlan `json:"data"`
				}
				if json.Unmarshal([]byte(line), &l) == nil && l.Type == "cleanup-plan" {
					if l.Data.Containers == nil {
						l.Data.Containers = []api.CleanupContainer{}
					}
					return l.Data, nil
				}
			}
			if err == nil {
				err = errors.New("Remove old containers said nothing")
			}
			return nil, err
		}),
		"Backups":       read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.Backups(ctx, root) }),
		"DuplicatiJobs": read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.DuplicatiJobs(ctx, root) }),
		"Alerts":        read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.RecentAlerts(ctx, root) }),
		// Every alert the computer kept (internal/history), with when each cleared and who snoozed it, every
		// line through PhoneLog's redaction; a wall screen, which anyone walking past can read, isn't shown
		// which phone snoozed one.
		"AlertLog": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			list, err := history.AlertsIn(root, 0)
			kiosk := false
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				kiosk = true
			}
			for i := range list {
				list[i].Title, list[i].Body, list[i].SnoozedBy = h.PhoneLog(list[i].Title), h.PhoneLog(list[i].Body), h.PhoneLog(list[i].SnoozedBy)
				if kiosk {
					list[i].SnoozedBy = ""
				}
			}
			return list, err
		}),
		// Each app's processor and memory now, as the usage card gives it, for Analytics and Status' lines on the web
		// page every 10 seconds (the owner, Nov 26: Analytics "breaks on the web page" without it). The owner's phones
		// and wall screens, as the card; not a household member's, which gets none of the homelab's cards.
		"Usage":      read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.Usage(ctx) }),
		"Protection": read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.Protection(ctx, root) }),
		"Watchdog": read(func(context.Context, []json.RawMessage) (any, error) {
			return health.LoadState(health.StatePath(root)).Summary(), nil
		}),
		// Home's Check now from the web page (the owner, Dec 3: on the iPad too): the watchdog's checks at once, as the
		// computer's own App.CheckNow, and Home's summary back. Only a device that may make changes; it restarts nothing
		// and alerts nothing new, but it runs on the computer.
		"CheckNow": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			start := time.Now().Add(-time.Second) // the state keeps times to the second's fraction
			lines, err := h.runSelfFor(ctx, 5*time.Minute, "watchdog", "--now", "--quiet")
			if s := health.LoadState(health.StatePath(root)); !s.Checked.Before(start) || !s.LastRun.Before(start) {
				return s.Summary(), nil, nil // a failing check exits 1 too: the summary says which
			}
			if ctx.Err() != nil {
				return nil, lines, errors.New("the checks took too long: try again")
			}
			said := "the checks did not run"
			if err != nil && len(lines) > 0 {
				said = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(lines[len(lines)-1]), "!✗×"))
			}
			return nil, lines, errors.New(said)
		}},
		// An app's icon for its page, as the app on this machine kept it; a
		// phone never makes it ask the app.
		"AppIcon": member(read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			if p, isMember, err := h.member(ctx); err != nil || (isMember && !p.Uses(id)) {
				return nil, err
			}
			return appicon.Kept(root, id), nil
		})),
		"SavingsHistory": read(func(context.Context, []json.RawMessage) (any, error) {
			return savings.LoadHistory(savings.HistoryPath(root)), nil
		}),
		// Status › Subscriptions on a phone: each subscription the apps replace, at its price (docs/Savings.md), as
		// the computer's SavingsRows. Public prices, nothing of the household's; not a member's phone.
		"SavingsRows": read(func(context.Context, []json.RawMessage) (any, error) {
			c, err := core.Catalog(root)
			if err != nil {
				return nil, err
			}
			return savings.Offers(c)
		}),
		// Home › Subscriptions › Free software: the paid programs a free one on this computer stands in for. Ticking
		// one only changes what Saved counts.
		"FreeSoftware": read(func(context.Context, []json.RawMessage) (any, error) { return savings.LoadFree(root) }),
		"SetFreeSoftware": {Private: true, Change: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			var replaces string
			var used bool
			if len(args) < 2 || json.Unmarshal(args[0], &replaces) != nil || json.Unmarshal(args[1], &used) != nil {
				return nil, nil, errors.New("choose a program first")
			}
			return nil, nil, savings.SetFree(root, replaces, used)
		}},
		// Home › Your own apps: whether the watchdog checks a container that isn't the homelab's. It only looks at one.
		"WatchContainer": {Private: true, Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var name string
			var on bool
			if len(args) < 2 || json.Unmarshal(args[0], &name) != nil || json.Unmarshal(args[1], &on) != nil || name == "" {
				return nil, nil, errors.New("choose a container first")
			}
			return nil, nil, core.Watch(ctx, root, name, on)
		}},
		// Home › Your own apps › Addresses: one of your own to watch, or to let go of (no address).
		"WatchAddress": {Private: true, Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var name, address string
			if len(args) < 2 || json.Unmarshal(args[0], &name) != nil || json.Unmarshal(args[1], &address) != nil || name == "" {
				return nil, nil, errors.New("give it a name")
			}
			return nil, nil, core.WatchAddress(ctx, root, name, address)
		}},
		// What Uptime Kuma watches that Addresses could: names and addresses, never a sign-in. Only for one who may add them.
		"UptimeKuma": {Private: true, Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			v, err := core.UptimeKuma(ctx, root)
			return v, nil, err
		}},
		// Homepage's bookmarks that could be links: names and addresses. Only for one who may add them.
		"HomepageLinks": {Private: true, Change: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			v, err := core.HomepageLinks(root)
			return v, nil, err
		}},
		"WatchAddresses": {Private: true, Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var list []outside.Address
			if len(args) < 1 || json.Unmarshal(args[0], &list) != nil {
				return nil, nil, errors.New("choose one first")
			}
			return nil, nil, core.WatchAddresses(ctx, root, list)
		}},
		// Home › Subscriptions' logos on a phone, as the computer's SubscriptionLogos: images of public services, kept
		// here. A round with Logo.dev runs on this computer, with its key, which never leaves it.
		"SubscriptionLogos": read(func(context.Context, []json.RawMessage) (any, error) {
			return servicelogo.Get(root, h.EnvMap()["LOGO_DEV_TOKEN"]), nil
		}),
		// Status › Analytics on a phone: the apps' processor and memory over the last days (1 to 31, usage.Read
		// keeps it in range), as the computer's UsageHistory, for Day, Week and Month. Not a member's phone.
		"UsageHistory": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			days := 1
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &days)
			}
			return usagehistory.Read(usagehistory.Path(root), time.Now(), days)
		}),
		// What was done (internal/history), to look at: [app, search, before],
		// each optional. The owner's phones only (a member's isn't one of
		// them), every line through PhoneLog's redaction.
		"History": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			// It names the household's phones and what each did: not for a
			// wall screen, which anyone walking past can read.
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, errors.New("a wall screen does not show what was done: use a phone, or Homelab Wizard on the computer")
			}
			var f history.Filter
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &f.App)
			}
			if len(args) > 1 {
				_ = json.Unmarshal(args[1], &f.Search)
			}
			if len(args) > 2 {
				_ = json.Unmarshal(args[2], &f.Before)
			}
			entries, err := history.List(root, f)
			for i := range entries {
				entries[i].Text = h.PhoneLog(entries[i].Text)
				entries[i].Who = h.PhoneLog(entries[i].Who)
			}
			return entries, err
		}),
		// Home's second column: what runs, and what was done in the last day. As History, not for a wall screen, and
		// through the same redaction.
		"Lately": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, errors.New("a wall screen does not show what was done: use a phone, or Homelab Wizard on the computer")
			}
			l, err := library.ReadLately(root, time.Now())
			for i := range l.Done {
				l.Done[i].Text, l.Done[i].More = h.PhoneLog(l.Done[i].Text), h.PhoneLog(l.Done[i].More)
			}
			return l, err
		}),
		"Logs": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, fmt.Errorf("%s was paired as a wall screen: read an app's log from a phone", d.Name)
			}
			var id string
			lines := 200
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			if len(args) > 1 {
				_ = json.Unmarshal(args[1], &lines)
			}
			if err := h.containerApp(id); err != nil {
				return nil, err
			}
			if lines <= 0 || lines > 5000 {
				lines = 200
			}
			out, err := h.runSelf(ctx, "logs", id, "--tail", strconv.Itoa(lines))
			return logwatch.Tidy(h.PhoneLog(strings.Join(out, "\n"))), err
		}),
		// What went wrong in an app's log over the last day, and the text to copy for help: secrets, addresses and whose
		// homelab it is are out of both already (homelab problems). As Logs, not a member's phone.
		"LogProblems": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, fmt.Errorf("%s was paired as a wall screen: read an app's log from a phone", d.Name)
			}
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			if err := h.containerApp(id); err != nil {
				return nil, err
			}
			out, err := h.runSelf(ctx, "--json", "problems", id)
			if err != nil {
				return nil, err
			}
			return core.LogReport(out)
		}),
		// What an app's last lines of log say, in plain words, from the Ollama the computer uses (Explain these
		// logs, as on the computer, app.go's ExplainLogs): the log goes through PhoneLog's redaction (every .env
		// secret, then anything shaped like a password or token) and stays on the homelab. Not on a wall screen,
		// which anyone walking past could set the model working with, nor a household member's phone (as Logs).
		// When Homelab Wizard itself last stopped unexpectedly (the crash note
		// on Status): who and when, nothing from the log. Not a member's phone
		// (the homelab's, not their apps'), and nothing to a wall screen,
		// where Share the Report isn't offered. Nil when there's none, or the
		// computer's Status was told to leave it.
		"LastCrash": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, nil
			}
			c := core.LastCrash(root)
			if c == nil {
				return nil, nil
			}
			return phoneCrash{Who: c.Who, When: c.When}, nil
		}),
		// The paired phones, for Settings › Phones on the owner's phone (the owner's yes, Nov 19):
		// only a phone that can make changes (Change), never a household member's (not Member) or a
		// wall screen (it can't make changes), over an encrypted connection only (Private: phone names).
		"Phones": {Change: true, Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			d, _ := companion.Caller(ctx)
			return phonePhones(companion.NewStore(companion.StorePath(root)), d.ID, time.Now()), nil, nil
		}},
		// A phone given less from Settings › Phones: looks only from now, less of Finances, or
		// removed. Never more: pairing a phone or giving one more stays on the computer, as a phone
		// can't give itself more. Not the phone asking: its own This Device unpairs it.
		"LowerPhone": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id, what string
			if len(args) < 2 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], &what) != nil {
				return nil, nil, errors.New("which phone, and what to take away")
			}
			d, _ := companion.Caller(ctx)
			store := companion.NewStore(companion.StorePath(root))
			err := lowerPhone(store, d.ID, id, what)
			return phonePhones(store, d.ID, time.Now()), nil, err
		}},
		// Setup's checklist on the owner's phone (the owner's yes, Nov 19): each step's title, why and
		// state, and which the phone may do. Not a member's phone (the homelab's), nothing to a wall
		// screen, over an encrypted connection only (a step can name this machine).
		"Setup": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, nil, nil
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return PhoneSetup(core.Setup(ctx, root)), nil, nil
		}},
		// Do one of the steps a phone may (phoneSetupRuns) with its own commands, as the computer's
		// Setup does it; the phone sends only which step. Each command waits its turn (run).
		"RunSetupStep": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			var step *setup.Step
			for _, s := range core.Setup(ctx, root) {
				if s.ID == id {
					step = &s
					break
				}
			}
			if step == nil || !phoneSetupRuns[id] || step.State != "todo" || len(step.Run) == 0 {
				return nil, nil, fmt.Errorf("%s is not a step the phone can do: use Setup on the computer", id)
			}
			var log []string
			for _, cmd := range step.Run {
				lines, err := run(ctx, cmd...)
				log = append(log, lines...)
				if err != nil {
					return PhoneSetup(core.Setup(ctx, root)), log, err
				}
			}
			return PhoneSetup(core.Setup(ctx, root)), log, nil
		}},
		// Who uses an app (its page's card): the household members who sign in
		// to it, by name only. Private: the owner's phones, over https, never a
		// wall screen; not a member's phone.
		"AppPeople": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			if len(args) == 0 || json.Unmarshal(args[0], &id) != nil || id == "" {
				return nil, nil, errors.New("AppPeople takes an app")
			}
			p, err := h.appPeople(id)
			if err != nil {
				return nil, nil, err
			}
			return p, nil, nil
		}},
		// What updating an app brings, before a phone updates it (AppAction "update"): its
		// project's releases newer than the version it runs, as the computer's Update shows
		// them first (core.ReleaseNotes). Not on a wall screen, not a member's phone, and only
		// for an app the homelab runs in a container; each is refused before anything is read.
		"ReleaseNotes": {Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, nil, fmt.Errorf("%s was paired as a wall screen: read what an update brings from a phone", d.Name)
			}
			if err := h.containerApp(id); err != nil {
				return nil, nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			p, err := core.ReleaseNotes(ctx, root, id)
			return p, nil, err
		}},
		"ExplainLogs": {Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			if d, ok := companion.Caller(ctx); ok && d.Kiosk {
				return nil, nil, fmt.Errorf("%s was paired as a wall screen: explain an app's log from a phone", d.Name)
			}
			if err := h.containerApp(id); err != nil {
				return nil, nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			model, err := explain.Model(ctx, h.EnvMap()["OLLAMA_MODEL"])
			if err != nil {
				return nil, nil, err
			}
			out, err := h.runSelf(ctx, "logs", id, "--tail", "200")
			if err != nil {
				return nil, nil, err
			}
			name := id
			if a, ok := h.Catalog.Get(id); ok {
				name = a.Name()
			}
			text, err := explain.Explain(ctx, model, name, h.PhoneLog(strings.Join(out, "\n")))
			return map[string]string{"text": text, "model": model}, nil, err
		}},
		// A diagnostics report with every secret removed, for the phone to
		// share with a helper (as Make a diagnostics report on the Mac).
		// Private, as Settings are: it lists every setting that is no secret.
		"Report": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			v, err := h.phoneReport(ctx)
			return v, nil, err
		}},
		// The same for the web page, with a word every few seconds: it takes a minute or more, and a browser (Safari
		// above all) or the proxy in front gives up on an answer that says nothing that long.
		"ReportLive": {Private: true, Stream: func(ctx context.Context, _ []json.RawMessage, result func(any, error), event func(string, any)) {
			stillAt(ctx, reportEvery, func(n int) { event("report:still", n) }, func() { result(h.phoneReport(ctx)) })
		}},
	}
}

// reportEvery is how often ReportLive says it's still at it.
const reportEvery = 5 * time.Second

// reportWait is how long a phone's report may take: a minute more than homelab report gives itself.
const reportWait = 5 * time.Minute

// phoneReport is homelab report, as a phone or the web page shares it.
func (h *Cmd) phoneReport(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, reportWait)
	defer cancel()
	lines, err := h.runSelfFor(ctx, reportWait, "report", "--stdout")
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, errors.New("the report took too long: try again in a few minutes")
	}
	if err != nil {
		return nil, fmt.Errorf("making the report: %w", err)
	}
	return map[string]string{"text": strings.Join(lines, "\n") + "\n", "helper": strings.TrimSpace(h.EnvMap()["HELPER_EMAIL"])}, nil
}

// stillAt runs work, calling still with how many times it has every so often, until work ends or ctx does. It has
// stopped calling by the time it returns.
func stillAt(ctx context.Context, every time.Duration, still func(n int), work func()) {
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		t := time.NewTicker(every)
		defer t.Stop()
		for n := 1; ; n++ {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				still(n)
			}
		}
	}()
	work()
	close(done)
	<-stopped
}

// readUpdates is homelab update's plan, as the page reads it.
func (h *Cmd) readUpdates(ctx context.Context, args ...string) (api.UpdatePlan, error) {
	lines, err := h.runSelfFor(ctx, 2*time.Minute, append([]string{"--json", "update"}, args...)...)
	for _, line := range lines {
		var l struct {
			Type string         `json:"type"`
			Data api.UpdatePlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "update-plan" {
			if l.Data.Apps == nil {
				l.Data.Apps = []api.UpdateApp{}
			}
			if l.Data.Held == nil {
				l.Data.Held = []api.HeldApp{}
			}
			return l.Data, nil
		}
	}
	if err == nil {
		err = errors.New("Update apps said nothing")
	}
	return api.UpdatePlan{}, err
}
