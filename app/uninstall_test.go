package main

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

// Each choice in Settings › This machine is its homelab uninstall flag, and
// none of them adds anything.
func TestUninstallArgs(t *testing.T) {
	for _, tc := range []struct {
		o    UninstallOptions
		want string
	}{
		{UninstallOptions{}, "uninstall"},
		{UninstallOptions{Data: true}, "uninstall --data"},
		{UninstallOptions{Data: true, Folder: true, Backups: true, App: true, EverythingElse: true}, "uninstall --data --folder --backups --app --everything-else"},
	} {
		if got := strings.Join(tc.o.args(), " "); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.o, got, tc.want)
		}
	}
}

// The plan Settings shows before an uninstall is the CLI's preview without its footer (the app asks with its own
// words); a CLI that fails and says nothing is an error, never an empty plan that looks like nothing to do.
func TestUninstallPlanIsThePreviewWithoutItsFooter(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("the launcher here is a shell script")
	}
	a, _ := testApp(t)
	script := func(body string) {
		if err := os.WriteFile(filepath.Join(a.root, "homelab"), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script(`echo "Would remove: the apps ($*)"
echo "Preview only: nothing was changed. Run again with --apply to go ahead."
`)
	plan, err := a.UninstallPlan(UninstallOptions{Data: true})
	if err != nil || plan != "Would remove: the apps (uninstall --data --no-color)" {
		t.Errorf("plan %q, %v", plan, err)
	}
	script("exit 3\n")
	if plan, err := a.UninstallPlan(UninstallOptions{}); err == nil || plan != "" {
		t.Errorf("a CLI that failed silently: plan %q, %v", plan, err)
	}
}
