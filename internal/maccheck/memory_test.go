package maccheck

import (
	"context"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/host"
)

// The whole homelab's memory is the engine and every other part added up, waited for while the first reading is made,
// and never told short.
func TestWholeMemory(t *testing.T) {
	whole := &host.Footprint{Engine: host.FootprintPart{Bytes: 5}, Parts: []host.FootprintPart{{Bytes: 2}, {Bytes: 1}}}
	short := &host.Footprint{Engine: host.FootprintPart{Bytes: 5}, Unread: []string{"Jellyfin"}}
	for _, c := range []struct {
		name  string
		after int // readings that aren't ready yet
		is    *host.Footprint
		wait  time.Duration
		want  uint64
		ok    bool
	}{
		{"there at once", 0, whole, 0, 8, true},
		{"ready the third time", 2, whole, time.Minute, 8, true},
		{"a part unread", 0, short, time.Minute, 5, false},
		{"never there", 1 << 30, nil, 0, 0, false},
	} {
		asked := 0
		got, ok := WholeMemory(context.Background(), func() *host.Footprint {
			if asked++; asked <= c.after {
				return nil
			}
			return c.is
		}, c.wait)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: %d %v, want %d %v", c.name, got, ok, c.want, c.ok)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := WholeMemory(ctx, func() *host.Footprint { return nil }, time.Hour); ok {
		t.Error("stopped, and it said a figure")
	}
}
