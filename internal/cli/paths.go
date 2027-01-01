package cli

import (
	"os"
	"path/filepath"
	"strings"
)

func (h *Homelab) StagingDir(parts ...string) string {
	return filepath.Join(append([]string{h.Root, "recovery-staging"}, parts...)...)
}

// NightDir is where the check of a night brings that night back to, for as
// long as it takes: one folder for each app.
func NightDir(root string) string { return filepath.Join(root, "recovery-staging", "night") }

func (h *Homelab) LogsDir() string { return filepath.Join(h.Root, "scripts", "logs") }

// MakeLogsDir makes scripts/logs this account's only (0700), tightening one
// an older version made 0755: the jobs' logs and crash notes are the
// household's diagnostics, not for another account on the computer.
func (h *Homelab) MakeLogsDir() error {
	if err := os.MkdirAll(h.LogsDir(), 0o700); err != nil {
		return err
	}
	// Best effort: a folder another account owns (made with sudo) can't be
	// changed, and the jobs still write their logs.
	_ = os.Chmod(h.LogsDir(), 0o700)
	return nil
}

// Rel names a path for people: inside the homelab, as a repository path
// (forward slashes on every system); outside it, as the system writes it.
func (h *Homelab) Rel(p string) string {
	if r, err := filepath.Rel(h.Root, p); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(r)
	}
	return p
}
