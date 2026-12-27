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
)

// loginItemProgram stands in for Homelab Wizard asking macOS for its login item, with the app's own calls
// (loginitem_darwin.go): it does what its argument says, and prints what macOS said and the state after.
const loginItemProgram = `#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>
int main(int argc, char **argv) {
	@autoreleasepool {
		if (argc > 1 && !strcmp(argv[1], "--login-item")) { sleep(600); return 0; }
		SMAppService *s = [SMAppService agentServiceWithPlistName:@"com.snooper42.loginitem-test.plist"];
		NSError *err = nil;
		if (argc > 1 && !strcmp(argv[1], "on")) [s registerAndReturnError:&err];
		if (argc > 1 && !strcmp(argv[1], "off")) [s unregisterAndReturnError:&err];
		printf("%d %s\n", (int)s.status, err ? err.localizedDescription.UTF8String : "ok");
	}
	return 0;
}
`

// A new Mac, and one whose old helper has the same name, with macOS itself: the app without an Apple Team ID (as its
// releases are) becomes the login item, or waits in Login Items with a row to switch on. It never ends up with neither.
func TestLoginItemForReal(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	const label = "com.snooper42.loginitem-test"
	dir := t.TempDir()
	bundle := filepath.Join(home, "Applications", "Login Item Test.app")
	exe := filepath.Join(bundle, "Contents", "MacOS", "loginitem-test")
	agents := filepath.Join(bundle, "Contents", "Library", "LaunchAgents")
	for _, d := range []string{filepath.Dir(exe), agents} {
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
	const head = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>` + label + `</string><key>RunAtLoad</key><true/>`
	src := filepath.Join(dir, "item.m")
	write(src, loginItemProgram)
	run("clang", "-fobjc-arc", "-mmacosx-version-min=13.0", "-framework", "Foundation", "-framework", "ServiceManagement", "-o", exe, src)
	write(filepath.Join(bundle, "Contents", "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>loginitem-test</string><key>CFBundleIdentifier</key><string>`+label+`</string>
<key>CFBundleName</key><string>Login Item Test</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>`)
	write(filepath.Join(agents, label+".plist"), head+`<key>BundleProgram</key><string>Contents/MacOS/loginitem-test</string>
<key>ProgramArguments</key><array><string>loginitem-test</string><string>--login-item</string></array></dict></plist>`)
	run("codesign", "--force", "--sign", "-", bundle)
	domain := "gui/" + strconv.Itoa(os.Getuid())
	t.Cleanup(func() {
		_ = exec.Command(exe, "off").Run()
		_ = exec.Command("launchctl", "bootout", domain+"/"+label).Run()
		_ = os.RemoveAll(bundle)
	})
	state := func(said string) int {
		n, err := strconv.Atoi(strings.Fields(said)[0])
		if err != nil {
			t.Fatalf("it said %q", said)
		}
		return n
	}
	li := loginItem{wait: time.Sleep, state: func() int { return state(run(exe)) }, set: func(on bool) error {
		said := run(exe, map[bool]string{true: "on", false: "off"}[on])
		t.Logf("register %v: %s", on, said)
		if strings.HasSuffix(said, " ok") {
			return nil
		}
		return &os.PathError{Op: "register", Path: label, Err: os.ErrPermission}
	}}
	there := func(when string) {
		t.Helper()
		if got := li.state(); got != itemEnabled && got != itemRequiresApproval {
			t.Errorf("%s: state %d, in Login Items under no name of its own", when, got)
		}
	}
	_ = li.register()
	there("a new Mac")

	// The old helper by the same name, as an update finds it.
	_ = li.set(false)
	job := filepath.Join(dir, label+".plist")
	write(job, head+`<key>ProgramArguments</key><array><string>/bin/sleep</string><string>600</string></array></dict></plist>`)
	for try := 0; ; try++ {
		out, err := exec.Command("launchctl", "bootstrap", domain, job).CombinedOutput()
		if err == nil {
			break
		}
		if try == 10 {
			t.Fatalf("the old helper: %v %s", err, out)
		}
		time.Sleep(time.Second)
	}
	run("launchctl", "bootout", domain+"/"+label)
	_ = li.register()
	there("after the old helper went")
}
