package appscmd

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/accounts"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/homepage"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/sso"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// signInFor is how long a new person's first sign-in link works.
const signInFor = 7 * 24 * time.Hour

// PersonCmd adds people to the household (a Pocket ID account, their
// Jellyfin and Navidrome accounts, a first sign-in link, and a welcome
// page with their apps), lists them, gives them a new password for the
// apps with one of their own, and removes them (sign-in off, data kept).
func (h *Cmd) PersonCmd(ctx context.Context, args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	fs := cli.NewFlags("person " + sub)
	email := fs.String("email", "", "")
	username := fs.String("username", "", "")
	admin := fs.Bool("admin", false, "")
	appList := fs.String("apps", "", "")
	all := fs.Bool("all", false, "")
	until := fs.String("until", "", "")
	deleteFinances := fs.Bool("delete-finances", false, "")
	apply := cli.ApplyFlag(fs)
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	r := &personRun{h: h, u: h.UI, pos: pos, path: people.Path(h.Root),
		email: *email, username: *username, appList: *appList,
		admin: *admin, deleteFinances: *deleteFinances, apply: *apply}
	if *until != "" {
		if r.until, err = guestUntil(*until, time.Now()); err != nil {
			return err
		}
	}
	if r.list, err = people.Load(r.path); err != nil {
		return err
	}
	switch sub {
	case "list":
		return r.listPeople()
	case "apps":
		return h.personApps(ctx, r.list, pos, *all)
	case "share":
		return h.Serve().PersonShare(r.list, pos)
	case "until":
		return r.setUntil()
	case "end":
		return r.end(ctx)
	case "add", "remove", "welcome", "password":
	default:
		return fmt.Errorf("usage: homelab person [list] | add \"<name>\" --email <address> [--apps <ids>] [--until 7d|<day>] | until <name> 7d|<day>|never | apps <name> [<ids>|--all] | share <name> [bills,subscriptions,budgets|none] | welcome <name> | password <name> | remove <name> [--delete-finances]")
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: homelab person %s \"<name>\"", sub)
	}
	r.env = h.EnvMap()
	if r.api, r.issuer, err = h.pocketIDAPI(ctx, r.env); err != nil {
		return err
	}
	switch sub {
	case "add":
		return r.add(ctx)
	case "welcome":
		return r.welcome(ctx)
	case "password":
		return r.password(ctx)
	default:
		return r.remove(ctx)
	}
}

// personRun is one person command: its flags, the household, and (beyond
// list) .env and Pocket ID.
type personRun struct {
	h    *Cmd
	u    *ui.UI
	pos  []string
	path string
	list []people.Person

	email, username, appList     string
	admin, deleteFinances, apply bool
	until                        time.Time

	env    map[string]string
	api    *sso.PocketID
	issuer string
}

func (r *personRun) listPeople() error {
	private := servecmd.PrivateFinances(r.h.Root, r.list)
	if len(r.list) == 0 {
		r.u.Info("no one added yet: homelab person add \"Anna Smith\" --email anna@example.com")
		return nil
	}
	var rows [][]string
	for _, p := range r.list {
		state := "added " + p.Added.Local().Format("2 Jan 2006")
		if !p.Until.IsZero() {
			state += ", until " + p.Until.Local().Format("2 Jan 2006 15:04")
		}
		if p.Gone() {
			state = r.u.Dim("removed " + p.Removed.Local().Format("2 Jan 2006") + " (data kept)")
		}
		if at, ok := private[p.Username]; ok {
			state += ", keeps their Finances private (last saved " + at.Local().Format("2 Jan 2006") + ")"
		}
		rows = append(rows, []string{p.Name, p.Username, p.Email, state})
	}
	r.u.Table(nil, rows)
	return nil
}

