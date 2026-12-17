package install

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/qbitconf"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// planLogins plans qBittorrent's first settings file, with the login in
// .env (QBITTORRENT_USER, QBITTORRENT_PASSWORD), when it has no settings
// yet: it then never prints a temporary password, and wire signs in at
// once. With no password in .env, one is made. A qBittorrent with its own
// settings keeps them.
//
// It plans Decypharr's first settings file too: link files only, with the
// household's address for them (decypharrconf).
func planLogins(plan *Plan, root string, lookup compose.Lookup, home string) error {
	for _, a := range plan.Start {
		if a.ID == "decypharr" {
			if path := firstFile(a, "/app", decypharrconf.Path, root, lookup, home); path != "" {
				data, err := decypharrconf.First(decypharrAddress(a, plan.Env, lookup))
				if err != nil {
					return err
				}
				plan.Logins = append(plan.Logins, Login{App: a.ID, Path: path, Data: data})
			}
			continue
		}
		if a.ID != "qbittorrent" {
			continue
		}
		path := firstFile(a, "/config", qbitconf.Path, root, lookup, home)
		if path == "" {
			continue
		}
		user, _ := plan.Env.Get("QBITTORRENT_USER")
		if user == "" {
			user = "admin"
		}
		pw, _ := plan.Env.Get("QBITTORRENT_PASSWORD")
		if pw == "" {
			made, err := envfile.NewSecret("QBITTORRENT_PASSWORD")
			if err != nil {
				return err
			}
			pw = made
			plan.Env.Set("QBITTORRENT_PASSWORD", pw)
			plan.EnvChanges = append(plan.EnvChanges, envfile.Change{Key: "QBITTORRENT_PASSWORD", Reason: "generated secret", Secret: true})
		}
		data, err := qbitconf.First(user, pw)
		if err != nil {
			return err
		}
		plan.Logins = append(plan.Logins, Login{App: a.ID, Path: path, Data: data})
	}
	return nil
}

// firstFile is where an app's first settings file goes: name inside the
// folder mounted at target, when that folder is the homelab's own and the
// file isn't there yet; "" otherwise.
func firstFile(a *catalog.App, target, name, root string, lookup compose.Lookup, home string) string {
	dir := ""
	for _, v := range a.Volumes {
		if r, err := v.Resolve(lookup, a.File.Dir, home); err == nil && r.Bind && v.Target == target && within(r.Source, root) {
			dir = r.Source
		}
	}
	if dir == "" {
		return ""
	}
	path := filepath.Join(dir, name)
	if exists(path) {
		return ""
	}
	return path
}

// decypharrAddress is where the household's players reach Decypharr, which
// every link file it writes points at: its name on the domain, else its
// tailnet address (Home mode), else this machine, where Jellyfin runs.
func decypharrAddress(a *catalog.App, env *envfile.File, lookup compose.Lookup) string {
	if dom, _ := env.Get("HOMELAB_DOMAIN"); dom != "" && !a.TailnetOnly() {
		return "https://" + a.Subdomain() + "." + dom
	}
	routes := tailnet.Routes([]*catalog.App{a}, lookup)
	if host, _ := env.Get("TAILSCALE_HOST"); host != "" && len(routes) > 0 {
		return "https://" + tailnet.Address(host, routes[0].Port)
	}
	port := "8283"
	if p, _ := env.Get("DECYPHARR_PORT"); p != "" {
		port = p
	}
	return "http://localhost:" + port
}

// writeLogin writes a planned settings file, never over one the app has
// made since the plan.
func writeLogin(l Login) error {
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(l.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(l.Data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
