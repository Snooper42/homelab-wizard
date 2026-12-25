//go:build forreal

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/core"
)

// The Mac app's own agent, built as the release builds it and started for
// real: the menu bar item is that process's (read through System Events),
// so is the hold on sleep (pmset -g assertions), nothing homelab runs all
// the time is a program beside it, and asked to quit it ends cleanly, which
// launchd leaves until the next login.
func TestOneProgramForReal(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "homelab")
	if out, err := exec.Command("go", "build", "-tags", "menubar", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	root, _ := clitest.RepoCopy(t, "KEEP_AWAKE=true")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HOMELAB_ROOT", root)
	if err := os.MkdirAll(core.TrayDir(), 0o755); err != nil {
		t.Fatal(err)
	}

	agent := exec.Command(bin, "--root", root, "--no-color", "agent")
	var log strings.Builder
	agent.Stdout, agent.Stderr = &log, &log
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- agent.Wait() }()
	t.Cleanup(func() { _ = agent.Process.Kill() })

	// The app opens, and asks for the item.
	if !core.AskForTray(core.TrayDir(), 30*time.Second) {
		t.Fatalf("the agent did not take the app's request\n%s", log.String())
	}
	pid := agent.Process.Pid
	names := fmt.Sprintf(`tell application "System Events" to tell (first process whose unix id is %d)
	click menu bar item 1 of last menu bar
	delay 0.5
	set names to name of every menu item of menu 1 of menu bar item 1 of last menu bar
	key code 53
	set AppleScript's text item delimiters to linefeed
	return names as text
end tell`, pid)
	eventually(t, "its menu", exited, &log, func() (string, bool) {
		out, err := exec.Command("osascript", "-e", names).CombinedOutput()
		return string(out), err == nil && strings.Contains(string(out), "Quit Homelab Wizard…")
	})
	eventually(t, "its hold on sleep", exited, &log, func() (string, bool) {
		out, _ := exec.Command("pmset", "-g", "assertions").CombinedOutput()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, fmt.Sprintf("pid %d(", pid)) && strings.Contains(line, "PreventSystemSleep") {
				return line, true
			}
		}
		return string(out), false
	})
	// What it still starts are jobs that end (the watchdog); none of the
	// parts that run all the time is a program of its own.
	out, err := exec.Command("ps", "-A", "-ww", "-o", "pid=,ppid=,command=").Output()
	if err != nil {
		t.Fatal(err)
	}
	var started []string // what the agent has running beside it, as ps names it
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) > 2 && f[1] == fmt.Sprint(pid) {
			if !strings.HasPrefix(f[2], "ps") {
				started = append(started, f[0])
			}
			for _, part := range []string{" serve", " awake", " relay", "caffeinate", "homelab-tray"} {
				if strings.Contains(line, part) {
					t.Errorf("still a program of its own: %s", line)
				}
			}
		}
	}

	// Quit, as homelab quit asks it.
	if !core.QuitTray() {
		t.Fatal("the menu bar item did not answer at its address")
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Errorf("asked to quit, it ended with %v: launchd would start it again\n%s", err, log.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("asked to quit, it did not end")
	}
	if _, err := os.Stat(filepath.Join(core.TrayDir(), "tray-starting")); err == nil {
		t.Error("a clean end reads as an item that took the agent down")
	}
	// It takes with it what it started: a phone would go on finding the
	// name of a homelab that is not there.
	for _, p := range started {
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			left, _ := exec.Command("ps", "-p", p, "-o", "command=").Output()
			if len(strings.TrimSpace(string(left))) == 0 {
				break
			}
			if time.Now().After(end) {
				t.Errorf("left running after it ended: %s", strings.TrimSpace(string(left)))
				break
			}
		}
	}
}

func eventually(t *testing.T, what string, exited <-chan error, log *strings.Builder, ok func() (string, bool)) {
	t.Helper()
	for end := time.Now().Add(45 * time.Second); ; time.Sleep(time.Second) {
		select {
		case err := <-exited:
			t.Fatalf("the agent ended before %s was there: %v\n%s", what, err, log.String())
		default:
		}
		said, yes := ok()
		if yes {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("no sign of %s in 45 seconds: %s\n%s", what, said, log.String())
		}
	}
}
