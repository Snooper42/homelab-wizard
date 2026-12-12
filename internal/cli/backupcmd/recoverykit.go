package backupcmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/recovery"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// KitFile is the printable recovery kit in the homelab folder.
const KitFile = "recovery-kit.html"

// backupHolds says, per Duplicati job folder, what the job keeps.
var backupHolds = map[string]string{ // #nosec G101 -- descriptions of backup jobs, no credentials
	"photos":         "Immich's photos and videos",
	"databases":      "a dump of every database",
	"secrets":        ".env, with every password and key",
	"appdata":        "the apps' settings and data (data/appdata)",
	"stack-data":     "the stacks' own data (appdata)",
	"infrastructure": "the stacks folder, your own apps included",
	"jellyfin":       "Jellyfin's library data",
	"calibre":        "the books",
	"files":          "the synced Files (SYNC_ROOT)",
}

// RecoveryKit writes the printable recovery kit: where the backups and
// the passphrases are (never the passphrases), and how to restore.
func (h *Cmd) RecoveryKit(ctx context.Context, args []string) error {
	fs := cli.NewFlags("recovery-kit")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	env := h.EnvMap()
	k := recovery.Kit{Made: time.Now(), Machine: h.Host.Name, Root: h.Root, Destination: env["BACKUP_DESTINATION"], Domain: env["HOMELAB_DOMAIN"], TailnetHost: env["TAILSCALE_HOST"]}
	if h.Host.Machine != "" {
		k.Machine += " · " + h.Host.Machine
	}
	if c, err := upgrade.Inspect(ctx, h.Root, false); err == nil && !c.Kit {
		k.Repository = c.Web
	}
	for _, j := range duplicati.HomelabJobs {
		k.Jobs = append(k.Jobs, recovery.Job{Name: j.Name, Holds: backupHolds[j.Folder]})
	}
	if client, err := h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			report := detect.Analyze(h.Catalog, containers)
			for _, a := range h.Catalog.Apps {
				if st, _ := report.State(a.ID); st == detect.Running && !a.Internal() {
					k.Apps = append(k.Apps, a.Name())
				}
			}
		}
	}
	if list, err := people.Load(people.Path(h.Root)); err == nil {
		for _, p := range list {
			if p.Active() {
				k.People = append(k.People, p.Name)
			}
		}
	}
	var b bytes.Buffer
	if err := recovery.Render(&b, k); err != nil {
		return err
	}
	path := filepath.Join(h.Root, KitFile)
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		return err
	}
	h.UI.OK("the recovery kit: %s", path)
	h.UI.Printf("  %s\n", h.UI.Dim("Open it, print it, write the Secrets passphrase on it by hand, and keep it with your important papers."))
	return nil
}
