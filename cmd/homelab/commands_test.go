package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appicon"
	"github.com/Snooper42/homelab-wizard/internal/board"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/carecmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/servicelogo"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
	usagehistory "github.com/Snooper42/homelab-wizard/internal/usage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// gitRepo makes root a git checkout of origin (a bare repository) with one
// commit, and returns a clone to push newer commits from.
func gitRepo(t *testing.T, root string) (git func(dir string, args ...string), dev string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	git = func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	origin, dev := filepath.Join(t.TempDir(), "origin.git"), filepath.Join(t.TempDir(), "dev")
	git(root, "init", "--bare", "-b", "main", origin)
	git(root, "init", "-q", "-b", "main")
	git(root, "add", "compose.yaml", "VERSION")
	git(root, "commit", "-q", "-m", "First")
	git(root, "remote", "add", "origin", origin)
	git(root, "push", "-q", "-u", "origin", "main")
	git(root, "clone", "-q", origin, dev)
	return git, dev
}

// released makes the checkout at root fetch from a GitHub address (git
// rewrites it to the local origin), and its releases' build provenance
// name the commits their tags point at there (item 79).
func released(t *testing.T, root string) {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "config", "--get", "remote.origin.url").Output()
	if err != nil {
		t.Fatal(err)
	}
	origin := strings.TrimSpace(string(out))
	const web = "https://github.com/owner/homelab"
	for _, args := range [][]string{{"remote", "set-url", "origin", web}, {"config", "url." + origin + ".insteadOf", web}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	saved := upgrade.ReleaseCommit
	upgrade.ReleaseCommit = func(_ context.Context, repo, tag string) (string, error) {
		if repo != "owner/homelab" {
			return "", fmt.Errorf("asked about %s", repo)
		}
		out, err := exec.Command("git", "-C", origin, "rev-parse", "--verify", "-q", tag+"^{commit}").Output()
		if err != nil {
			return "", fmt.Errorf("GitHub has no release %s", tag)
		}
		return strings.TrimSpace(string(out)), nil
	}
	t.Cleanup(func() { upgrade.ReleaseCommit = saved })
}

