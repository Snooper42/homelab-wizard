package kit

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The Python that ships in the Mac app is looked for from the outermost app, whichever of its programs runs, and through
// the link a terminal uses. A program outside any app has none.
func TestAppIsTheOutermostOne(t *testing.T) {
	was := Executable
	t.Cleanup(func() { Executable = was })
	// The temp folder itself is behind a link on a Mac.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(root, "Homelab Wizard.app")
	window := filepath.Join(app, "Contents", "MacOS", "homelab-wizard")
	agent := filepath.Join(app, "Contents", "Library", "LoginItems", "Homelab Wizard Agent.app", "Contents", "MacOS", "homelab")
	plain := filepath.Join(root, "bin", "homelab")
	for _, p := range []string{window, agent, plain} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := map[string]string{window: app, agent: app, plain: ""}
	if runtime.GOOS != "windows" { // a link needs a right there that an account may not have
		link := filepath.Join(root, "bin", "linked")
		if err := os.Symlink(agent, link); err != nil {
			t.Fatal(err)
		}
		at[link] = app
	}
	for exe, want := range at {
		Executable = func() (string, error) { return exe, nil }
		if got := App(); got != want {
			t.Errorf("from %s: %q, want %q", exe, got, want)
		}
	}
	Executable = func() (string, error) { return "", errors.New("no path") }
	if got := App(); got != "" {
		t.Errorf("a program that can't say where it is: %q", got)
	}
}
