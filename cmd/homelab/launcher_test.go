//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// launch is a homelab folder with the real ./homelab in it and stand-ins
// for go, node and npm, each writing its call to a list. The stand-in go
// "builds" a CLI that says which page it was built with.
type launch struct {
	t     *testing.T
	root  string
	tools string
	path  string
	calls string
}

func newLaunch(t *testing.T) *launch {
	t.Helper()
	l := &launch{t: t, root: t.TempDir(), tools: t.TempDir(), calls: filepath.Join(t.TempDir(), "calls")}
	script, err := os.ReadFile(filepath.Join(clitest.RepoDir(), "homelab"))
	if err != nil {
		t.Fatal(err)
	}
	l.file("homelab", string(script), 0o755)
	for _, f := range []string{"cmd/homelab/main.go", "internal/x.go", "mobile/x.go", "go.mod", "go.sum", "web/src/app.ts", "web/build.mjs", "web/styles.mjs", "package-lock.json"} {
		l.file(f, "x", 0o644)
	}
	l.file("VERSION", "1.2.3\n", 0o644)
	// Only these on PATH, so the machine's own go and node never run.
	for _, name := range []string{"bash", "cat", "dirname", "find", "git", "grep", "head", "mkdir", "touch", "tr"} {
		p, err := exec.LookPath(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := os.Symlink(p, filepath.Join(l.tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	l.path = l.tools
	l.tool("go", `[ "$1" = env ] && { echo /nowhere; exit; }
echo "go $GOOS" >>"$CALLS"
while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
[ "$GOOS" = js ] && exit 0
mkdir -p "$(dirname "$out")"
printf '#!/bin/sh\necho "built with %s: $*"\n' "$(cat web/dist/app.js)" >"$out"
chmod +x "$out"`)
	chmod, _ := exec.LookPath("chmod")
	_ = os.Symlink(chmod, filepath.Join(l.tools, "chmod"))
	return l
}

func (l *launch) withNode() {
	l.tool("npm", `echo "npm $1" >>"$CALLS"; mkdir -p node_modules/esbuild; touch node_modules/.package-lock.json`)
	l.tool("node", `echo "node $1" >>"$CALLS"; [ -f broken ] && exit 1; mkdir -p web/dist; cat web/src/app.ts >web/dist/app.js; echo css >web/dist/style.css`)
}

func (l *launch) file(name, data string, mode os.FileMode) {
	l.t.Helper()
	p := filepath.Join(l.root, name)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(data), mode); err != nil {
		l.t.Fatal(err)
	}
}

func (l *launch) tool(name, body string) {
	l.t.Helper()
	if err := os.WriteFile(filepath.Join(l.tools, name), []byte("#!"+filepath.Join(l.tools, "bash")+"\n"+body+"\n"), 0o755); err != nil {
		l.t.Fatal(err)
	}
}

// run is ./homelab status: what it printed, what it called, and whether it worked.
func (l *launch) run() (out, calls string, ok bool) {
	l.t.Helper()
	_ = os.Remove(l.calls)
	c := exec.Command(filepath.Join(l.tools, "bash"), filepath.Join(l.root, "homelab"), "status")
	c.Env = []string{"PATH=" + l.path, "HOME=" + l.tools, "CALLS=" + l.calls, "HOMELAB_TOOL_DIRS="}
	b, err := c.CombinedOutput()
	list, _ := os.ReadFile(l.calls)
	return string(b), string(list), err == nil
}

// later gives a file a time after everything built so far, as a pull does.
func (l *launch) later(name string) {
	l.t.Helper()
	at := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(l.root, name), at, at); err != nil {
		l.t.Fatal(err)
	}
}

// The page isn't in git, so a fresh checkout, or one whose pull took the
// committed page away, builds it before the CLI that carries it, and again
// only once web/src changes.
func TestTheLauncherBuildsThePageFirst(t *testing.T) {
	l := newLaunch(t)
	l.withNode()
	l.file("web/src/app.ts", "page one", 0o644)
	out, calls, ok := l.run()
	if !ok || !strings.Contains(out, "built with page one: --root "+l.root+" status") {
		t.Fatalf("a fresh checkout: %v\n%s", ok, out)
	}
	if want := "npm ci\nnode web/build.mjs\ngo js\ngo \n"; calls != want {
		t.Fatalf("called:\n%swant:\n%s", calls, want)
	}
	if _, calls, _ := l.run(); calls != "" {
		t.Errorf("nothing changed, yet it called:\n%s", calls)
	}

	l.file("web/src/app.ts", "page two", 0o644)
	l.later("web/src/app.ts")
	out, calls, ok = l.run()
	if !ok || !strings.Contains(out, "built with page two") || strings.Contains(calls, "npm") {
		t.Errorf("a pull that changed the page: %v\n%s\n%s", ok, out, calls)
	}
}

// Without Node, or when the page doesn't build, no CLI is built with a
// blank page: it stops and says what to install.
func TestTheLauncherNeverBuildsABlankPage(t *testing.T) {
	if _, err := os.Stat("/usr/bin/homelab"); err == nil {
		t.Skip("this machine has the packaged CLI, which would run instead")
	}
	l := newLaunch(t)
	out, calls, ok := l.run()
	if ok || !strings.Contains(out, "brew install node") || calls != "" {
		t.Errorf("no Node: %v\n%s\n%s", ok, out, calls)
	}
	l.withNode()
	l.file("broken", "", 0o644)
	out, calls, ok = l.run()
	if ok || !strings.Contains(out, "pages didn't build") || strings.Contains(calls, "go ") {
		t.Errorf("a page that doesn't build: %v\n%s\n%s", ok, out, calls)
	}

	// With the desktop app installed, its CLI does the job.
	shipped := filepath.Join(l.tools, "Applications", "Homelab Wizard.app", "Contents", "Helpers")
	_ = os.MkdirAll(shipped, 0o755)
	if err := os.WriteFile(filepath.Join(shipped, "homelab"), []byte("#!"+filepath.Join(l.tools, "bash")+"\necho \"shipped: $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, _, ok = l.run(); !ok || !strings.Contains(out, "shipped: --root "+l.root+" status") {
		t.Errorf("the app's CLI: %v\n%s", ok, out)
	}
}

// A folder the app made comes with the page built, and its files' times
// mean nothing, so Go alone builds the CLI there.
func TestTheLauncherKeepsAKitsPage(t *testing.T) {
	l := newLaunch(t)
	l.file("web/dist/app.js", "the kit's page", 0o644)
	l.file("web/dist/style.css", "css", 0o644)
	l.file(".homelab-kit.json", "{}", 0o644)
	l.later("web/src/app.ts")
	if out, calls, ok := l.run(); !ok || !strings.Contains(out, "built with the kit's page") || strings.Contains(calls, "node") {
		t.Errorf("a folder the app made: %v\n%s\n%s", ok, out, calls)
	}
}
