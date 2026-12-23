package servecmd

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// PhoneCmd pairs phones with the companion and manages the paired ones.
func (h *Cmd) PhoneCmd(ctx context.Context, args []string) error {
	u := h.UI
	store := companion.NewStore(companion.StorePath(h.Root))
	sub := ""
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "away":
		// The way in through Cloudflare is gone (DEV-05): every device reaches the homelab on Tailscale.
		return fmt.Errorf("homelab phone away is gone: away from home, phones reach the homelab on Tailscale")
	case "pair":
		fs := cli.NewFlags("phone pair")
		name := fs.String("name", "", "")
		change := fs.Bool("can-change", false, "")
		money := fs.String("finances", "", "")
		person := fs.String("person", "", "")
		if _, err := cli.ParseFlags(fs, args); err != nil {
			return err
		}
		who := people.Person{}
		if *person != "" {
			list, err := people.Load(people.Path(h.Root))
			if err != nil {
				return err
			}
			i, ok := people.Find(list, *person)
			if !ok || !list[i].Active() {
				return fmt.Errorf("%s is not in the household (homelab person list)", *person)
			}
			if *change || *money != "" || *name != "" {
				return fmt.Errorf("a person's phone shows their own apps and their own Finances: --person goes alone")
			}
			who = list[i]
		}
		pair := func() (string, error) {
			if who.Username != "" {
				return store.NewPersonPairing(who.Username, who.Name)
			}
			return store.NewPairing(*name, *change, *money)
		}
		code, err := pair()
		if err != nil {
			return err
		}
		u.Title("Pair a phone")
		u.Printf("  On the phone, open the companion and enter %s (it works once, for 10 minutes):\n\n", u.Bold(code))
		lan, _ := domain.LANAddress()
		links := companion.Links(h.EnvMap(), lan, code)
		for _, link := range links {
			u.Printf("    %s\n", u.Cyan(link))
		}
		if len(links) > 0 && !u.JSON {
			if q, err := companion.QRText(links[0]); err == nil {
				u.Printf("\n  Or scan this with the phone's camera:\n\n%s", q)
			}
		}
		u.Printf("\n  %s\n", u.Dim("Then, in Safari: Share › Add to Home Screen."))
		if who.Username != "" {
			u.Printf("  %s\n", u.Dim("It will be "+who.Name+"'s: their own apps and their own Finances, nothing else."))
			return nil
		}
		if !*change {
			u.Printf("  %s\n", u.Dim("It can look but not change anything; homelab phone allow <phone> lets it start, stop, and back up."))
		}
		if *money == "" {
			u.Printf("  %s\n", u.Dim("It does not see Finances; homelab phone finances <phone> view (or edit) shows them."))
		}
		return nil
	case "", "list":
		devices := store.Devices()
		if len(devices) == 0 {
			u.Info("no phones paired yet: homelab phone pair")
			return nil
		}
		var rows [][]string
		for _, d := range devices {
			can := "looks only"
			if d.CanChange {
				can = "can make changes"
			}
			seen := "never"
			if !d.LastSeen.IsZero() {
				seen = d.LastSeen.Local().Format("2 Jan 15:04")
			}
			money := map[string]string{"": "no finances", companion.FinancesView: "sees finances", companion.FinancesEdit: "edits finances"}[d.Finances]
			if !d.Until.IsZero() {
				can += " until " + d.Until.Local().Format("2 Jan 15:04")
			}
			if d.Person != "" {
				can = d.PersonName + "'s: their apps only"
			}
			rows = append(rows, []string{d.ID, d.Name, can, money, "paired " + d.Paired.Local().Format("2 Jan 2006"), "last seen " + seen})
		}
		u.Table(nil, rows)
		return nil
	case "remove", "allow", "read-only":
		if len(args) != 1 {
			return fmt.Errorf("usage: homelab phone %s <id or name>", sub)
		}
		if sub == "remove" {
			d, err := store.Remove(args[0])
			if err == nil {
				u.OK("%s is unpaired: its token stopped working", d.Name)
			}
			return err
		}
		d, err := store.SetCanChange(args[0], sub == "allow")
		if err == nil && d.CanChange {
			u.OK("%s can now start, stop, restart, and back up", d.Name)
		} else if err == nil {
			u.OK("%s can look but not change anything", d.Name)
		}
		return err
	case "finances":
		if len(args) != 2 {
			return fmt.Errorf("usage: homelab phone finances <id or name> off|card|view|edit")
		}
		d, err := store.SetFinances(args[0], args[1])
		switch {
		case err != nil:
		case d.Finances == companion.FinancesEdit:
			u.OK("%s can see Finances and change them", d.Name)
		case d.Finances == companion.FinancesView:
			u.OK("%s can see Finances but not change them", d.Name)
		case d.Finances == companion.FinancesCard:
			u.OK("%s shows only the money card: the next payday, what is left after it, and the next bills", d.Name)
		default:
			u.OK("%s no longer sees Finances", d.Name)
		}
		return err
	case "person":
		// homelab phone person <phone> <name>|none: whose phone it is. A
		// member's phone sees only their apps and their own Finances.
		if len(args) != 2 {
			return fmt.Errorf("usage: homelab phone person <id or name> <person>|none")
		}
		username, name := "", ""
		if who := args[1]; who != "none" && who != "me" {
			list, err := people.Load(people.Path(h.Root))
			if err != nil {
				return err
			}
			i, ok := people.Find(list, who)
			if !ok || !list[i].Active() {
				return fmt.Errorf("%s is not in the household (homelab person list)", who)
			}
			if !memberName.MatchString(list[i].Username) {
				return fmt.Errorf("%s's username %q can't name a folder of their own", list[i].Name, list[i].Username)
			}
			username, name = list[i].Username, list[i].Name
		}
		d, err := store.SetPerson(args[0], username, name)
		switch {
		case err != nil:
		case username == "":
			u.OK("%s is yours again: it sees the whole homelab, as allowed", d.Name)
		default:
			u.OK("%s is %s's now: their apps and their own Finances, nothing else", d.Name, name)
			if d.Finances == "" {
				u.Printf("  %s\n", u.Dim("For their Finances: homelab phone finances "+d.ID+" edit. What of the household's they see: homelab person share "+username+"."))
			}
		}
		return err
	case "until":
		// homelab phone until <phone> 7d: its changes and Finances end in a
		// week, and it only looks; never takes the end off.
		if len(args) != 2 {
			return fmt.Errorf("usage: homelab phone until <id or name> 12h|7d|2w|never")
		}
		var until time.Time
		if args[1] != "never" {
			d, err := ParseFor(args[1])
			if err != nil {
				return err
			}
			until = time.Now().Add(d)
		}
		d, err := store.SetUntil(args[0], until)
		switch {
		case err != nil:
		case until.IsZero():
			u.OK("%s keeps what it may do until you change it", d.Name)
		default:
			u.OK("%s may do more than look until %s; then it only looks", d.Name, until.Local().Format("Mon 2 Jan 15:04"))
		}
		return err
	}
	return fmt.Errorf("usage: homelab phone pair|list|allow|read-only|finances|person|until|remove|away")
}

// ParseFor reads how long, as homelab phone until takes it: 12h, 7d, 2w.
func ParseFor(s string) (time.Duration, error) {
	unit := map[byte]time.Duration{'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}
	if len(s) >= 2 {
		if u, ok := unit[s[len(s)-1]]; ok {
			if n, err := strconv.Atoi(s[:len(s)-1]); err == nil && n > 0 {
				return time.Duration(n) * u, nil
			}
		}
	}
	return 0, fmt.Errorf("%q is not a length of time: 12h, 7d, or 2w", s)
}
