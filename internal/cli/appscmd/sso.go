package appscmd

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/sso"
)

const pocketID = "pocket-id"

// SsoCmd connects the installed apps to Pocket ID: homelab sso shows
// which are, homelab sso setup connects the rest.
func (h *Cmd) SsoCmd(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "signin" {
		return h.ssoSignIn(ctx, args[1:])
	}
	setup := len(args) > 0 && args[0] == "setup"
	if len(args) > 0 && !setup {
		return fmt.Errorf("usage: homelab sso [setup [app...] | signin [username]]")
	}
	fs := cli.NewFlags("sso")
	apply := cli.ApplyFlag(fs)
	rest := args
	if setup {
		rest = args[1:]
	}
	only, err := cli.ParseFlags(fs, rest)
	if err != nil {
		return err
	}
	for _, id := range only {
		if _, ok := sso.Get(id); !ok || !setup {
			return fmt.Errorf("%s can't sign in with Pocket ID: homelab sso setup connects %s", id, strings.Join(ssoIDs(), ", "))
		}
	}
	u := h.UI
	env := h.EnvMap()
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" {
		return fmt.Errorf("single sign-on needs a domain: in Home mode the apps' containers cannot reach Pocket ID's tailnet address (Setup › Set up the domain)")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	if _, ok := cli.RunningContainer(report, pocketID); !ok {
		return fmt.Errorf("Pocket ID is not running: homelab install pocket-id, then make its admin at its /setup page")
	}
	pid, _ := h.Catalog.Get(pocketID)
	issuer := h.appAddress(pid, env)
	host := ""
	if pu, err := url.Parse(issuer); err == nil {
		host = pu.Hostname()
	}

	type item struct {
		app       *catalog.App
		spec      sso.App
		connected bool
	}
	var items []item
	for _, spec := range sso.Apps {
		a, ok := h.Catalog.Get(spec.ID)
		if !ok || (len(only) > 0 && !slices.Contains(only, spec.ID)) {
			continue
		}
		if _, running := cli.RunningContainer(report, a.ID); !running {
			continue
		}
		_, err := os.Stat(sso.EnvPath(h.Root, a.ID))
		items = append(items, item{a, spec, err == nil})
	}
	u.Title("Sign-in with Pocket ID (" + issuer + ")")
	if len(items) == 0 {
		u.Info("none of the apps that can use it run here: %s", strings.Join(ssoIDs(), ", "))
		return nil
	}
	todo := 0
	for _, it := range items {
		switch {
		case it.connected:
			u.OK("%s", it.app.Name())
		case it.spec.Env == nil:
			u.Info("%s: make its client, then paste it in the app's settings", it.app.Name())
			todo++
		default:
			u.Info("%s: make its client and restart it with the sign-in settings", it.app.Name())
			todo++
		}
	}
	if !setup {
		if todo > 0 {
			u.Printf("\n  %s\n", u.Dim("homelab sso setup connects the rest."))
		}
		return nil
	}
	if todo == 0 {
		return nil
	}
	if err := h.GoAhead(*apply, "\nConnect them?"); err != nil {
		return err
	}
	if env["POCKET_ID_API_KEY"] == "" {
		return fmt.Errorf("POCKET_ID_API_KEY is empty: homelab up generates it and restarts Pocket ID with it")
	}
	api := sso.NewPocketID("http://127.0.0.1:"+cmp.Or(env["POCKET_ID_PORT"], "1411"), env["POCKET_ID_API_KEY"])
	if host != "" && env["SSO_HOST"] != host {
		if err := h.SetEnv("SSO_HOST", host); err != nil {
			return err
		}
	}
	for _, it := range items {
		if it.connected {
			continue
		}
		a, spec := it.app, it.spec
		address := h.appAddress(a, env)
		has, err := api.HasClient(ctx, a.ID)
		if err != nil {
			return err
		}
		secret := ""
		if !has {
			if secret, err = api.CreateClient(ctx, a.ID, a.Name(), spec.CallbackURLs(address)); err != nil {
				return fmt.Errorf("%s: %w", a.Name(), err)
			}
		}
		if secret == "" {
			if secret, err = api.NewSecret(ctx, a.ID); err != nil {
				return fmt.Errorf("%s: %w", a.Name(), err)
			}
		}
		c := sso.Client{ID: a.ID, Secret: secret, Issuer: issuer, Address: address}
		path := sso.EnvPath(h.Root, a.ID)
		if spec.Env == nil {
			if err := sso.WriteEnv(path, map[string]string{"CLIENT_ID": c.ID, "CLIENT_SECRET": c.Secret, "ISSUER": c.Issuer}); err != nil {
				return err
			}
			u.OK("%s: client made", a.Name())
			u.Printf("    %s\n", fmt.Sprintf(spec.Steps, issuer, h.Rel(path)))
			continue
		}
		// A copy first: an app signing in with Pocket ID may link or move
		// its accounts the first time it starts that way.
		if err := h.Backup().DumpBefore(ctx, client, []*catalog.App{a}, a.Name()+" signs in with Pocket ID"); err != nil {
			return err
		}
		if err := sso.WriteEnv(path, spec.Env(c)); err != nil {
			return err
		}
		up := func() error {
			return client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--detach", "--no-deps", "--force-recreate", a.ID)
		}
		if err := up(); err != nil {
			// Not left broken: it starts again as it was, with its own password.
			if os.Remove(path) == nil {
				_ = up()
			}
			return fmt.Errorf("%s didn't start signing in with Pocket ID, so it's back as it was: %w", a.Name(), err)
		}
		u.OK("%s signs in with Pocket ID", a.Name())
	}
	u.Printf("\n  %s\n", u.Dim("Each person signs in with their passkey; an account with the same email is linked where the app allows it."))
	return nil
}