// add makes a Pocket ID account, their app accounts and a welcome page.
func (r *personRun) add(ctx context.Context) error {
	name := r.pos[0]
	user := cmp.Or(r.username, people.Username(name))
	if user == "" {
		return fmt.Errorf("give a name, such as \"Anna Smith\"")
	}
	if !people.Valid(user) {
		return fmt.Errorf("%q is not a username: use small letters and digits, with . - or _ between them, such as anna or anna.smith", user)
	}
	was, known := people.Find(r.list, user)
	if known && !r.list[was].Gone() {
		return fmt.Errorf("%s is in the household already (homelab person welcome %s makes a new sign-in link)", user, user)
	}
	uses, err := r.h.householdIDs(cli.SplitList(r.appList))
	if err != nil {
		return err
	}
	r.u.Title("Add " + name)
	r.u.Info("a Pocket ID account %q%s, with a sign-in link that works for 7 days", user, map[bool]string{true: " (an administrator)", false: ""}[r.admin])
	if !r.until.IsZero() {
		r.u.Info("until %s: their sign-in, their phone and the accounts made for them end then by themselves", r.until.Format("Mon 2 Jan 15:04"))
	}
	r.u.Info("a welcome page with their apps: %s", r.h.Rel(people.WelcomePath(r.h.Root, user)))
	r.h.planAccounts(r.env, people.Person{Apps: uses}, "an account %q in %s, with one password for them, on the welcome page", user)
	if err := r.h.GoAhead(r.apply, "\nAdd them?"); err != nil {
		return err
	}
	first, last := people.Split(name)
	pu := sso.User{Username: user, FirstName: first, LastName: last, DisplayName: name, IsAdmin: r.admin}
	if r.email != "" {
		pu.Email = &r.email
	}
	if known {
		back, err := r.back(ctx, r.list[was], uses)
		if !errors.Is(err, sso.ErrNotFound) {
			if err != nil {
				return err
			}
			return r.h.welcome(ctx, r.api, r.issuer, *back, r.h.AppAccounts(ctx, r.env, *back, "back", accounts.NewPassword()))
		}
		// Deleted in Pocket ID since: added as anyone new.
		r.list = slices.Delete(r.list, was, was+1)
	}
	made, err := r.api.CreateUser(ctx, pu)
	if err != nil {
		return err
	}
	p := people.Person{Username: user, Name: name, Email: r.email, PocketID: made.ID, Added: time.Now(), Apps: uses, LockFinances: true, Until: r.until}
	r.list = append(r.list, p)
	if err := people.Save(r.path, r.list); err != nil {
		return err
	}
	r.h.Media().AfterChange(ctx)
	accts := r.h.AppAccounts(ctx, r.env, p, "add", accounts.NewPassword())
	p.Accounts = []string{}
	if err := r.made(&p, accts); err != nil {
		return err
	}
	return r.h.welcome(ctx, r.api, r.issuer, p, accts)
}

// back lets in again someone who was removed, or whose access ran out: the
// same Pocket ID account, so their photos and documents are theirs still.
func (r *personRun) back(ctx context.Context, p people.Person, uses []string) (*people.Person, error) {
	if err := r.api.SetDisabled(ctx, p.PocketID, false); err != nil {
		return nil, err
	}
	err := r.change(p.Username, func(q *people.Person) {
		q.Removed, q.Until, q.Apps = time.Time{}, r.until, uses
		q.Name, q.Email = r.pos[0], cmp.Or(r.email, q.Email)
		p = *q
	})
	r.h.Media().AfterChange(ctx)
	return &p, err
}

// made keeps which accounts the homelab made for p just now.
func (r *personRun) made(p *people.Person, accts []people.Account) error {
	for _, a := range accts {
		if a.Made != "" && !slices.Contains(p.Accounts, a.Made) {
			p.Accounts = append(p.Accounts, a.Made)
		}
	}
	return r.change(p.Username, func(q *people.Person) { q.Accounts = p.Accounts })
}

// change reads the household again, changes one person, and saves it, so
// what another command wrote meanwhile stays.
func (r *personRun) change(username string, with func(*people.Person)) error {
	list, err := people.Load(r.path)
	if err != nil {
		return err
	}
	i, ok := people.Find(list, username)
	if !ok {
		return fmt.Errorf("%s is not in the household (homelab person list)", username)
	}
	with(&list[i])
	r.list = list
	return people.Save(r.path, list)
}

