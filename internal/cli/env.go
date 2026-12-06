package cli

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// EnvMap is .env layered over .env.example, so settings missing from an
// older .env still have their defaults.
func (h *Homelab) EnvMap() map[string]string {
	out := map[string]string{}
	for _, path := range []string{filepath.Join(h.Root, ".env.example"), h.EnvFile} {
		if env, err := envfile.Load(path); err == nil {
			for k, v := range env.Map() {
				out[k] = v
			}
		}
	}
	return out
}

// SetEnv writes one setting to .env.
func (h *Homelab) SetEnv(key, value string) error {
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	if !f.Exists() {
		return errors.New(".env does not exist yet: homelab up makes it")
	}
	f.Set(key, value)
	return f.Save()
}

// SplitList is a comma-separated list from .env, nil for an empty one.
func SplitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}
