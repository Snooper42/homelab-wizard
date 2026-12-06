package core

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/crash"
)

// crashSeen is the crash log, and the time in it, the person last waved
// away on Status, so the same crash is not shown again.
func crashSeen(root string) string { return filepath.Join(root, "scripts", "logs", "crash-seen") }

// LastCrash is the newest crash of the app, the menu bar item, or the
// background agent in the last two weeks that Status has not shown and
// been told to leave; nil when there is none.
func LastCrash(root string) *crash.Crash {
	c, ok := crash.Newest(filepath.Join(root, "scripts", "logs"))
	if !ok || time.Since(c.When) > 14*24*time.Hour {
		return nil
	}
	if seen, err := os.ReadFile(crashSeen(root)); err == nil && strings.TrimSpace(string(seen)) == c.When.Format(time.RFC3339) {
		return nil
	}
	return &c
}

// CrashSeen remembers that the newest crash was shown and waved away.
func CrashSeen(root string) error {
	c, ok := crash.Newest(filepath.Join(root, "scripts", "logs"))
	if !ok {
		return nil
	}
	return os.WriteFile(crashSeen(root), []byte(c.When.Format(time.RFC3339)+"\n"), 0o644)
}