// guestUntil reads when a guest's access ends: 7d or 2w from now, or a day
// (2027-01-09), to its end.
func guestUntil(s string, now time.Time) (time.Time, error) {
	if day, err := time.ParseInLocation(time.DateOnly, s, now.Location()); err == nil {
		end := day.AddDate(0, 0, 1)
		if !now.Before(end) {
			return time.Time{}, fmt.Errorf("%s has passed", s)
		}
		return end, nil
	}
	d, err := servecmd.ParseFor(s)
	if err != nil {
		return time.Time{}, fmt.Errorf("until when? 12h, 7d, 2w, or a day such as %s", now.AddDate(0, 0, 7).Format(time.DateOnly))
	}
	return now.Add(d).Truncate(time.Second), nil
}

// setUntil changes when a guest's access ends, or that it doesn't. Once it
// has run out it is too late: what was turned off stays off.
func (r *personRun) setUntil() error {
	if len(r.pos) != 2 {
		return fmt.Errorf("usage: homelab person until <name> 12h|7d|2w|<day>|never")
	}
	var until time.Time
	if r.pos[1] != "never" {
		var err error
		if until, err = guestUntil(r.pos[1], time.Now()); err != nil {
			return err
		}
	}
	i, ok := people.Find(r.list, r.pos[0])
	if !ok || !r.list[i].Active() {
		return fmt.Errorf("%s is not in the household (homelab person list)", r.pos[0])
	}
	p := r.list[i]
	if err := r.change(p.Username, func(q *people.Person) { q.Until = until }); err != nil {
		return err
	}
	if until.IsZero() {
		r.u.OK("%s stays until you remove them", p.Name)
	} else {
		r.u.OK("%s's access ends by itself on %s", p.Name, until.Format("Mon 2 Jan 15:04"))
	}
	return nil
}

// end turns off the access of every guest whose time has run out (the
// watchdog's, every round): their sign-in and the accounts made for them.
// Someone it couldn't finish with stays due, and is tried again. Their
// Finances and what they have in the apps stay, as Remove keeps them.
func (r *personRun) end(ctx context.Context) error {
	due := people.Overdue(r.list, time.Now())
	if len(due) == 0 {
		return nil
	}
	env := r.h.EnvMap()
	api, _, apiErr := r.h.pocketIDAPI(ctx, env)
	var errs []error
	for _, p := range due {
		err := apiErr
		if err == nil {
			// One already deleted in Pocket ID signs in no more either.
			if err = api.SetDisabled(ctx, p.PocketID, true); errors.Is(err, sso.ErrNotFound) {
				err = nil
			}
		}
		if err = errors.Join(err, r.h.endAccounts(ctx, env, p)); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.Name, err))
			continue
		}
		if err := r.change(p.Username, func(q *people.Person) { q.Removed = time.Now() }); err != nil {
			errs = append(errs, err)
			continue
		}
		_ = os.Remove(people.WelcomePath(r.h.Root, p.Username))
		_ = os.Remove(people.SheetPath(r.h.Root, p.Username))
		r.h.Record("settings", "", "", p.Name+"'s access ended, as you set it to")
		r.u.OK("%s's access has ended; their data stays", p.Name)
	}
	r.h.Media().AfterChange(ctx)
	return errors.Join(errs...)
}

// welcome makes a new sign-in link and welcome page.
func (r *personRun) welcome(ctx context.Context) error {
	i, ok := people.Find(r.list, r.pos[0])
	if !ok || !r.list[i].Active() {
		return fmt.Errorf("%s is not in the household (homelab person list)", r.pos[0])
	}
	return r.h.welcome(ctx, r.api, r.issuer, r.list[i], r.h.AppAccounts(ctx, r.env, r.list[i], "welcome", ""))
}

