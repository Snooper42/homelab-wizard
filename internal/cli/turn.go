package cli

import (
	"context"
	"os"

	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// TakeTurn waits for this command's turn, once; it is held until the
// command ends (run releases it).
func (h *Homelab) TakeTurn(ctx context.Context) error {
	if h.TurnHeld != nil {
		return nil
	}
	release, err := turn.Take(ctx, h.Root, h.TurnAs, func(ahead turn.Ticket) {
		h.UI.Info("Waiting for “%s” to finish first…", ahead.What)
	})
	if err != nil {
		return err
	}
	h.TurnHeld = release
	return nil
}

// JobRunning reports whether another job has the turn. What runs by
// itself (the watchdog's restarts, the battery saver, the stop timer, a
// drive coming back) leaves the apps to that job, and looks again later;
// one run by the job itself has its turn.
func (h *Homelab) JobRunning() bool {
	_, busy := turn.First(h.Root)
	return busy && os.Getenv(turn.Env) == ""
}

// ReleaseTurn gives the turn up, if this command took it.
func (h *Homelab) ReleaseTurn() {
	if h.TurnHeld != nil {
		h.TurnHeld()
		h.TurnHeld = nil
	}
}
