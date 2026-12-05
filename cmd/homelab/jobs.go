package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func (h *homelab) stagingDir(parts ...string) string {
	return filepath.Join(append([]string{h.root, "recovery-staging"}, parts...)...)
}

func (h *homelab) logsDir() string { return filepath.Join(h.root, "scripts", "logs") }

// makeLogsDir makes scripts/logs this account's only (0700), tightening one
// an older version made 0755: the jobs' logs and crash notes are the
// household's diagnostics, not for another account on the computer.
func (h *homelab) makeLogsDir() error {
	if err := os.MkdirAll(h.logsDir(), 0o700); err != nil {
		return err
	}
	// Best effort: a folder another account owns (made with sudo) can't be
	// changed, and the jobs still write their logs.
	_ = os.Chmod(h.logsDir(), 0o700)
	return nil
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n/1024)
}

// rel names a path for people: inside the homelab, as a repository path
// (forward slashes on every system); outside it, as the system writes it.
func (h *homelab) rel(p string) string {
	if r, err := filepath.Rel(h.root, p); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(r)
	}
	return p
}

// dockerUsage is what the engine keeps on disk, for people: "images 24.1GB
// (12.3GB unused), build cache 1.1GB (1.1GB unused)".
func dockerUsage(us []docker.Usage) string {
	var parts []string
	for _, u := range us {
		if u.Size == "" || u.Size == "0B" {
			continue
		}
		part := strings.ToLower(u.Type) + " " + u.Size
		if unused := u.Unused(); unused != "" && unused != "0B" {
			part += " (" + unused + " unused)"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "nothing yet"
	}
	return strings.Join(parts, ", ")
}
