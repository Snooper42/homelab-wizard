package core

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/playing"
)

// Playing is how many people play something from an app now, 0 too when it can't say.
func Playing(ctx context.Context, root, app string) int {
	if !playing.Knows(app) {
		return 0
	}
	n, _ := playing.Count(ctx, Env(root), app)
	return n
}