// An upgrade with --apply takes the new commit and runs the new version's
// migrate and up; --back returns to where it was.
func TestUpgradeAppliesThenGoesBack(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t)
	git, dev := gitRepo(t, root)
	os.MkdirAll(filepath.Join(dev, "docs"), 0o755)
	os.WriteFile(filepath.Join(dev, "docs", "New.md"), []byte("# New\n"), 0o644)
	git(dev, "add", ".")
	git(dev, "commit", "-q", "-m", "Docs: a new page (#12)")
	git(dev, "tag", "v0.17.1")
	git(dev, "push", "-q", "origin", "main", "--tags")
	released(t, root)

	// The apps do not start on the new files (OrbStack quit, the disk
	// full): the next upgrade finishes it, and is not "up to date".
	t.Setenv("FAKE_FAILS", "up --detach")
	out, code := homelabCmd(t, root, "", "upgrade", "--apply")
	if code == 0 || !strings.Contains(out, "the files are updated; homelab upgrade carries on from here") {
		t.Fatalf("an up that fails (exit %d):\n%s", code, out)
	}
	t.Setenv("FAKE_FAILS", "")
	if out, _ := homelabCmd(t, root, "", "upgrade"); !strings.Contains(out, "stopped before the apps started") || strings.Contains(out, "up to date") {
		t.Fatalf("after an up that failed:\n%s", out)
	}
	before := len(clitest.ReadCalls(t, calls))
	if out, code := homelabCmd(t, root, "", "upgrade", "--apply"); code != 0 {
		t.Fatalf("finishing the upgrade (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls)[before:]; !strings.Contains(log, "up --detach") {
		t.Fatalf("finishing did not start the apps:\n%s", log)
	}
	if out, code := homelabCmd(t, root, "", "upgrade"); code != 0 || !strings.Contains(out, "up to date with v0.17.1") {
		t.Fatalf("once finished (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "upgrade", "--back", "--apply"); code != 0 {
		t.Fatalf("going back (exit %d):\n%s", code, out)
	}

	out, code = homelabCmd(t, root, "", "upgrade", "--apply")
	if code != 0 || !strings.Contains(out, "now at v0.17.1") || !strings.Contains(out, "checked to come from the project's own release build") {
		t.Fatalf("upgrade --apply (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "New.md")); err != nil {
		t.Fatal("the new commit's file is not there")
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach") {
		t.Fatalf("the new version's up did not run:\n%s", log)
	}
	out, code = homelabCmd(t, root, "", "upgrade")
	if code != 0 || !strings.Contains(out, "up to date with v0.17.1") {
		t.Fatalf("after the upgrade (exit %d):\n%s", code, out)
	}

	out, code = homelabCmd(t, root, "", "upgrade", "--back", "--apply")
	if code != 0 || !strings.Contains(out, "back at") {
		t.Fatalf("upgrade --back (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "New.md")); err == nil {
		t.Fatal("still on the new commit after going back")
	}
}

func TestUpgradeBackWithNothingToGoBackTo(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "upgrade", "--back"); code == 0 || !strings.Contains(out, "no earlier version") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestKitCommand(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	git, _ := gitRepo(t, root)
	if out, code := homelabCmd(t, root, "", "kit"); code != 0 || !strings.Contains(out, "is a git checkout") {
		t.Fatalf("kit in a checkout (exit %d):\n%s", code, out)
	}
	v1 := filepath.Join(t.TempDir(), kit.FileName)
	if out, code := homelabCmd(t, root, "", "kit", "pack", "-o", v1, "--commit", "aaaaaaaaaa1"); code != 0 || !strings.Contains(out, "from aaaaaaa") {
		t.Fatalf("kit pack (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "kit", "update", v1); code == 0 || !strings.Contains(out, "homelab upgrade") {
		t.Fatalf("kit update in a checkout (exit %d):\n%s", code, out)
	}

	made := filepath.Join(t.TempDir(), "Homelab")
	if _, err := kit.Extract(v1, made); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(made, ".env.example"), []byte("TZ=UTC\n"), 0o644)
	if out, code := homelabCmd(t, made, "", "kit"); code != 0 || !strings.Contains(out, "made by the desktop app from kit aaaaaaa") {
		t.Fatalf("kit in a made folder (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, made, "", "kit", "update", v1); code != 0 || !strings.Contains(out, "already at kit aaaaaaa") {
		t.Fatalf("the same kit (exit %d):\n%s", code, out)
	}

	os.WriteFile(filepath.Join(root, "VERSION"), []byte("9.9.9\n"), 0o644)
	git(root, "commit", "-q", "-am", "A new version")
	v2 := filepath.Join(t.TempDir(), kit.FileName)
	if out, code := homelabCmd(t, root, "", "kit", "pack", "-o", v2, "--commit", "bbbbbbbbbb2"); code != 0 {
		t.Fatalf("kit pack (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, made, "", "kit", "update", v2); code != 0 || !strings.Contains(out, "Preview only") {
		t.Fatalf("kit update without --apply (exit %d):\n%s", code, out)
	}
	out, code := homelabCmd(t, made, "", "kit", "update", v2, "--apply")
	if code != 0 || !strings.Contains(out, "updated to kit bbbbbbb") || !strings.Contains(out, "VERSION: updated") {
		t.Fatalf("kit update --apply (exit %d):\n%s", code, out)
	}
	for _, args := range [][]string{{"kit", "update"}, {"kit", "melt"}} {
		if _, code := homelabCmd(t, made, "", args...); code == 0 {
			t.Errorf("%q succeeded", args)
		}
	}
	// The page is built, not in git: a kit without it could not build the CLI.
	os.MkdirAll(filepath.Join(root, "web", "dist"), 0o755)
	os.WriteFile(filepath.Join(root, "web", "web.go"), []byte("package web\n"), 0o644)
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/web/dist/\n"), 0o644)
	git(root, "add", ".")
	git(root, "commit", "-q", "-m", "The page's package")
	if out, code := homelabCmd(t, root, "", "kit", "pack", "-o", v2); code == 0 || !strings.Contains(out, "web/dist/app.js built first (make frontend)") {
		t.Fatalf("kit pack with no page built (exit %d):\n%s", code, out)
	}
	for _, f := range kit.Built {
		os.WriteFile(filepath.Join(root, filepath.FromSlash(f)), []byte("built"), 0o644)
	}
	if out, code := homelabCmd(t, root, "", "kit", "pack", "-o", v2); code != 0 {
		t.Fatalf("kit pack (exit %d):\n%s", code, out)
	}
	for _, f := range kit.Built {
		if got, err := kit.ReadFile(v2, f); err != nil || string(got) != "built" {
			t.Errorf("the kit's %s: %q %v", f, got, err)
		}
	}
	if out, code := homelabCmd(t, t.TempDir(), "", "kit", "pack", "-o", v2); code == 0 && !strings.Contains(out, "git checkout") {
		t.Errorf("kit pack outside a checkout (exit %d):\n%s", code, out)
	}
}

func TestWire(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "wire"); code != 0 || !strings.Contains(out, "Nothing to connect") {
		t.Fatalf("nothing running (exit %d):\n%s", code, out)
	}
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr", Running: true, Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "homelab_media_automation-prowlarr-1", Image: "lscr.io/linuxserver/prowlarr", Running: true, Project: "homelab_media_automation", Service: "prowlarr"},
	})
	out, code := homelabCmd(t, root, "", "wire")
	if code != 0 || !strings.Contains(out, "Connect apps") || !strings.Contains(out, "Preview only") {
		t.Fatalf("a preview (exit %d):\n%s", code, out)
	}
	// The apps' own APIs are not there, so each link says why it failed.
	var buf strings.Builder
	h, err := newHomelab(&ui.UI{Out: &buf}, root)
	if err != nil {
		t.Fatal(err)
	}
	// Each link fails at once (no app answers, and it doesn't wait), so the
	// deadline is only a safety net: under go test -race, docker ps alone
	// outlived the 2 seconds it had been.
	defer func(d time.Duration) { appscmd.WireWait = d }(appscmd.WireWait)
	appscmd.WireWait = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := h.AppsCmd().Wire(ctx, []string{"--apply"}); err == nil || !strings.Contains(err.Error(), "link(s) failed") {
		t.Fatalf("--apply without the apps' APIs: %v\n%s", err, buf.String())
	}
	out, _ = homelabCmd(t, root, "", "--json", "wire")
	if !strings.Contains(out, `"type":"wiring"`) {
		t.Fatalf("--json:\n%s", out)
	}
}

// --jellyfin-user asks for the password in a terminal and nowhere else: not
// a flag (shell history), not the environment; and never prints it.
func TestWireAsksForJellyfinPassword(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "wire", "--apply", "--jellyfin-user", "alex"); code == 0 || !strings.Contains(out, "in a terminal") {
		t.Fatalf("no terminal (exit %d):\n%s", code, out)
	}
	var buf strings.Builder
	h, err := newHomelab(&ui.UI{Out: &buf, In: bufio.NewReader(strings.NewReader("s3cret\n")), Interactive: true}, root)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := h.AppsCmd().JellyfinAdmin("alex")
	if err != nil || admin == nil || admin.User != "alex" || admin.Password != "s3cret" {
		t.Fatalf("%+v %v", admin, err)
	}
	if !strings.Contains(buf.String(), "Jellyfin password for alex") || strings.Contains(buf.String(), "s3cret") {
		t.Fatalf("the prompt:\n%s", buf.String())
	}
	if admin, err := h.AppsCmd().JellyfinAdmin(""); admin != nil || err != nil {
		t.Fatalf("no user: %+v %v", admin, err)
	}
}

// Docker in the home folder is set up only on Linux, as the user; where
// Docker already answers there is nothing to do.
func TestRuntimeInstall(t *testing.T) {
	clitest.FakeDocker(t, nil)
	var out strings.Builder
	u := &ui.UI{Out: &out}
	if err := carecmd.RuntimeCmd(context.Background(), u, nil); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("no subcommand: %v", err)
	}
	err := carecmd.RuntimeCmd(context.Background(), u, []string{"install"})
	me, _ := user.Current()
	switch {
	case runtime.GOOS == "darwin":
		// OrbStack (DEV-11): with Docker answering, nothing to install.
		if err != nil || !strings.Contains(out.String(), "OrbStack is already running here") {
			t.Fatalf("darwin with Docker answering: %v\n%s", err, out.String())
		}
	case runtime.GOOS != "linux":
		if err == nil || !strings.Contains(err.Error(), "only on Linux") {
			t.Fatalf("%s: %v", runtime.GOOS, err)
		}
	case me != nil && me.Uid == "0":
		if err == nil || !strings.Contains(err.Error(), "not as root") {
			t.Fatalf("as root: %v", err)
		}
	default:
		if err != nil || !strings.Contains(out.String(), "Docker is already running here") {
			t.Fatalf("with Docker answering: %v\n%s", err, out.String())
		}
	}
}