// password gives a person a new password in the apps with one of their own.
func (r *personRun) password(ctx context.Context) error {
	i, ok := people.Find(r.list, r.pos[0])
	if !ok || !r.list[i].Active() {
		return fmt.Errorf("%s is not in the household (homelab person list)", r.pos[0])
	}
	p := r.list[i]
	r.u.Title("A new password for " + p.Name)
	if !r.h.planAccounts(r.env, p, "a new password for %[1]q in %[2]s (an account made where there is none)", p.Username) {
		return fmt.Errorf("%s uses no app the homelab can set a password in", p.Name)
	}
	r.u.Info("a fresh welcome page with it, and a new sign-in link")
	r.u.Info("%s", r.u.Dim("music apps and Navidrome's web page need the new password straight away; Jellyfin's apps and Infuse keep playing until they sign in again"))
	if err := r.h.GoAhead(r.apply, "\nSet it?"); err != nil {
		return err
	}
	accts := r.h.AppAccounts(ctx, r.env, p, "password", accounts.NewPassword())
	set := 0
	for _, a := range accts {
		if a.Password != "" {
			set++
		}
	}
	if set == 0 {
		return fmt.Errorf("no app took the new password (above)")
	}
	if p.Accounts != nil {
		if err := r.made(&p, accts); err != nil {
			return err
		}
	}
	return r.h.welcome(ctx, r.api, r.issuer, p, accts)
}

// remove turns a person's sign-in off; their data stays.
func (r *personRun) remove(ctx context.Context) error {
	i, ok := people.Find(r.list, r.pos[0])
	if !ok || r.list[i].Gone() {
		return fmt.Errorf("%s is not in the household (homelab person list)", r.pos[0])
	}
	p := r.list[i]
	r.u.Title("Remove " + p.Name)
	r.u.Info("turn off their Pocket ID sign-in, so the apps that sign in with it let them in no more")
	r.u.Info("keep their data in every app: photos, documents, and the rest stay until you delete them there")
	svcs, _ := r.h.passwordApps(r.env)
	if len(svcs) > 0 {
		r.u.Info("turn off their Jellyfin and Navidrome accounts the homelab can reach")
	}
	r.u.Info("Vaultwarden has a password of its own: turn their account off in its admin page")
	sealed := people.Valid(p.Username) && finance.HasSealed(servecmd.MemberRoot(r.h.Root, p.Username))
	if sealed {
		r.u.Info("%s", PrivateOnRemove(r.deleteFinances))
	}
	if err := r.h.GoAhead(r.apply, "\nRemove them?"); err != nil {
		return err
	}
	if sealed && !r.deleteFinances && !r.apply && r.h.UI.Interactive {
		r.deleteFinances = r.h.UI.Confirm("Delete their private Finances too? You can delete them, but never open them.", false)
	}
	if err := r.api.SetDisabled(ctx, p.PocketID, true); err != nil {
		return err
	}
	r.h.AppAccounts(ctx, r.env, p, "remove", "")
	r.list[i].Removed = time.Now()
	if err := people.Save(r.path, r.list); err != nil {
		return err
	}
	_ = os.Remove(people.WelcomePath(r.h.Root, p.Username))
	_ = os.Remove(people.SheetPath(r.h.Root, p.Username))
	if sealed && r.deleteFinances {
		if err := DeletePrivateFinances(servecmd.MemberRoot(r.h.Root, p.Username)); err != nil {
			return err
		}
		r.u.OK("their private Finances are deleted")
	}
	r.u.OK("%s can no longer sign in with Pocket ID; their data stays", p.Name)
	r.h.Media().AfterChange(ctx)
	return nil
}

// PrivateOnRemove is what Remove says of a member's private Finances: kept
// unless the owner asks, and never readable by the owner either way.
func PrivateOnRemove(deleting bool) string {
	if deleting {
		return "delete their private Finances: they're sealed on their phone, so the computer can delete them but never open them"
	}
	return "keep their private Finances, sealed as they are: you can delete them (--delete-finances), but never open them"
}

