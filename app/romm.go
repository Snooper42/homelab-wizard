package main

import (
	"context"
	"sync"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/romm"
)

// rommWait ends the wait for the last Connect: pressed again, only the newest page counts.
var rommWait struct {
	mu   sync.Mutex
	stop context.CancelFunc
}

// TidyConnectRomm is Library › Games' Connect RomM: RomM's own page opens to be told yes, and Library's state is
// answered once it was (or an error once it said no, or nobody answered). Only at the computer (companion.OnlyOnHost).
func (a *App) TidyConnectRomm() (library.TidyUp, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rommWait.mu.Lock()
	if rommWait.stop != nil {
		rommWait.stop()
	}
	rommWait.stop = cancel
	rommWait.mu.Unlock()
	if err := romm.Pair(ctx, a.root, core.Env(a.root), func(page string) { openURL(a.ctx, page) }); err != nil {
		return library.TidyUp{}, err
	}
	return a.TidyUp()
}
