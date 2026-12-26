package maccheck

import (
	"context"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/host"
)

// memoryEvery is how often a reading that isn't ready is asked for again.
const memoryEvery = 200 * time.Millisecond

// WholeMemory is what the whole homelab takes, in bytes, as Analytics says it. The first reading is made behind the
// answer, so it is asked for again until wait is over. False where there is none, or where a part of it couldn't be
// read: the sum would then say less than it takes.
func WholeMemory(ctx context.Context, read func() *host.Footprint, wait time.Duration) (uint64, bool) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		if f := read(); f != nil {
			sum := f.Engine.Bytes
			for _, p := range f.Parts {
				sum += p.Bytes
			}
			return sum, len(f.Unread) == 0
		}
		select {
		case <-ctx.Done():
			return 0, false
		case <-time.After(memoryEvery):
		}
	}
}