// appAddress is where people open an app: its URL setting when it has
// one (Home mode, or set by hand), else https://<subdomain>.<domain>.
func (h *Cmd) appAddress(a *catalog.App, env map[string]string) string {
	if k := a.Meta.URL; k != "" && env[k] != "" {
		return strings.TrimRight(env[k], "/")
	}
	return "https://" + a.Subdomain() + "." + env["HOMELAB_DOMAIN"]
}

func ssoIDs() []string {
	var out []string
	for _, a := range sso.Apps {
		out = append(out, a.ID)
	}
	return out
}

// wayInFor is how long a way into Pocket ID without a passkey works: enough
// to open it on another device, no more, since it is an admin's.
const wayInFor = 15 * time.Minute

// ssoSignIn is homelab sso signin [username]: the address that gets
// someone into Pocket ID with no passkey yet, or none that works. Its own
// sign-in page asks for one and nothing else, so it only goes round. Only at
// the computer: no phone or browser can ask for it.
func (h *Cmd) ssoSignIn(ctx context.Context, args []string) error {
	fs := cli.NewFlags("sso signin")
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 1 {
		return fmt.Errorf("usage: homelab sso signin [username]")
	}
	pid, issuer, err := h.pocketIDAPI(ctx, h.EnvMap())
	if err != nil {
		return err
	}
	link, who, err := pid.WayIn(ctx, issuer, strings.Join(rest, ""), wayInFor)
	if err != nil {
		return err
	}
	if h.UI.JSON {
		cli.Emit(h.UI, "sso-signin", api.SignInWay{Link: link, Username: who})
		return nil
	}
	if who == "" {
		h.UI.OK("Nobody has an account yet: make yours, with its passkey, at")
	} else {
		h.UI.OK("Signs %s in once, in the next %d minutes: open it on the device that keeps your passkeys, then My Account › Add passkey", who, int(wayInFor.Minutes()))
	}
	h.UI.Printf("  %s\n", link)
	return nil
}
