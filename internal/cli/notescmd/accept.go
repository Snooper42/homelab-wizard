package notescmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/notes"
)

// accept is homelab notes accept <device ID> [--apply]: a device that asked
// to connect to Syncthing (an iPad's Möbius Sync) is added and every vault
// is shared with it. The desktop app's Accept runs it; a phone or the web
// page has no Accept (it is not one of their calls).
func (h *Cmd) accept(ctx context.Context, args []string) error {
	fs := cli.NewFlags("notes accept")
	apply := cli.ApplyFlag(fs)
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("one device: homelab notes accept <device ID> (homelab notes status lists those waiting)")
	}
	id := strings.ToUpper(strings.TrimSpace(pos[0]))
	apps, err := h.running(ctx)
	if err != nil {
		return err
	}
	st, err := h.syncthing(apps)
	if err != nil {
		return err
	}
	pending, err := st.Pending(ctx)
	if err != nil {
		return err
	}
	var asked *notes.PendingDevice
	for i := range pending {
		if pending[i].ID == id {
			asked = &pending[i]
		}
	}
	if asked == nil {
		return notes.ErrNotPending
	}
	h.UI.Title("Accept " + orUnnamed(asked.Name))
	h.UI.Printf("  Device %s\n  Every vault shared with it\n", shortID(asked.ID))
	if err := h.GoAhead(*apply, "Go ahead?"); err != nil {
		return err
	}
	name, shared, err := st.AcceptDevice(ctx, id)
	if err != nil {
		return err
	}
	h.Record("settings", "syncthing", h.Who(), fmt.Sprintf("Notes: %s accepted", orUnnamed(name)))
	if len(shared) == 0 {
		h.UI.OK("%s added; no vault to share yet", orUnnamed(name))
		return nil
	}
	h.UI.OK("%s added, with %s", orUnnamed(name), strings.Join(shared, ", "))
	return nil
}
