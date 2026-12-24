package dropin

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// KeyName is where the key pasted for Immich is kept, in .env.
const KeyName = "IMMICH_API_KEY"

// Names are the apps as people know them.
var Names = map[string]string{Paperless: "Paperless-ngx", Immich: "Immich", Library: "Library"}

// NeedsKey is whether Immich has given no key yet.
func NeedsKey(root string) bool { return core.Env(root)[KeyName] == "" }

// ForHomelab is where each app of the homelab at root takes files:
// Paperless's consume folder as its compose file has it, Immich at immichURL
// with its key.
func ForHomelab(root, immichURL string) (Sender, error) {
	env := core.Env(root)
	s := Sender{ImmichURL: immichURL, ImmichKey: env[KeyName]}
	c, err := core.Catalog(root)
	if err != nil {
		return s, err
	}
	if p, ok := c.Get(Paperless); ok {
		home, _ := os.UserHomeDir()
		for _, v := range p.Volumes {
			if r, err := v.Resolve(compose.MapLookup(maps.Clone(env)), p.File.Dir, home); err == nil && r.Bind && filepath.Base(v.Target) == "consume" {
				s.Consume = r.Source
			}
		}
	}
	return s, nil
}

// KeepKey keeps the key pasted for Immich in .env, once Immich has taken it.
func KeepKey(ctx context.Context, root, immichURL, pasted string) error {
	if immichURL == "" {
		return errors.New("Immich isn't running")
	}
	key, err := Sender{ImmichURL: immichURL}.CheckKey(ctx, pasted)
	if err != nil {
		return err
	}
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return err
	}
	env.Set(KeyName, key)
	return env.Save()
}
