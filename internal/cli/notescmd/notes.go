// Package notescmd is homelab notes (cmd/homelab): Obsidian vaults kept in
// sync with the iPhone and iPad through Syncthing or CouchDB's LiveSync
// (internal/notes).
package notescmd

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/notes"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Cmd runs homelab notes on a homelab.
type Cmd struct {
	*cli.Homelab
}

const usage = `homelab notes: Obsidian vaults on the iPhone and iPad
  homelab notes add <Vault> --via syncthing|livesync [--apply]
  homelab notes status [--json]
  homelab notes accept <device ID> [--apply]   (Syncthing: add a device that asked, with every vault)
  homelab notes setup-uri <Vault>    (LiveSync; in a terminal on this computer only)`

// Notes is homelab notes.
func (h *Cmd) Notes(ctx context.Context, args []string) error {
	if len(args) == 0 {
		h.UI.Println(usage)
		return nil
	}
	switch args[0] {
	case "add":
		return h.add(ctx, args[1:])
	case "status":
		return h.status(ctx, args[1:])
	case "accept":
		return h.accept(ctx, args[1:])
	case "setup-uri":
		return h.setupURI(ctx, args[1:])
	case "-h", "--help", "help":
		h.UI.Println(usage)
		return nil
	}
	return fmt.Errorf("unknown: homelab notes %s\n%s", args[0], usage)
}

// running are the catalog apps running now, as wiring sees them.
func (h *Cmd) running(ctx context.Context) (map[string]wiring.App, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	running := func(id string) bool { st, _ := report.State(id); return st == detect.Running }
	home, _ := os.UserHomeDir()
	return wiring.AppsFrom(h.Catalog, running, h.EnvMap(), home), nil
}

// errNotRunning says which app to install or start.
func errNotRunning(name, id string) error {
	return fmt.Errorf("%s isn't running: homelab install %s, or homelab start %s", name, id, id)
}

// base is an app's address from this Mac, without its page's path.
func base(app wiring.App) string {
	u, err := url.Parse(app.URL)
	if err != nil || u.Host == "" {
		return app.URL
	}
	return u.Scheme + "://" + u.Host
}

func (h *Cmd) syncthing(apps map[string]wiring.App) (*notes.Syncthing, error) {
	app, ok := apps["syncthing"]
	if !ok {
		return nil, errNotRunning("Syncthing", "syncthing")
	}
	key, err := notes.SyncthingAPIKey(app.ConfigDir)
	if err != nil {
		return nil, err
	}
	return &notes.Syncthing{URL: base(app), APIKey: key}, nil
}

func (h *Cmd) couchdb(apps map[string]wiring.App, env map[string]string) (*notes.CouchDB, error) {
	app, ok := apps["couchdb"]
	if !ok {
		return nil, errNotRunning("CouchDB", "couchdb")
	}
	if p := env["COUCHDB_PASSWORD"]; p == "" || envfile.Placeholder.MatchString(p) {
		return nil, errors.New("COUCHDB_PASSWORD is not set in .env: homelab up sets one")
	}
	user := env["COUCHDB_USER"]
	if user == "" {
		user = "admin"
	}
	return &notes.CouchDB{URL: base(app), User: user, Password: env["COUCHDB_PASSWORD"]}, nil
}

// syncRoot is SYNC_ROOT on this Mac.
func (h *Cmd) syncRoot(env map[string]string) string {
	root := env["SYNC_ROOT"]
	if root == "" {
		root = "./data/sync"
	}
	if strings.HasPrefix(root, "~/") {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, root[2:])
	}
	if !filepath.IsAbs(root) {
		root = filepath.Join(h.Root, root)
	}
	return root
}

// outsideFolder is NOTES_FOLDER on this Mac: the one vault Syncthing
// shares from outside SYNC_ROOT (at notes.VaultPath), or "" for none.
func (h *Cmd) outsideFolder(env map[string]string) string {
	dir := strings.TrimSpace(env["NOTES_FOLDER"])
	if dir == "" {
		return ""
	}
	if strings.HasPrefix(dir, "~/") {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, dir[2:])
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(h.Root, dir)
	}
	return dir
}

// couchAddress is where LiveSync reaches CouchDB on the tailnet; empty
// until the tailnet is set up.
func (h *Cmd) couchAddress(env map[string]string) string {
	host := env["TAILSCALE_HOST"]
	if host == "" {
		return ""
	}
	for _, r := range tailnet.Routes(h.Catalog.Apps, compose.MapLookup(env)) {
		if r.App.ID == "couchdb" {
			return "https://" + tailnet.Address(host, r.Port)
		}
	}
	return ""
}

// StdoutIsTerminal reports whether what is printed goes to a person's
// Terminal; tests replace it.
var StdoutIsTerminal = func() bool { return ui.IsTTY(os.Stdout) }
