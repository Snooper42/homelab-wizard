package notescmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/notes"
)

// SetupImage runs LiveSync's own Setup URI generator (config/couchdb/setup-uri,
// from obsidian-livesync 1.0.54): the URI is made by LiveSync's library, not
// a copy of it here.
const SetupImage = "denoland/deno:2.9.8"

// setupVars are what the generator reads, passed to the container by name
// only, so no value is ever on a command line.
var setupVars = []string{"LIVESYNC_HOST", "LIVESYNC_DB", "LIVESYNC_USER", "LIVESYNC_PASS", "LIVESYNC_PASSPHRASE", "id_recovery_code"}

// errNotTerminal: the Setup URI holds CouchDB's login and the vault's
// passphrase, so it is printed only to a person at this Mac's Terminal,
// never to a page, a job's log, a phone or --json.
var errNotTerminal = errors.New("the Setup URI is shown only in this Mac's Terminal: open Terminal and run homelab notes setup-uri there")

// setupURI is homelab notes setup-uri <Vault>: the encrypted Setup URI that
// sets up LiveSync on a device, and the passphrase that opens it.
func (h *Cmd) setupURI(ctx context.Context, args []string) error {
	fs := cli.NewFlags("notes setup-uri")
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New(`one vault: homelab notes setup-uri "My Vault"`)
	}
	if h.UI.JSON || !StdoutIsTerminal() {
		return errNotTerminal
	}
	name := pos[0]
	if err := notes.CheckName(name); err != nil {
		return err
	}
	env := h.EnvMap()
	slug := notes.Slug(name)
	passphrase, code := env[notes.PassphraseKey(slug)], env[notes.IDKey(slug)]
	notAdded := fmt.Errorf("%s isn't set up for LiveSync: homelab notes add %q --via livesync --apply", name, name)
	if passphrase == "" || !notes.ValidIDCode(code) {
		return notAdded
	}
	apps, err := h.running(ctx)
	if err != nil {
		return err
	}
	db, err := h.couchdb(apps, env)
	if err != nil {
		return err
	}
	if !db.Has(ctx, name) {
		return notAdded
	}
	address := h.couchAddress(env)
	if address == "" {
		return errors.New("the iPad reaches CouchDB through the tailnet, which isn't set up: homelab tailnet setup")
	}
	dir := filepath.Join(h.Root, "config", "couchdb", "setup-uri")
	if _, err := os.Stat(filepath.Join(dir, "generate_setup_uri.ts")); err != nil {
		return fmt.Errorf("LiveSync's generator is missing (%s): homelab upgrade puts it back", h.Rel(dir))
	}
	values := map[string]string{
		"LIVESYNC_HOST":       address,
		"LIVESYNC_DB":         notes.Database(name),
		"LIVESYNC_USER":       db.User,
		"LIVESYNC_PASS":       db.Password,
		"LIVESYNC_PASSPHRASE": passphrase,
		"id_recovery_code":    code,
	}
	for _, k := range setupVars {
		if err := os.Setenv(k, values[k]); err != nil {
			return err
		}
	}
	defer func() {
		for _, k := range setupVars {
			_ = os.Unsetenv(k)
		}
	}()
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	var argv []string
	for _, k := range setupVars {
		argv = append(argv, "-e", k)
	}
	argv = append(argv, "-v", dir+":/setup:ro", SetupImage, "run", "--allow-env", "/setup/generate_setup_uri.ts")
	if err := client.RunTo(ctx, h.UI.Out, argv...); err != nil {
		return fmt.Errorf("LiveSync's generator: %w", err)
	}
	h.UI.Printf("\nOn the iPad: Obsidian › LiveSync › Use the copied setup URI, then the passphrase above.\n")
	return nil
}
