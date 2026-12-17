// Package linkscmd is homelab links (cmd/homelab): how Decypharr's link
// files stand (internal/links). It only reads.
package linkscmd

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Cmd runs homelab links on a homelab.
type Cmd struct {
	*cli.Homelab
}

// Data is homelab links --json's data: whether the homelab runs Decypharr,
// and its links when it does (a versioned contract: add fields only).
type Data struct {
	Installed bool          `json:"installed"`
	Links     *links.Status `json:"links,omitempty"`
}

// Links is homelab links [--json]. Only the homelab's own Decypharr is
// asked: one started elsewhere isn't the homelab's to read.
func (h *Cmd) Links(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links")
	asJSON := fs.Bool("json", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	d, err := h.gather(ctx)
	if err != nil {
		return err
	}
	if *asJSON || h.UI.JSON {
		cli.Emit(h.UI, "links", d)
		return nil
	}
	if !d.Installed {
		h.UI.Println("Decypharr isn't running in the homelab.")
		return nil
	}
	st := d.Links
	if !st.Reached {
		h.UI.Warn("%s", st.Problem)
		return nil
	}
	rows := [][]string{
		{"Playing", strconv.Itoa(st.Playing)},
		{"Broken", strconv.Itoa(st.Broken)},
		{"Fetching again", strconv.Itoa(st.Refetching)},
		{"On their way", strconv.Itoa(st.Fetching)},
		{"Failed", strconv.Itoa(st.Failed)},
		{"Not checked yet", strconv.Itoa(st.Unchecked)},
	}
	h.UI.Table([]string{"Links", st.Words}, rows)
	switch {
	case !st.CheckOn:
		h.UI.Warn("Decypharr doesn't check its links: connect apps (homelab wire --apply) turns it on.")
	case st.CheckedAt != nil:
		h.UI.Info("Last checked %s.", st.CheckedAt.Local().Format("Mon Jan 2, 15:04"))
	}
	return nil
}

func (h *Cmd) gather(ctx context.Context) (Data, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return Data{}, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return Data{}, err
	}
	home, _ := os.UserHomeDir()
	env := h.EnvMap()
	a, ok := wiring.New(h.Catalog, containers, env, home).Apps["decypharr"]
	if !ok {
		return Data{Installed: false}, nil
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	st := links.Read(rctx, nil, a.URL, env["DECYPHARR_API_TOKEN"])
	return Data{Installed: true, Links: &st}, nil
}