// The phone's methods, each as a paired phone calls it.
func TestPhoneMethods(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy", Running: true, Project: "homelab_security", Service: "ntfy"},
	})
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t, "NTFY_PORT=1")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	methods := h.ServeCmd().PhoneMethods()
	ctx := context.Background()
	call := func(name string, args ...any) (any, []string, error) {
		t.Helper()
		var raw []json.RawMessage
		for _, a := range args {
			b, _ := json.Marshal(a)
			raw = append(raw, b)
		}
		m, ok := methods[name]
		if !ok {
			t.Fatalf("no method %s", name)
		}
		return m.Call(ctx, raw)
	}
	for _, name := range []string{"Host", "Screen", "Catalog", "Status", "Backups", "Watchdog", "SavingsHistory"} {
		if v, _, err := call(name); err != nil || v == nil {
			t.Errorf("%s: %v %v", name, v, err)
		}
	}
	// Status › Subscriptions and Analytics on a phone: the prices, each with its apps, and the usage history
	// (empty before the computer kept any, never an error). The prices are docs/Savings.md, as a homelab has it.
	if b, err := os.ReadFile(filepath.Join(clitest.RepoDir(), "docs", "Savings.md")); err != nil {
		t.Fatal(err)
	} else if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(filepath.Join(root, "docs", "Savings.md"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if v, _, err := call("SavingsRows"); err != nil {
		t.Errorf("SavingsRows: %v", err)
	} else if rows, ok := v.([]savings.Offer); !ok || len(rows) == 0 {
		t.Errorf("SavingsRows: %T %v", v, v)
	}
	if b, err := os.ReadFile(filepath.Join(clitest.RepoDir(), "docs", "Free Software.md")); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(filepath.Join(root, "docs", "Free Software.md"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if v, _, err := call("FreeSoftware"); err != nil {
		t.Errorf("FreeSoftware: %v", err)
	} else if list, ok := v.([]savings.Free); !ok || len(list) == 0 {
		t.Errorf("FreeSoftware: %T %v", v, v)
	}
	// Subscriptions' logos: without the household's Logo.dev key, off, and nothing asked of anyone.
	if v, _, err := call("SubscriptionLogos"); err != nil {
		t.Errorf("SubscriptionLogos: %v", err)
	} else if l, ok := v.(servicelogo.Logos); !ok || l.On || l.Finding {
		t.Errorf("SubscriptionLogos without a key: %T %+v", v, v)
	}
	if v, _, err := call("UsageHistory", 7); err != nil {
		t.Errorf("UsageHistory: %v", err)
	} else if h, ok := v.(usagehistory.History); !ok || h.At == nil || h.Apps == nil {
		t.Errorf("UsageHistory: %T %v", v, v)
	}
	// Status with its cards in one answer: the result, then each card, the
	// ones the phone does not show saying so.
	var got []string
	var st any
	methods["StatusBoard"].Stream(ctx, []json.RawMessage{json.RawMessage(`4`), json.RawMessage(`["watchdog","savings","storage","crash"]`)},
		func(v any, err error) { st = v; got = append(got, fmt.Sprint("result ", err)) },
		func(name string, data any) {
			c := data.(board.Card)
			got = append(got, fmt.Sprint(name, " ", c.Board, " ", c.Name, " ", c.Error))
		})
	sort.Strings(got[1:])
	// What each app's folder takes reaches the phone now (item 4); a card it doesn't show still says so.
	if st == nil || strings.Join(got, "; ") != "result <nil>; status:card 4 crash not read here; status:card 4 savings ; status:card 4 storage ; status:card 4 watchdog " {
		t.Errorf("StatusBoard: %q", got)
	}
	// No agent serves this homelab: no last reading, and no error either.
	if v, _, err := call("LastStatus"); err != nil || v != nil {
		t.Errorf("LastStatus without an agent: %v %v", v, err)
	}
	// An app's icon: only the one the app on this machine kept.
	if v, _, err := call("AppIcon", "vikunja"); err != nil || v != "" {
		t.Errorf("AppIcon with none kept: %v %v", v, err)
	}
	_ = os.MkdirAll(filepath.Dir(appicon.Path(root, "vikunja")), 0o755)
	if err := os.WriteFile(appicon.Path(root, "vikunja"), []byte("GIF89a......"), 0o644); err != nil {
		t.Fatal(err)
	}
	if v, _, err := call("AppIcon", "vikunja"); err != nil || !strings.HasPrefix(v.(string), "data:image/gif;base64,") {
		t.Errorf("AppIcon kept: %v %v", v, err)
	}
	if v, _, _ := call("Host"); !v.(servecmd.PhoneHost).RuntimeOK {
		t.Error("Host: the runtime answers, but not OK")
	}
	for _, name := range []string{"DuplicatiJobs", "Alerts", "Protection"} {
		if _, _, err := call(name); err == nil {
			t.Errorf("%s: no error with nothing to read", name)
		}
	}
	for _, c := range []struct {
		name string
		args []any
		want string
	}{
		{"Logs", []any{"nothing-like-it"}, "unknown app"},
		{"SetUpdatesPaused", nil, "true or false"},
		{"AppAction", []any{"ntfy"}, "an app and an action"},
		{"AppAction", []any{"ntfy", "delete"}, "unknown action"},
		{"AppAction", []any{"ntfy", "restore"}, "unknown action"},
		{"AppAction", []any{"nothing-like-it", "start"}, "unknown app"},
		{"StopUntil", []any{"ntfy"}, "when it starts again"},
		{"StopUntil", []any{"ntfy", ""}, "when it starts again"},
		{"StopUntil", []any{"nothing-like-it", "1h"}, "unknown app"},
		{"Homelab", []any{"uninstall"}, "not on the phone"},
		{"Homelab", []any{"remove", "ntfy", true}, "not on the phone"},
		{"SetAppSetting", []any{"ntfy"}, "an app, a setting"},
		{"SetAppSetting", []any{"ntfy", "colour", true}, "unknown setting"},
		{"SetAppSetting", []any{"nothing-like-it", "alerts", true}, "unknown app"},
	} {
		if _, _, err := call(c.name, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %v: %v, want %q", c.name, c.args, err, c.want)
		}
	}
	// What a phone that may make changes runs: the CLI, as a separate run.
	_, log, err := call("AppAction", "ntfy", "restart")
	if err != nil || len(log) == 0 || log[0] != "$ homelab restart ntfy" {
		t.Fatalf("restart: %v %q", err, log)
	}
	// The proxy, stopped from a phone, locks the phone out: it can only be for a while.
	for _, id := range []string{"nginx-proxy-manager", "adguard-home", "tailscale"} {
		if _, log, err := call("AppAction", id, "stop"); err == nil || len(log) != 0 || !strings.Contains(err.Error(), "could lock you out") {
			t.Errorf("stop %s: %v %q", id, err, log)
		}
		if _, log, err := call("StopUntil", id, "21:00"); err != nil || len(log) == 0 || log[0] != "$ homelab stop "+id+" --until 21:00" {
			t.Errorf("stop %s for a while: %v %q", id, err, log)
		}
	}
	if _, log, err := call("StopUntil", "ntfy", "21:00"); err != nil || len(log) == 0 || log[0] != "$ homelab stop ntfy --until 21:00" {
		t.Fatalf("stop for a while: %v %q", err, log)
	}
	if v, _, err := call("Logs", "ntfy", 50); err != nil || v == nil {
		t.Fatalf("logs: %v %v", v, err)
	}
	if _, log, _ := call("Homelab", "fix"); len(log) == 0 || log[0] != "$ homelab fix" {
		t.Fatalf("fix: %q", log)
	}
	// Update all: the list first; applied, it runs to the end even when the
	// phone has gone (its call's context is cancelled).
	if _, log, _ := call("Homelab", "update-all"); len(log) < 2 || log[0] != "$ homelab update --all" {
		t.Fatalf("update all, the list: %q", log)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	raw := []json.RawMessage{json.RawMessage(`"update-all"`), json.RawMessage(`""`), json.RawMessage(`true`)}
	if _, log, err := methods["Homelab"].Call(gone, raw); errors.Is(err, context.Canceled) || len(log) < 2 || log[0] != "$ homelab update --all --apply" {
		t.Fatalf("update all, applied after the phone went: %v %q", err, log)
	}
	// Asked for by a page that follows (ISSUE-0137): the same command, each step and each line as it comes, then the end.
	if steps, lines, last := followed(t, methods, `["backup","",true]`); steps == 0 || lines[0] != "$ homelab backup --apply" || strings.Contains(strings.Join(lines, "\n"), `"type":"step"`) || !strings.HasPrefix(last, `{"result":`) && !strings.HasPrefix(last, `{"error":`) {
		t.Fatalf("a backup followed: %d steps, %q, ending %s", steps, lines, last)
	}
	if _, log, _ := call("SetAppSetting", "ntfy", "alerts", false); len(log) == 0 || log[0] != "$ homelab notify off ntfy" {
		t.Fatalf("alerts off: %q", log)
	}
	if _, log, _ := call("SetAppSetting", "ntfy", "updates", true); len(log) == 0 || log[0] != "$ homelab updates release ntfy" {
		t.Fatalf("updates on: %q", log)
	}
	if _, log, _ := call("SetAppSetting", "ntfy", "away", false); len(log) == 0 || log[0] != "$ homelab away off ntfy" {
		t.Fatalf("home only: %q", log)
	}
}

func TestServe(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "PHONE_COMPANION=false")
	if out, code := homelabCmd(t, root, "", "serve"); code != 0 || !strings.Contains(out, "phone companion is off") {
		t.Fatalf("off (exit %d):\n%s", code, out)
	}
	root, _ = clitest.RepoCopy(t, "LAN_BIND_IP=127.0.0.1")
	var out strings.Builder
	h, err := newHomelab(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := h.ServeCmd().Serve(ctx, []string{"--port", "0"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "phone companion on port 0") {
		t.Fatalf("%s", out.String())
	}
}

// homelabTTY is homelabCmd as typed in a terminal: it asks, and reads the
// answers from input.
func homelabTTY(t *testing.T, root, input string, args ...string) (string, int) {
	t.Helper()
	var out strings.Builder
	u := &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(input)), Interactive: true}
	code := run(context.Background(), u, append([]string{"--root", root}, args...))
	return out.String(), code
}

// The everyday commands, each run once against the fake docker.
func TestCommandTour(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy", Running: true, Project: "homelab_security", Service: "ntfy"},
		{Name: "old-pihole", Image: "pihole/pihole", Running: true, Ports: []docker.PublishedPort{{HostPort: 8053, Port: 80, Protocol: "tcp"}}},
	})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "LAN_BIND_IP=127.0.0.1")
	for _, c := range []struct {
		args []string
		want string
		ok   bool
	}{
		{[]string{"bundles"}, "@arr", true},
		{[]string{"detect"}, "homelab_security-ntfy-1", true},
		{[]string{"detect"}, "Other running containers", true},
		{[]string{"plan"}, "Start the homelab", true},
		{[]string{"plan", "jellyfin"}, "Install plan", true},
		{[]string{"compose", "ntfy", "ps"}, "", true},
		{[]string{"compose", "paperless", "ps"}, "", true},
		{[]string{"compose", "nothing-like-it", "ps"}, "no app or stack named", false},
		{[]string{"compose", "ntfy"}, "usage", false},
		{[]string{"domain"}, "usage", false},
		{[]string{"domain", "melt"}, "unknown domain command", false},
		{[]string{"domain", "status"}, "domain: example.com", true},
		{[]string{"domain", "resolver", "--ip", "10.0.0.5"}, "Preview only", true},
		{[]string{"install"}, "name the apps to install", false},
	} {
		out, code := homelabCmd(t, root, "", c.args...)
		if (code == 0) != c.ok || !strings.Contains(out, c.want) {
			t.Errorf("%q (exit %d), want %q:\n%s", c.args, code, c.want, out)
		}
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "-p homelab_security") || !strings.Contains(log, " ps") {
		t.Errorf("compose was not run in the app's project:\n%s", log)
	}
	if out, code := homelabCmd(t, repoCopyNoDomain(t), "", "domain", "status"); code != 0 || !strings.Contains(out, "No domain set") {
		t.Errorf("no domain (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, repoCopyNoDomain(t), "", "domain", "resolver"); code == 0 || !strings.Contains(out, "no domain yet") {
		t.Errorf("a resolver with no domain (exit %d):\n%s", code, out)
	}
	// The undo reads this machine's own files: nothing there, or a
	// preview of taking it back (internal/domain tests both ways).
	for _, args := range [][]string{{"domain", "resolver", "--undo"}, {"domain", "resolver", "--undo", "old.example.org"}} {
		if out, code := homelabCmd(t, root, "", args...); code != 0 || !strings.Contains(out, "nothing of homelab's") && !strings.Contains(out, "Preview only") {
			t.Errorf("%q (exit %d):\n%s", args, code, out)
		}
	}

	// In a terminal: install with no apps named shows the picker; the
	// menu takes a number.
	out, code := homelabTTY(t, root, "jellyfin\nn\n", "install")
	if !strings.Contains(out, "Pick apps to install") || !strings.Contains(out, "Bundles:") {
		t.Errorf("the picker (exit %d):\n%s", code, out)
	}
	out, code = homelabTTY(t, root, "99\n2\n0\n", "menu")
	if code != 0 || !strings.Contains(out, "pick a number from the list") || !strings.Contains(out, "Quit") {
		t.Errorf("the menu (exit %d):\n%s", code, out)
	}
}

func repoCopyNoDomain(t *testing.T) string {
	root, _ := clitest.RepoCopy(t)
	return root
}

func TestDocsCheck(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Join(filepath.Dir(file), "..", "..")
	if out, code := homelabCmd(t, repo, "", "docs", "--check"); code != 0 {
		t.Fatalf("the docs are not up to date (exit %d): run go run ./cmd/homelab --root . docs\n%s", code, out)
	}
}

// Sign-ups, nightly updates, and the weekly summary, as the CLI shows them.
func TestUpdatesSignupsAndDigest(t *testing.T) {
	var published []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		published = append(published, r.URL.Path+" "+r.Header.Get("Title"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy", Running: true, Project: "homelab_security", Service: "ntfy"},
		{Name: "homelab_security-watchtower-1", Image: "nickfedor/watchtower", Running: true, Project: "homelab_security", Service: "watchtower"},
	})
	root, _ := clitest.RepoCopy(t, "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=tk_pub")
	for _, c := range []struct {
		args []string
		want string
		ok   bool
	}{
		{[]string{"signups"}, "sign-ups are closed", true},
		{[]string{"updates"}, "Nightly updates run", true},
		{[]string{"--json", "updates"}, `"type":"updates"`, true},
		{[]string{"updates", "pause"}, "Preview only", true},
		{[]string{"updates", "pause", "--apply"}, "Nightly updates are paused", true},
		{[]string{"updates", "resume", "--apply"}, "Nightly updates run", true},
		{[]string{"updates", "notes"}, "usage", false},
		{[]string{"updates", "hold"}, "usage", false},
		{[]string{"updates", "hold", "nothing-like-it"}, "unknown container app", false},
		{[]string{"updates", "hold", "vaultwarden"}, "Vaultwarden is left out of nightly updates", true},
		{[]string{"updates", "release", "vaultwarden"}, "Vaultwarden is updated nightly again", true},
		{[]string{"updates", "melt"}, "unknown updates command", false},
		{[]string{"digest"}, "Homelab this week", true},
		{[]string{"--json", "digest"}, `"type":"digest"`, true},
		{[]string{"digest", "--send"}, "sent to tunnel-watchdog", true},
		{[]string{"duplicati"}, "usage", false},
		{[]string{"duplicati", "melt"}, "unknown duplicati command", false},
	} {
		out, code := homelabCmd(t, root, "", c.args...)
		if (code == 0) != c.ok || !strings.Contains(out, c.want) {
			t.Errorf("%q (exit %d), want %q:\n%s", c.args, code, c.want, out)
		}
	}
	// Status asks ntfy's page too; the summary is the one published.
	sent := 0
	for _, p := range published {
		if strings.HasPrefix(p, "/tunnel-watchdog Homelab this week") {
			sent++
		}
	}
	if sent != 1 {
		t.Errorf("published %q", published)
	}
}

// In a terminal, a question answered no changes nothing; and the homelab
// folder is found from where the command runs.
func TestAskedInATerminal(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-watchtower-1", Image: "nickfedor/watchtower", Running: true, Project: "homelab_security", Service: "watchtower"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabTTY(t, root, "n\n", "updates", "pause")
	if code == 0 || strings.Contains(clitest.ReadCalls(t, calls), "stop") {
		t.Fatalf("a no still paused (exit %d):\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
	if out, code := homelabTTY(t, root, "\n", "updates", "pause"); code != 0 || !strings.Contains(out, "paused") {
		t.Fatalf("Enter takes the default, yes (exit %d):\n%s", code, out)
	}

	sub := filepath.Join(root, "services", "media")
	os.MkdirAll(sub, 0o755)
	t.Chdir(sub)
	t.Setenv("HOMELAB_ROOT", "")
	var buf strings.Builder
	if code := run(context.Background(), &ui.UI{Out: &buf}, []string{"apps"}); code != 0 || !strings.Contains(buf.String(), "jellyfin") {
		t.Fatalf("apps from a folder inside the homelab (exit %d):\n%s", code, buf.String())
	}
	if got := cli.FindRoot(); mustReal(t, got) != mustReal(t, root) {
		t.Fatalf("found %q, want %q", got, root)
	}
}

func mustReal(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The inbox that files only on Tidy up now: a yes lets it file downloads as
// they arrive (TIDY_INBOX_WHEN=arrive); a no, or no terminal, changes nothing.
func TestWireOffersInboxFix(t *testing.T) {
	root := t.TempDir()
	env := filepath.Join(root, ".env")
	if err := os.WriteFile(env, []byte("TIDY_INBOX_WHEN=manual\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, in    string
		interactive bool
		want        bool
		says        string
	}{
		{"no terminal", "", false, false, "Library › Folders and when…"},
		{"no", "n\n", true, false, "as they arrive"},
		{"yes", "\n", true, true, "Library files downloads as they arrive"},
	} {
		var out strings.Builder
		h := &homelab{Homelab: &cli.Homelab{UI: &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(c.in)), Interactive: c.interactive}, EnvFile: env}}
		ok, _, err := h.AppsCmd().OfferWireFix(wiring.FixInboxArrive)
		data, _ := os.ReadFile(env)
		if err != nil || ok != c.want || strings.Contains(string(data), "TIDY_INBOX_WHEN=arrive") != c.want || !strings.Contains(out.String(), c.says) {
			t.Fatalf("%s: ok %v err %v, .env %q, said:\n%s", c.name, ok, err, data, out.String())
		}
	}
}

// Seerr waiting for its first sign-in: a yes asks a Jellyfin administrator's
// name, then the password (never echoed), and hands them to the next run.
func TestWireOffersSeerrSignIn(t *testing.T) {
	var out strings.Builder
	h := &homelab{Homelab: &cli.Homelab{UI: &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader("\nalex\ns3cret\n")), Interactive: true}}}
	ok, admin, err := h.AppsCmd().OfferWireFix(wiring.FixSeerrSignIn)
	if err != nil || !ok || admin == nil || admin.User != "alex" || admin.Password != "s3cret" {
		t.Fatalf("%v %+v %v", ok, admin, err)
	}
	if strings.Contains(out.String(), "s3cret") || !strings.Contains(out.String(), "Jellyfin password for alex") {
		t.Fatalf("said:\n%s", out.String())
	}
	out.Reset()
	h.UI = &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(""))}
	if ok, admin, _ := h.AppsCmd().OfferWireFix(wiring.FixSeerrSignIn); ok || admin != nil || !strings.Contains(out.String(), "--jellyfin-user") {
		t.Fatalf("no terminal: %v %+v\n%s", ok, admin, out.String())
	}
}

