package core

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// TrayDir is where the app and the background agent leave word about the menu bar item.
func TrayDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Homelab Wizard")
}

const (
	trayAtLogin  = "tray-at-login" // the app: start it at login
	trayWanted   = "tray-wanted"   // the app, opened: show it now
	trayStarting = "tray-starting" // the agent: it is coming up
)

// TrayAtLoginFile marks that the background agent starts the menu bar item
// (the tray icon on Windows) at login, so it needs no login item of its own.
func TrayAtLoginFile() string {
	if dir := TrayDir(); dir != "" {
		return filepath.Join(dir, trayAtLogin)
	}
	return ""
}

// TrayAtLoginAsked is whether the app left that mark.
func TrayAtLoginAsked() bool {
	_, err := os.Stat(TrayAtLoginFile())
	return err == nil
}

// AskForTray asks an agent that shows the menu bar item itself to show it,
// and says whether one took the request within wait. The Mac's app starts
// its own helper when none did.
func AskForTray(dir string, wait time.Duration) bool {
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	file := filepath.Join(dir, trayWanted)
	if os.WriteFile(file, nil, 0o644) != nil {
		return false
	}
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if _, err := os.Stat(file); os.IsNotExist(err) {
			return true
		}
	}
	// Taken back; gone already means it was taken just now.
	return os.Remove(file) != nil
}

// TrayGuard decides when the agent shows the menu bar item in its own
// process, and keeps the agent from depending on it: if the agent ended
// without a word while the item was coming up, it goes on without one.
type TrayGuard struct{ Dir string }

// Wait returns once the item is wanted: at login, or asked for by the app.
// It is false when the item is not to be shown in this process: its last
// start took the agent down with it, or ctx ended.
func (g TrayGuard) Wait(ctx context.Context, every time.Duration) bool {
	if g.Dir == "" {
		return false
	}
	at := func(name string) string { return filepath.Join(g.Dir, name) }
	if fi, err := os.Stat(at(trayStarting)); err == nil {
		// Kept as it is for a day: launchd starts a crashed agent again at once.
		if time.Since(fi.ModTime()) < 24*time.Hour {
			return false
		}
		_ = os.Remove(at(trayStarting))
	}
	for {
		_, login := os.Stat(at(trayAtLogin))
		asked := os.Remove(at(trayWanted))
		if login == nil || asked == nil {
			return os.WriteFile(at(trayStarting), nil, 0o644) == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(every):
		}
	}
}

// Taken goes on taking the app's requests while the item is shown.
func (g TrayGuard) Taken(ctx context.Context, every time.Duration) {
	for {
		_ = os.Remove(filepath.Join(g.Dir, trayWanted))
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// Done says the item came up well, or its process ended as it should.
func (g TrayGuard) Done() { _ = os.Remove(filepath.Join(g.Dir, trayStarting)) }
