package mediacmd

import (
	"context"
	"errors"

	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/romm"
)

// tellRomm has RomM look again after a run that changed its folders.
func (h *Cmd) tellRomm(ctx context.Context, kind string, run media.Run, warn func(string)) {
	if !romm.Moved(kind, run) {
		return
	}
	romm.Owe(h.Root)
	if err := romm.Look(ctx, h.Root, h.EnvMap()); errors.Is(err, romm.ErrPairAgain) {
		warn(err.Error())
	}
}

// connectRomm is homelab media games connect.
func (h *Cmd) connectRomm(ctx context.Context) error {
	if err := romm.Pair(ctx, h.Root, h.EnvMap(), func(page string) { h.UI.Info("Approve Homelab Wizard in RomM: %s", page) }); err != nil {
		return err
	}
	h.UI.OK("RomM connected: it looks again by itself once games are filed")
	return nil
}
