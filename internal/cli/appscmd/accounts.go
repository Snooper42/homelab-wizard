package appscmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/accounts"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// JellyfinAPI is native Jellyfin on this machine (tests replace it).
var JellyfinAPI = "http://127.0.0.1:8096"

// passwordApps are the apps with a password of their own whose accounts
// the homelab can manage, from what Settings holds: Jellyfin with
// JELLYFIN_API_KEY, Navidrome with NAVIDROME_ADMIN_USER and _PASSWORD.
// missing names the settings for the others.
func (h *Cmd) passwordApps(env map[string]string) (svcs []accounts.Service, missing []string) {
	if key := env["JELLYFIN_API_KEY"]; key != "" {
		base := JellyfinAPI
		// On SteamOS its container answers to Jellyfin's name
		// (catalog.ForSteamOS), on JELLYFIN_PORT.
		if a, ok := h.Catalog.Get("jellyfin"); ok && a.ID != "jellyfin" {
			base = "http://127.0.0.1:" + cmp.Or(env["JELLYFIN_PORT"], "8096")
		}
		svcs = append(svcs, accounts.NewJellyfin(base, key))
	} else {
		missing = append(missing, "JELLYFIN_API_KEY")
	}
	if env["NAVIDROME_ADMIN_USER"] != "" && env["NAVIDROME_ADMIN_PASSWORD"] != "" {
		svcs = append(svcs, accounts.NewNavidrome("http://127.0.0.1:"+cmp.Or(env["NAVIDROME_PORT"], "4533"), env["NAVIDROME_ADMIN_USER"], env["NAVIDROME_ADMIN_PASSWORD"]))
	} else {
		missing = append(missing, "NAVIDROME_ADMIN_USER and NAVIDROME_ADMIN_PASSWORD")
	}
	return svcs, missing
}

// AppAccounts does action in each app with a password of its own that p
// uses: "add" makes their account (one already there is left as it is),
// "password" sets pw (making the account where there is none), "welcome"
// only looks, "remove" turns the accounts off, and "back" turns them on
// again for someone who was removed. It returns the
// accounts for their welcome page, with pw where it was set now. An app
// that fails is said and left out; the rest go on.
func (h *Cmd) AppAccounts(ctx context.Context, env map[string]string, p people.Person, action, pw string) []people.Account {
	u := h.UI
	svcs, _ := h.passwordApps(env)
	var out []people.Account
	for _, s := range svcs {
		a, ok := h.Catalog.Get(s.App())
		made := slices.Contains(p.Accounts, s.App())
		if !ok || !p.Uses(a.ID) && !(action == "remove" && made) {
			continue
		}
		pass, isNew := pw, "" // this app's: "" where its account keeps its own
		id, found, err := s.Find(ctx, p.Username)
		if err == nil {
			switch {
			case action == "remove" && found:
				if err = s.Disable(ctx, id); err == nil {
					u.OK("%s: %s can no longer sign in; their history stays", a.Name(), p.Username)
				}
				continue
			case action == "remove":
				continue
			case action == "back" && found:
				// Someone removed who comes back: their account on again, with a
				// new password where the homelab made it.
				if err = s.Enable(ctx, id); err == nil && (made || p.Accounts == nil) {
					err = s.SetPassword(ctx, id, pass)
				} else {
					pass = ""
				}
				if err == nil {
					u.OK("%s: %s can sign in again", a.Name(), p.Username)
				}
			case action == "add" && found:
				u.Info("%s already has an account %q: left as it is, with its own password", a.Name(), p.Username)
				pass = ""
			case action == "welcome" && !found:
				continue
			case action == "welcome":
				pass = ""
			case found: // password
				if err = s.SetPassword(ctx, id, pass); err == nil {
					u.OK("%s: %s has the new password", a.Name(), p.Username)
				}
			default: // add, or password with no account yet
				if err = s.Create(ctx, p.Username, pass); err == nil {
					u.OK("%s: made the account %q", a.Name(), p.Username)
					isNew = s.App()
				}
			}
		}
		if err != nil {
			if errors.Is(err, accounts.ErrNoAccess) {
				err = errors.New(map[string]string{"jellyfin": "the key in JELLYFIN_API_KEY was refused: make a new one in Jellyfin › Dashboard › API Keys", "navidrome": "Navidrome refused NAVIDROME_ADMIN_USER and NAVIDROME_ADMIN_PASSWORD"}[s.App()])
			}
			u.Warn("%s: %v", a.Name(), err)
			continue
		}
		acct := h.Account(s.App(), a, env, p.Username, pass)
		acct.Made = isNew
		out = append(out, acct)
	}
	return out
}

// endAccounts turns a guest's accounts off in the apps with a password of
// their own: those the homelab made for them, never one that was there
// before. Every one it couldn't is an error, so it is tried again.
func (h *Cmd) endAccounts(ctx context.Context, env map[string]string, p people.Person) error {
	svcs, _ := h.passwordApps(env)
	var errs []error
	for _, id := range []string{"jellyfin", "navidrome"} {
		i := slices.IndexFunc(svcs, func(s accounts.Service) bool { return s.App() == id })
		made := slices.Contains(p.Accounts, id)
		if p.Accounts == nil { // added before what was made was kept: as Remove
			a, ok := h.Catalog.Get(id)
			made = ok && i >= 0 && p.Uses(a.ID)
		}
		if !made {
			continue
		}
		if i < 0 {
			errs = append(errs, fmt.Errorf("%s: its sign-in is no longer in Settings, so turn %s's account off there", h.AppName(id), p.Username))
			continue
		}
		user, found, err := svcs[i].Find(ctx, p.Username)
		if err == nil && found {
			err = svcs[i].Disable(ctx, user)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", h.AppName(id), err))
		}
	}
	return errors.Join(errs...)
}

// Account is a login as a welcome page shows it, with what to type in the
// apps that ask for each part of the address. id is the service's
// ("jellyfin"), whichever app stands for it (on SteamOS, its container).
func (h *Cmd) Account(id string, a *catalog.App, env map[string]string, username, pw string) people.Account {
	addr := h.appAddress(a, env)
	if env["HOMELAB_DOMAIN"] == "" {
		addr = h.tailnetAddress(a, env)
	}
	acct := people.Account{App: a.Name(), Address: addr, Username: username, Password: pw}
	switch id {
	case "jellyfin":
		acct.For = "Films and TV, in the Jellyfin app, Swiftfin, or Infuse on a phone, iPad, or Apple TV"
		if host, port, https := addressParts(addr); host != "" {
			acct.Steps = "In Infuse: Add Files › Add Share › Jellyfin, address " + host + ", port " + port + ", HTTPS " + map[bool]string{true: "on", false: "off"}[https] + "."
		}
	case "navidrome":
		acct.For = "Music, in any Subsonic app: Arpeggi, Amperfy, play:Sub, or Symfonium"
		acct.Steps = "In the music app, add a Navidrome (or Subsonic) server with this address."
		if f, ok := h.Catalog.Get("feishin"); ok {
			if faddr := h.appAddress(f, env); faddr != "" && env["HOMELAB_DOMAIN"] != "" {
				acct.Steps += " Feishin, the music player in a browser at " + faddr + ", signs in with the same login."
			}
		}
	}
	return acct
}

// addressParts splits an app's address into what Infuse asks for.
func addressParts(addr string) (host, port string, https bool) {
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return "", "", false
	}
	https = u.Scheme == "https"
	host, port, err = net.SplitHostPort(u.Host)
	if err != nil {
		host, port = u.Host, map[bool]string{true: "443", false: "80"}[https]
	}
	return strings.TrimSuffix(host, "."), port, https
}
