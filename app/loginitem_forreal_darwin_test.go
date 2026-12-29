//go:build forreal

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// loginItemProgram stands in for Homelab Wizard asking macOS for its login item, with the app's own calls
// (loginitem_darwin.go): it does what its argument says, and prints what macOS said and the state after.
const loginItemProgram = `#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>
int main(int argc, char **argv) {
	@autoreleasepool {
		if (argc > 2) { sleep(600); return 0; }
		SMAppService *s = SMAppService.mainAppService;
		NSError *err = nil;
		if (argc > 1 && !strcmp(argv[1], "on")) [s registerAndReturnError:&err];
		if (argc > 1 && !strcmp(argv[1], "off")) [s unregisterAndReturnError:&err];
		printf("%d %s\n", (int)s.status, err ? err.localizedDescription.UTF8String : "ok");
	}
	return 0;
}
`

// With macOS itself, for an app without an Apple Team ID (as its releases are): it becomes what opens at login, on a new
// Mac and beside an agent that runs already, whose job goes on through it, kept out of LaunchAgents, and starts again
// from there as at a login.
func TestLoginItemForReal(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	const label = "com.snooper42.loginitem-test"
	dir := t.TempDir()
	bundle := filepath.Join(home, "Applications", "Login Item Test.app")
	exe := filepath.Join(bundle, "Contents", "MacOS", "loginitem-test")
	jobs := schedule.Launchd{Dir: filepath.Join(dir, "LaunchAgents"), Session: filepath.Join(dir, "Homelab Wizard"), Domain: "gui/" + strconv.Itoa(os.Getuid()), Run: func(args ...string) ([]byte, error) {
		return exec.Command("launchctl", args...).CombinedOutput()
	}}
	for _, d := range []string{filepath.Dir(exe)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(dir, "item.m")
	write(src, loginItemProgram)
	run("clang", "-fobjc-arc", "-mmacosx-version-min=13.0", "-framework", "Foundation", "-framework", "ServiceManagement", "-o", exe, src)
	write(filepath.Join(bundle, "Contents", "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>loginitem-test</string><key>CFBundleIdentifier</key><string>`+label+`</string>
<key>CFBundleName</key><string>Login Item Test</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>`)
	run("codesign", "--force", "--sign", "-", bundle)
	t.Cleanup(func() {
		_ = exec.Command(exe, "off").Run()
		_ = exec.Command("launchctl", "bootout", jobs.Domain+"/"+label).Run()
		_ = os.RemoveAll(bundle)
	})
	state := func(said string) int {
		n, err := strconv.Atoi(strings.Fields(said)[0])
		if err != nil {
			t.Fatalf("it said %q", said)
		}
		return n
	}
	on := func() int { return state(run(exe)) }
	set := func(to bool) error {
		said := run(exe, map[bool]string{true: "on", false: "off"}[to])
		t.Logf("at login %v: %s", to, said)
		if strings.HasSuffix(said, " ok") {
			return nil
		}
		return &os.PathError{Op: "register", Path: label, Err: os.ErrPermission}
	}
	if err := set(true); err != nil || on() != itemEnabled {
		t.Fatalf("a new Mac: %v, state %d", err, on())
	}
	_ = set(false)

	job := schedule.Job{Label: label, Args: []string{"--login-item"}, RunAtLoad: true, KeepAlive: true}
	if err := jobs.InstallJob(job, exe, dir, dir, "/usr/bin:/bin"); err != nil {
		t.Fatal(err)
	}
	if err := set(true); err != nil || on() != itemEnabled {
		t.Fatalf("beside its agent: %v, state %d", err, on())
	}
	if err := jobs.UseSession(label); err != nil || !jobs.Status(label).Loaded {
		t.Fatalf("the agent went as its job moved: %v", err)
	}
	run("launchctl", "bootout", jobs.Domain+"/"+label) // the session ends
	for try := 0; jobs.Status(label).Loaded && try < 20; try++ {
		time.Sleep(500 * time.Millisecond)
	}
	if err := jobs.Resume(label); err != nil || !jobs.Status(label).Loaded {
		t.Errorf("not started from there: %v, %+v", err, jobs.Status(label))
	}
}