// DeletePrivateFinances removes a removed member's sealed Finances and
// sealed receipts: all the computer can do with them.
func DeletePrivateFinances(froot string) error {
	if err := os.Remove(finance.SealedPath(froot)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return finance.RemoveSealedReceipts(finance.ReceiptsDir(froot))
}

// planAccounts says, in a plan, what would happen in each app with a
// password of its own that p uses (what is a format with the username and
// the apps' names), and which settings the others need. It reports
// whether there is any app to do it in.
func (h *Cmd) planAccounts(env map[string]string, p people.Person, what, username string) bool {
	svcs, missing := h.passwordApps(env)
	var names []string
	for _, s := range svcs {
		if a, ok := h.Catalog.Get(s.App()); ok && p.Uses(a.ID) {
			names = append(names, a.Name())
		}
	}
	if len(names) > 0 {
		h.UI.Info(what, username, strings.Join(names, " and "))
	}
	for _, m := range missing {
		h.UI.Info("%s", h.UI.Dim("with "+m+" in Settings, the homelab would do this in "+map[bool]string{true: "Jellyfin", false: "Navidrome"}[strings.HasPrefix(m, "JELLYFIN")]+" too"))
	}
	return len(names) > 0
}

// welcome makes a person's first sign-in link and writes their page, with
// their logins in the apps with a password of their own.
func (h *Cmd) welcome(ctx context.Context, api *sso.PocketID, issuer string, p people.Person, accts []people.Account) error {
	u := h.UI
	works := signInFor
	if !p.Until.IsZero() {
		works = min(works, time.Until(p.Until).Truncate(time.Second)) // a guest's link never outlives their stay
	}
	link, err := api.SignInLink(ctx, issuer, p.PocketID, works)
	if err != nil {
		return err
	}
	env := h.EnvMap()
	w := people.Welcome{Person: p, SignIn: link, Until: time.Now().Add(works), Issuer: issuer, Tailnet: env["HOMELAB_DOMAIN"] == "", Accounts: accts}
	if client, err := h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			report := detect.Analyze(h.Catalog, containers)
			for _, a := range h.Catalog.Apps {
				if !a.HasWeb() || a.Internal() || a.Meta.Admin || a.Meta.Category == "network" || a.Meta.Category == "system" || a.Meta.Category == "security" && a.ID != "vaultwarden" {
					continue
				}
				if st, _ := report.State(a.ID); st != detect.Running && a.Native() == nil {
					continue
				}
				addr := h.appAddress(a, env)
				if w.Tailnet {
					addr = h.tailnetAddress(a, env)
				}
				if addr == "" {
					continue
				}
				w.Apps = append(w.Apps, people.App{Name: a.Name(), Address: addr, What: a.Meta.Description, Phone: a.Phone()})
			}
			w.StartPage = h.startPage(report, env, p, w.Tailnet, len(w.Apps))
		}
	}
	path := people.WelcomePath(h.Root, p.Username)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// The sheet for the fridge, beside it: their apps and a code for each,
	// never the sign-in link or a password.
	var sh bytes.Buffer
	if err := people.RenderSheet(&sh, w); err != nil {
		return err
	}
	sheet := people.SheetPath(h.Root, p.Username)
	if err := os.WriteFile(sheet, sh.Bytes(), 0o600); err != nil {
		return err
	}
	w.Sheet = filepath.Base(sheet)
	var b bytes.Buffer
	if err := people.Render(&b, w); err != nil {
		return err
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		return err
	}
	u.OK("%s's welcome page: %s (%d apps)", p.Name, h.Rel(path), len(w.Apps))
	var with []string
	for _, a := range accts {
		if a.Password != "" {
			with = append(with, a.App)
		}
	}
	if len(with) > 0 {
		u.Printf("  %s\n", u.Dim("Their "+strings.Join(with, " and ")+" password is on it and nowhere else: the homelab does not keep it."))
	}
	u.Printf("  %s\n", u.Dim("Send it to them, or open it and print it. Their sign-in link works once, until "+w.Until.Format("Mon 2 Jan")+"."))
	u.Printf("  %s\n", u.Dim("For the fridge, without passwords or the link: "+h.Rel(sheet)))
	return nil
}

