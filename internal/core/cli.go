package core

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// CLI is how the app runs a homelab command: the repository's launcher,
// which builds the CLI when its sources changed, or, in a folder the app
// made or on a machine without Go, the CLI that ships with the app.
func CLI(root string, args ...string) *exec.Cmd {
	return CLIContext(context.Background(), root, args...)
}

// CLIContext is CLI with a context that stops the command when it ends.
func CLIContext(ctx context.Context, root string, args ...string) *exec.Cmd {
	args = append(args, "--no-color")
	launcher := filepath.Join(root, "homelab")
	if goos == "windows" {
		launcher += ".cmd"
	}
	// A folder the app made runs the CLI the app ships, which matches it;
	// a checkout with Go builds its own, so it matches the checkout.
	_, made := kit.Installed(root)
	_, noLauncher := os.Stat(launcher) // no folder yet: Setup's first steps
	if _, err := exec.LookPath("go"); err != nil || made || noLauncher != nil {
		if bundled := bundledCLI(); bundled != "" {
			launcher, args = bundled, append([]string{"--root", root}, args...)
		}
	}
	c := procattr.Hide(exec.CommandContext(ctx, launcher, args...))
	c.Dir = root
	return c
}

// bundledCLI is the homelab CLI shipped with the app: in the bundle's
// Helpers folder on macOS, next to the app elsewhere. "" when there is none.
func bundledCLI() string {
	exe, err := executable()
	if err != nil {
		return ""
	}
	name := "homelab"
	if goos == "windows" {
		name += ".exe"
	}
	dir := filepath.Dir(exe)
	for _, p := range []string{filepath.Join(dir, "..", "Helpers", name), filepath.Join(dir, name)} {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && p != exe {
			return p
		}
	}
	return ""
}

// JobsCLIBehind reports a homelab folder the app made whose scheduled jobs
// run a copy of the CLI that is not the one this app ships: bin/homelab,
// copied there by schedule install when the app's own lives where it goes
// away (inside an AppImage). The app replaced itself with a newer build,
// the copy stayed, and the jobs would run the previous release's CLI until
// schedule install copies it again.
func JobsCLIBehind(root string) bool {
	if _, made := kit.Installed(root); !made {
		return false
	}
	bundled := bundledCLI()
	if bundled == "" {
		return false
	}
	copied := filepath.Join(root, "bin", filepath.Base(bundled))
	a, err := os.Stat(copied)
	if err != nil {
		return false
	}
	b, err := os.Stat(bundled)
	if err != nil {
		return false
	}
	if a.Size() != b.Size() {
		return true
	}
	x, err1 := os.ReadFile(copied)
	y, err2 := os.ReadFile(bundled)
	return err1 == nil && err2 == nil && !bytes.Equal(x, y)
}

// FixPath adds the folders docker, its credential helpers, and Go live in
// to PATH. An app opened from Finder gets only /usr/bin:/bin:/usr/sbin:/sbin,
// where image pulls fail ("docker-credential-osxkeychain not found").
func FixPath() {
	home, _ := os.UserHomeDir()
	extra := host.Current().JobPath(home)
	if goos == "darwin" {
		extra += ":/usr/local/go/bin" // Docker Desktop's folders are JobPath's
	}
	if extra == "" {
		return
	}
	have := filepath.SplitList(os.Getenv("PATH"))
	dirs := slices.Clone(have)
	for _, d := range filepath.SplitList(extra) {
		if !slices.Contains(have, d) {
			dirs = append(dirs, d)
		}
	}
	_ = os.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
}
