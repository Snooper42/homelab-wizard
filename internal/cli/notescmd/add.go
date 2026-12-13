package notescmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/notes"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// add is homelab notes add <Vault> --via syncthing|livesync [--apply]: a
// preview of what it makes, then the folder or database with --apply.
func (h *Cmd) add(ctx context.Context, args []string) error {
	fs := cli.NewFlags("notes add")
	via := fs.String("via", "", "")
	apply := cli.ApplyFlag(fs)
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New(`one vault: homelab notes add "My Vault" --via syncthing|livesync`)
	}
	name := pos[0]
	if err := notes.CheckName(name); err != nil {
		return err
	}
	if *via != notes.ViaSyncthing && *via != notes.ViaLiveSync {
		return errors.New("choose how it syncs: --via syncthing (Möbius Sync on the iPad) or --via livesync (Obsidian's LiveSync plugin)")
	}
	env := h.EnvMap()
	apps, err := h.running(ctx)
	if err != nil {
		return err
	}
	slug := notes.Slug(name)
	var plan []string
	var st *notes.Syncthing
	var db *notes.CouchDB
	if *via == notes.ViaSyncthing {
		if st, err = h.syncthing(apps); err != nil {
			return err
		}
		plan = []string{
			"Folder " + h.Rel(notes.HostPath(h.syncRoot(env), name)) + ", shared as " + notes.FolderID(name),
			"A year of old versions kept",
			"Open tabs and trash stay on each device",
			"A login for Syncthing's page, if it has none",
		}
	} else {
		if db, err = h.couchdb(apps, env); err != nil {
			return err
		}
		plan = []string{
			"Database " + notes.Database(name) + " in CouchDB",
			"An end-to-end passphrase, kept in .env",
		}
	}
	h.UI.Title("Add " + name + " (" + map[string]string{notes.ViaSyncthing: "Syncthing", notes.ViaLiveSync: "LiveSync"}[*via] + ")")
	for _, line := range plan {
		h.UI.Printf("  %s\n", line)
	}
	if other := h.otherSync(ctx, apps, name, *via); other != "" {
		h.UI.Warn("Two syncs: %s also syncs through %s. Keep one, or edits can be lost.", name, other)
	}
	if err := h.GoAhead(*apply, "Go ahead?"); err != nil {
		return err
	}
	if *via == notes.ViaSyncthing {
		return h.addSyncthing(ctx, st, env, name)
	}
	return h.addLiveSync(ctx, db, env, name, slug)
}

// otherSync names the other way the vault already syncs, if it does.
func (h *Cmd) otherSync(ctx context.Context, apps map[string]wiring.App, name, via string) string {
	env := h.EnvMap()
	if via == notes.ViaSyncthing {
		if notes.HasLiveSync(notes.HostPath(h.syncRoot(env), name)) {
			return "LiveSync"
		}
		if db, err := h.couchdb(apps, env); err == nil && db.Has(ctx, name) {
			return "LiveSync"
		}
		return ""
	}
	if st, err := h.syncthing(apps); err == nil && st.Has(ctx, name) {
		return "Syncthing"
	}
	return ""
}

func (h *Cmd) addSyncthing(ctx context.Context, st *notes.Syncthing, env map[string]string, name string) error {
	dir := notes.HostPath(h.syncRoot(env), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	added, err := st.AddFolder(ctx, name, notes.FolderPath(name))
	if err != nil {
		return err
	}
	if added {
		h.UI.OK("%s syncs through Syncthing", name)
		h.Record("settings", "syncthing", h.Who(), fmt.Sprintf("Notes: %s added (Syncthing)", name))
	} else {
		h.UI.OK("%s was already in Syncthing", name)
	}
	user, password := env["SYNCTHING_GUI_USER"], env["SYNCTHING_GUI_PASSWORD"]
	if user == "" {
		user = "admin"
	}
	if password == "" || envfile.Placeholder.MatchString(password) {
		if password, err = envfile.NewSecret("SYNCTHING_GUI_PASSWORD"); err != nil {
			return err
		}
		if err := h.SetEnv("SYNCTHING_GUI_PASSWORD", password); err != nil {
			return err
		}
	}
	set, err := st.EnsureGUIPassword(ctx, user, password)
	if err != nil {
		return err
	}
	if set {
		h.UI.OK("Syncthing's page asks for a login (SYNCTHING_GUI_USER, SYNCTHING_GUI_PASSWORD in .env)")
	}
	if me, err := st.MyID(ctx); err == nil {
		h.UI.Printf("\nThis computer's device ID, for the iPad:\n  %s\n", me)
	}
	return nil
}

func (h *Cmd) addLiveSync(ctx context.Context, db *notes.CouchDB, env map[string]string, name, slug string) error {
	created, err := db.Create(ctx, name)
	if err != nil {
		return err
	}
	if created {
		h.UI.OK("%s has its database (%s)", name, notes.Database(name))
		h.Record("settings", "couchdb", h.Who(), fmt.Sprintf("Notes: %s added (LiveSync)", name))
	} else {
		h.UI.OK("%s already had its database", name)
	}
	if env[notes.PassphraseKey(slug)] == "" {
		p, err := envfile.NewSecret(notes.PassphraseKey(slug))
		if err != nil {
			return err
		}
		if err := h.SetEnv(notes.PassphraseKey(slug), p); err != nil {
			return err
		}
	}
	if !notes.ValidIDCode(env[notes.IDKey(slug)]) {
		code, err := notes.NewIDCode()
		if err != nil {
			return err
		}
		if err := h.SetEnv(notes.IDKey(slug), code); err != nil {
			return err
		}
	}
	h.UI.Printf("\nNext, in a terminal on this computer: homelab notes setup-uri %q\n", name)
	return nil
}