// personApps shows or sets the apps a person uses: their welcome page and
// their tab on Homepage list only these.
func (h *Cmd) personApps(ctx context.Context, list []people.Person, pos []string, all bool) error {
	if len(pos) == 0 {
		return fmt.Errorf("usage: homelab person apps <name> [<app> ...|--all]")
	}
	i, ok := people.Find(list, pos[0])
	if !ok || !list[i].Active() {
		return fmt.Errorf("%s is not in the household (homelab person list)", pos[0])
	}
	p := &list[i]
	var ids []string
	for _, arg := range pos[1:] {
		ids = append(ids, cli.SplitList(arg)...)
	}
	if len(ids) == 0 && !all {
		if len(p.Apps) == 0 {
			h.UI.Info("%s uses every household app (homelab person apps %s immich-server paperless … chooses)", p.Name, p.Username)
			return nil
		}
		var names []string
		for _, id := range p.Apps {
			if a, ok := h.Catalog.Get(id); ok {
				names = append(names, a.Name())
			}
		}
		h.UI.Info("%s uses %s", p.Name, strings.Join(names, ", "))
		return nil
	}
	uses, err := h.householdIDs(ids)
	if err != nil {
		return err
	}
	p.Apps = uses
	if err := people.Save(people.Path(h.Root), list); err != nil {
		return err
	}
	if len(uses) == 0 {
		h.UI.OK("%s uses every household app", p.Name)
	} else {
		h.UI.OK("%s uses %d app(s)", p.Name, len(uses))
	}
	h.Media().AfterChange(ctx)
	h.UI.Printf("  %s\n", h.UI.Dim("Their Homepage tab follows now; homelab person welcome "+p.Username+" makes their welcome page again."))
	return nil
}

// householdIDs checks app ids a person may use.
func (h *Cmd) householdIDs(ids []string) ([]string, error) {
	var out []string
	for _, id := range ids {
		a, ok := h.Catalog.Get(id)
		if !ok {
			return nil, fmt.Errorf("unknown app %q (homelab apps lists them)", id)
		}
		if !cli.HouseholdApp(a) {
			return nil, fmt.Errorf("%s is part of the homelab's machinery, not an app people use", a.Name())
		}
		if !slices.Contains(out, a.ID) {
			out = append(out, a.ID)
		}
	}
	return out, nil
}

// startPage is the person's own tab on Homepage, when it runs.
func (h *Cmd) startPage(report *detect.Report, env map[string]string, p people.Person, tailnet bool, apps int) string {
	hp, ok := h.Catalog.Get("homepage")
	if st, _ := report.State("homepage"); !ok || st != detect.Running || apps == 0 {
		return ""
	}
	addr := h.appAddress(hp, env)
	if tailnet {
		addr = h.tailnetAddress(hp, env)
	}
	list, _ := people.Load(people.Path(h.Root))
	name := mediacmd.TabNames(list)[p.Username]
	if addr == "" || name == "" {
		return ""
	}
	return addr + "/#" + homepage.Tab{Name: name}.Slug()
}

// tailnetAddress is an app's address in Home mode, "" when it has none.
func (h *Cmd) tailnetAddress(a *catalog.App, env map[string]string) string {
	host := env["TAILSCALE_HOST"]
	if host == "" {
		return ""
	}
	for _, r := range tailnet.Routes([]*catalog.App{a}, compose.MapLookup(env)) {
		return "https://" + tailnet.Address(host, r.Port)
	}
	return ""
}

// pocketIDAPI is Pocket ID's API on this machine and its address,
// checking that it runs and the key is there.
func (h *Cmd) pocketIDAPI(ctx context.Context, env map[string]string) (*sso.PocketID, string, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, "", err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, "", err
	}
	if _, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), pocketID); !ok {
		return nil, "", fmt.Errorf("Pocket ID is not running: homelab install pocket-id, then make its admin at its /setup page")
	}
	if env["POCKET_ID_API_KEY"] == "" {
		return nil, "", fmt.Errorf("POCKET_ID_API_KEY is empty: homelab up generates it and restarts Pocket ID with it")
	}
	pid, _ := h.Catalog.Get(pocketID)
	return sso.NewPocketID("http://127.0.0.1:"+cmp.Or(env["POCKET_ID_PORT"], "1411"), env["POCKET_ID_API_KEY"]), h.appAddress(pid, env), nil
}
