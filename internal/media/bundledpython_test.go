package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/kit"
)

// The app's own Python is the one Library runs on, before any on the computer: nothing to install, music included. One that
// doesn't start leaves the computer's own.
func TestLibraryRunsOnTheAppsOwnPython(t *testing.T) {
	const bundled, brew = "/Applications/Homelab Wizard.app/Contents/Resources/python/arm64/bin/Homelab Wizard Library", "/opt/homebrew/bin/python3"
	starts := true
	var there []string
	p := Probe{GOOS: "darwin", Bundled: func() string { return bundled },
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
		Stat: func(f string) (os.FileInfo, error) {
			if slices.Contains(there, filepath.ToSlash(f)) {
				return nil, nil
			}
			return nil, os.ErrNotExist
		},
		Output: func(_ context.Context, name string, _ ...string) (string, error) {
			switch {
			case name == bundled && starts:
				return "3.13\n", nil
			case name == brew:
				return "3.10\n", nil
			}
			return "", errors.New("no")
		}}
	row := func(id string) *Check {
		cs := Preflight(context.Background(), p, nil, "/Users/me")
		if i := slices.IndexFunc(cs, func(c Check) bool { return c.ID == id }); i >= 0 {
			return &cs[i]
		}
		return nil
	}
	// A Mac with no Python at all.
	if py, v := p.Python(context.Background()); !slices.Equal(py, []string{bundled}) || v != "3.13" {
		t.Errorf("the app's own: %q %q", py, v)
	}
	if c := row("python"); c == nil || !c.OK {
		t.Errorf("Python, with the app's own: %+v", c)
	}
	if c := row("music-python"); c != nil {
		t.Errorf("music asks for a Python the app has: %+v", c)
	}
	there = []string{brew}
	if py, _ := p.Python(context.Background()); !slices.Equal(py, []string{bundled}) {
		t.Errorf("beside the computer's own: %q", py)
	}
	starts = false
	if py, v := p.Python(context.Background()); !slices.Equal(py, []string{brew}) || v != "3.10" {
		t.Errorf("when it doesn't start: %q %q", py, v)
	}
}

// It is found from every program in the app, for this processor, and nowhere else.
func TestBundledPythonIsFoundInTheApp(t *testing.T) {
	old := kit.Executable
	t.Cleanup(func() { kit.Executable = old })
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dir, "Homelab Wizard.app")
	put := func(parts ...string) string {
		t.Helper()
		f := filepath.Join(append([]string{app, "Contents"}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return f
	}
	from := []string{put("MacOS", "homelab-wizard"), put("Library", "LoginItems", "Homelab Wizard Agent.app", "Contents", "MacOS", "homelab")}
	other := "arm64"
	if runtime.GOARCH == other {
		other = "amd64"
	}
	put("Resources", "python", other, "bin", "Homelab Wizard Library")
	kit.Executable = func() (string, error) { return from[0], nil }
	if got := BundledPython(); got != "" {
		t.Errorf("the other processor's Python: %q", got)
	}
	want := put("Resources", "python", runtime.GOARCH, "bin", "Homelab Wizard Library")
	for _, exe := range from {
		kit.Executable = func() (string, error) { return exe, nil }
		if got := BundledPython(); got != want {
			t.Errorf("from %s: %q", strings.TrimPrefix(exe, app), got)
		}
	}
	kit.Executable = func() (string, error) { return filepath.Join(dir, "homelab"), nil }
	if got := BundledPython(); got != "" {
		t.Errorf("outside the app: %q", got)
	}
}
