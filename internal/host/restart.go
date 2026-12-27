package host

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// closing is how OrbStack is stopped and opened again; tests replace it.
var closing = struct {
	run   func(ctx context.Context, name string, args ...string) error
	pause time.Duration
}{
	run: func(ctx context.Context, name string, args ...string) error {
		return exec.CommandContext(ctx, name, args...).Run()
	}, // #nosec G204 -- fixed tools and arguments
	pause: 2 * time.Second,
}

// CanRestartRuntime is whether RestartRuntime works here: OrbStack on a Mac.
func CanRestartRuntime(p Profile) bool { return p.OS == "darwin" }

// RestartRuntime quits OrbStack, its machine with it, and opens it again. Once it has begun to stop it, it opens it
// whatever happens to ctx: a homelab left stopped is worse than the trouble it was restarted for.
func RestartRuntime(ctx context.Context, p Profile) error {
	if !CanRestartRuntime(p) {
		return errors.New(p.Runtime + " can't be restarted from here")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	// Its machine first, so every app ends as it should; the app alone, quit, can leave the machine running.
	stop, cancel := context.WithTimeout(ctx, 3*time.Minute)
	stopped := closing.run(stop, orbctl(p), "stop")
	cancel()
	_ = closing.run(ctx, "/usr/bin/pkill", "-x", p.RuntimeApp) // fails when it is gone already
	for range 15 {
		if closing.run(ctx, "/usr/bin/pgrep", "-x", p.RuntimeApp) != nil {
			break
		}
		time.Sleep(closing.pause)
	}
	// macOS refuses to open an app still on its way out.
	var err error
	for range 5 {
		if err = closing.run(ctx, "/usr/bin/open", "-g", "-a", p.RuntimeApp); err == nil {
			break
		}
		time.Sleep(closing.pause)
	}
	if err != nil {
		return errors.New(p.Runtime + " didn't open again: open it on the Mac")
	}
	if stopped != nil {
		return errors.New(p.Runtime + " didn't stop: quit it on the Mac and open it again")
	}
	return nil
}

// orbctl is OrbStack's own command, which an app opened from the Finder has no path to.
func orbctl(p Profile) string {
	if f, err := exec.LookPath("orbctl"); err == nil {
		return f
	}
	home, _ := os.UserHomeDir()
	for _, f := range []string{filepath.Join(home, ".orbstack", "bin", "orbctl"), "/usr/local/bin/orbctl", "/opt/homebrew/bin/orbctl"} {
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return "/Applications/" + p.RuntimeApp + ".app/Contents/MacOS/bin/orbctl"
}
