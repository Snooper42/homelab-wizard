//go:build forreal

package selfupdate

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// An update replaces the app while a second job of the homelab runs from inside it, in the middle of something: the job
// goes on with the program it has, also code it hadn't read yet, though its file is gone. Once it ends by itself,
// launchd starts it again from the same path, which is the new build. So with the signature a release has with a
// certificate, and with the one it has without. It runs on CI's Mac; nothing of an installed homelab is touched.
func TestAJobGoesOnThroughAnUpdateForReal(t *testing.T) {
	for name, signer := range map[string]string{"signed": madeSigner(t), "ad hoc": "-"} {
		t.Run(name, func(t *testing.T) { goesOn(t, signer) })
	}
}

func goesOn(t *testing.T, signer string) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) {
		t.Helper()
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	inside := filepath.Join("Contents", "Library", "LoginItems", "Homelab Wizard Agent.app", "Contents")
	bundle := func(folder, build string) string { // as release.yml lays it out and signs it
		app := filepath.Join(dir, folder, "Homelab Wizard.app")
		for at, id := range map[string]string{filepath.Join(app, "Contents"): "test.example.wizard", filepath.Join(app, inside): "test.example.wizard.agent"} {
			if err := os.MkdirAll(filepath.Join(at, "MacOS"), 0o755); err != nil {
				t.Fatal(err)
			}
			run("go", "build", "-ldflags", "-X main.build="+build, "-o", filepath.Join(at, "MacOS", "homelab"), "./testdata/stays")
			plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + id + `</string><key>CFBundleExecutable</key><string>homelab</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>`
			if err := os.WriteFile(filepath.Join(at, "Info.plist"), []byte(plist), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run("codesign", "--force", "--deep", "--sign", signer, app)
		run("codesign", "--verify", "--deep", "--strict", app)
		return app
	}
	app, staged := bundle("Applications", "old"), bundle("staged", "new")

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	ask := func(path string) string {
		c := http.Client{Timeout: 5 * time.Second}
		resp, err := c.Get("http://" + addr + path)
		if err != nil {
			return ""
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	const label = "test.homelab-wizard.goes-on" // CI's step takes it away too, should this be cut short
	program := filepath.Join(app, inside, "MacOS", "homelab")
	jobs := schedule.Launchd{Dir: filepath.Join(dir, "LaunchAgents"), Domain: "gui/" + strconv.Itoa(os.Getuid()), Run: func(args ...string) ([]byte, error) {
		return exec.Command("launchctl", args...).CombinedOutput()
	}}
	t.Cleanup(func() { _ = jobs.Remove(label) })
	job := schedule.Job{Label: label, Args: []string{addr}, RunAtLoad: true, KeepAlive: true}
	if err := jobs.InstallJob(job, program, dir, dir, os.Getenv("PATH")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the old build", func() bool { return strings.HasPrefix(ask("/"), "old ") })
	was := ask("/")

	swap := exec.Command("/bin/sh", "-c", swapScript, "sh", gone(t), app, staged, "0", filepath.Join(dir, "update.log"))
	if out, err := swap.CombinedOutput(); err != nil {
		t.Fatalf("the update: %v\n%s", err, out)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "update.log")); !strings.Contains(string(log), " done") || strings.Contains(string(log), "ERROR") {
		t.Fatalf("the update says:\n%s", log)
	}
	if _, err := os.Stat(app + ".old"); !os.IsNotExist(err) {
		t.Fatalf("the old app is still there: %v", err)
	}
	if got := ask("/cold"); got != "cold ok" {
		t.Errorf("code read after the update: %q", got)
	}
	time.Sleep(15 * time.Second) // time enough for macOS to look at what runs
	if got := ask("/"); got != was {
		t.Fatalf("it was %q and is %q: the update ended it", was, got)
	}

	ask("/end")
	waitFor(t, "the new build", func() bool { return strings.HasPrefix(ask("/"), "new ") })
	pid := strings.TrimPrefix(ask("/"), "new ")
	if out, err := exec.Command("ps", "-o", "comm=", "-p", pid).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != program {
		t.Errorf("process %s is %s, %v; want %s", pid, out, err, program)
	}
	run("codesign", "--verify", "--strict", pid)
}