// followed asks for Homelab as an iPad's page does, and reads the answer as it comes: how many steps, the lines the
// command printed, and the last line.
func followed(t *testing.T, methods map[string]companion.Method, args string) (steps int, lines []string, last string) {
	t.Helper()
	store := companion.NewStore(filepath.Join(t.TempDir(), "phones.json"))
	code, _ := store.NewPairing("", true, "")
	_, token, err := store.Pair(code, "iPad")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&companion.Server{Store: store, Methods: methods}).Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/call/Homelab", strings.NewReader(args))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set(companion.JobHeader, "0123456789abcdef0123456789abcdef")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		if sc.Text() == "" {
			continue
		}
		last = sc.Text()
		var l struct {
			Event string
			Data  json.RawMessage
		}
		_ = json.Unmarshal(sc.Bytes(), &l)
		switch l.Event {
		case "cli:step":
			steps++
		case "cli:log":
			var text string
			_ = json.Unmarshal(l.Data, &text)
			lines = append(lines, text)
		}
	}
	return steps, append(lines, ""), last
}

// A folder the app made takes the files its new build carries, once: a
// relative's Mac (Dec 25) was told "no release yet" and exit 0 for ever,
// so the app said Updated and offered the same update again, without end.
func TestUpgradeAFolderTheAppMade(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	t.Setenv(asCLI, "1")
	src, _ := clitest.RepoCopy(t)
	git, _ := gitRepo(t, src)
	git(src, "add", "compose", "stacks", "config", ".env.example")
	pack := func(into, commit string, made int64) {
		t.Helper()
		list, err := exec.Command("git", "-C", src, "ls-files").Output()
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if _, err := kit.Pack(&buf, src, strings.Fields(string(list)), "0.68.0", commit, made); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(into, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bundle := t.TempDir()
	bundled := filepath.Join(bundle, kit.FileName)
	pack(bundled, strings.Repeat("a", 40), 100)
	root := filepath.Join(t.TempDir(), "Homelab")
	if _, err := kit.Extract(bundled, root); err != nil {
		t.Fatal(err)
	}
	env, _ := os.ReadFile(filepath.Join(src, ".env"))
	os.WriteFile(filepath.Join(root, ".env"), env, 0o600)

	saved := kit.Executable
	t.Cleanup(func() { kit.Executable = saved })
	kit.Executable = func() (string, error) { return filepath.Join(t.TempDir(), "homelab"), nil }
	if out, code := homelabCmd(t, root, "", "upgrade", "--apply"); code == 0 || strings.Contains(out, "up to date") {
		t.Fatalf("without the app's files beside it (exit %d):\n%s", code, out)
	}
	kit.Executable = func() (string, error) { return filepath.Join(bundle, "homelab"), nil }
	if out, code := homelabCmd(t, root, "", "upgrade", "--apply"); code != 0 || !strings.Contains(out, "up to date") {
		t.Fatalf("with nothing newer (exit %d):\n%s", code, out)
	}

	os.MkdirAll(filepath.Join(src, "docs"), 0o755)
	os.WriteFile(filepath.Join(src, "docs", "New.md"), []byte("# New\n"), 0o644)
	git(src, "add", "docs/New.md")
	pack(bundled, strings.Repeat("b", 40), 200)
	// The apps do not start the first time: that is said, and carried on from.
	t.Setenv("FAKE_FAILS", "up --detach")
	if out, code := homelabCmd(t, root, "", "upgrade", "--apply"); code == 0 || !strings.Contains(out, "carries on from here") {
		t.Fatalf("an up that fails (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "New.md")); err != nil {
		t.Fatalf("the new files are not there: %v", err)
	}
	t.Setenv("FAKE_FAILS", "")
	before := len(clitest.ReadCalls(t, calls))
	if out, code := homelabCmd(t, root, "", "upgrade", "--apply"); code != 0 {
		t.Fatalf("finishing it (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls)[before:]; !strings.Contains(log, "up --detach") {
		t.Fatalf("finishing did not start the apps:\n%s", log)
	}
	c, err := upgrade.Inspect(context.Background(), root, false)
	if err != nil || c.Behind != 0 || c.Unfinished {
		t.Fatalf("the same update is offered again: %+v %v", c, err)
	}
	if out, code := homelabCmd(t, root, "", "upgrade", "--back", "--apply"); code != 0 {
		t.Fatalf("going back (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "New.md")); !os.IsNotExist(err) {
		t.Fatalf("the new files stayed after going back: %v", err)
	}

	// A running app stays as it was made: an upgrade names it, and never says it restarted it.
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy", ConfigHash: "old"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden", ConfigHash: "same"},
	})
	t.Setenv("FAKE_CONFIG_HASHES", "ntfy new\\nvaultwarden same\\n")
	pack(bundled, strings.Repeat("c", 40), 300)
	out, code := homelabCmd(t, root, "", "upgrade", "--apply")
	if code != 0 || !strings.Contains(out, "still running as they were before the update: ntfy. homelab fix") {
		t.Fatalf("an app the update changed is not named (exit %d):\n%s", code, out)
	}
}
