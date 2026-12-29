//go:build forreal

package selfupdate

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// After an update the background job is started again from its real sign-in entry: its own program, given its script
// whole though the folder has an accent and a space, and no Windows command prompt left open beside it.
func TestAgentStartsAfterAnUpdateForReal(t *testing.T) {
	const runKey, value = `Software\Microsoft\Windows\CurrentVersion\Run`, "homelab-agent"
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if _, _, err := k.GetStringValue(value); err == nil {
		t.Fatal("a homelab is installed here: this test needs a machine without one")
	}

	dir := filepath.Join(t.TempDir(), "José Núñez")
	app, jobs := filepath.Join(dir, "Homelab"), filepath.Join(dir, "jobs")
	keep(t, filepath.Join(app, "homelab-wizard.exe"), "old")
	script := filepath.Join(jobs, "homelab-agent.cmd")
	keep(t, script, "@echo off\r\n")
	// In the starter's place, a program with no window that writes down what it was given and stays, as it does.
	src := filepath.Join(dir, "starter", "main.go")
	keep(t, src, `package main

import (
	"os"
	"strings"
	"time"
)

func main() {
	os.WriteFile(os.Args[0]+".args", []byte(strings.Join(os.Args[1:], "\n")), 0o644)
	time.Sleep(time.Minute)
}
`)
	starter := filepath.Join(jobs, "starter.exe") // outside the app's folder, whose programs the update stops
	if out, err := exec.Command("go", "build", "-ldflags", "-H=windowsgui", "-o", starter, src).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := k.SetStringValue(value, `"`+starter+`" "`+script+`"`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("taskkill", "/F", "/T", "/IM", "starter.exe").Run()
		if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
			_ = k.DeleteValue(value)
			k.Close()
		}
	})

	staged := filepath.Join(dir, "update", portable())
	keep(t, staged, "")
	f, err := os.Create(staged)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, _ := z.Create("homelab-wizard.exe")
	_, _ = w.Write([]byte("new"))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := swapWindows(Installed{Kind: KindWindowsPortable, Path: app}, gone(t), staged, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job's program", func() bool { return read(starter+".args") != "" })
	if got := read(starter + ".args"); got != script {
		t.Errorf("started with %q, want its script %q", got, script)
	}
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
		"@(Get-CimInstance Win32_Process | Where-Object { $_.Name -eq 'cmd.exe' -and $_.CommandLine -and $_.CommandLine.Contains('homelab-agent.cmd') }).Count").CombinedOutput()
	if n := strings.TrimSpace(string(out)); err != nil || n != "0" {
		t.Errorf("command prompts beside the job: %q (%v)", n, err)
	}
}
