//go:build forreal

package jobscmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// The background job starts the app's tray icon at sign-in, only when asked,
// from a folder with a space in its name, and not as a part of itself: the job
// stopped with all it started leaves the icon be.
func TestAgentStartsTheTrayForReal(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	dir := filepath.Join(t.TempDir(), "Homelab Wizard & co")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "main.go")
	code := `package main
import ("os"; "strconv"; "strings"; "time")
func main() {
	os.WriteFile(os.Args[0]+".ran", []byte(strings.Join(os.Args[1:], " ")+" "+strconv.Itoa(os.Getppid())), 0o644)
	time.Sleep(5 * time.Second)
}`
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dir, "Homelab Wizard.exe")
	if out, err := exec.Command("go", "build", "-o", app, src).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	self, ran := filepath.Join(dir, "homelab.exe"), app+".ran"
	startTrayHelper(self)
	time.Sleep(2 * time.Second)
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("it started an icon nobody asked for")
	}
	if err := os.MkdirAll(core.TrayDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.TrayAtLoginFile(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	startTrayHelper(self)
	var got []byte
	for end := time.Now().Add(20 * time.Second); len(got) == 0 && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		got, _ = os.ReadFile(ran)
	}
	args, parent, _ := strings.Cut(string(got), " ")
	if args != "--tray" {
		t.Fatalf("started with %q, want --tray", got)
	}
	// What started it has ended, so stopping the job's tree doesn't reach it.
	out, err := exec.Command("tasklist", "/FI", "PID eq "+parent, "/NH").CombinedOutput()
	if err != nil {
		t.Fatalf("tasklist: %v %s", err, out)
	}
	if strings.Contains(string(out), "cmd.exe") {
		t.Errorf("the icon still hangs under %s", out)
	}
	time.Sleep(5 * time.Second) // it ends, so its folder can go
}
