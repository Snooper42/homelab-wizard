package main

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/custom"
)

func TestCommandsSendTheirOutput(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil && goruntime.GOOS != "windows" {
		t.Skip("no shell")
	}
	a, w := testApp(t, running("homelab_security", "ntfy"))
	for _, c := range []struct {
		action, target string
		apply          bool
		want           string
	}{
		{"cleanup", "volumes", false, "ran cleanup --volumes"},
		{"signups-close", "", true, "ran signups close"},
		{"drives-reconnect", "", true, "ran drives reconnect --apply"},
		{"jobs-remove", "", true, "ran schedule remove --apply"},
		{"report", "", true, "ran report"},
		{"backup", "", false, "ran backup --apply"},
		{"duplicati-setup", "", false, "ran duplicati setup --apply"},
		// AdGuard Home's page's switch: never --apply, even when asked (on and off are the change).
		{"dns-relay-on", "", true, "ran adguard relay on --no-color"},
		{"dns-relay-off", "", false, "ran adguard relay off --no-color"},
		{"dns-names-tailnet", "", true, "ran adguard names tailnet --no-color"},
		{"upgrade", "", false, "ran upgrade --apply"},
		{"upgrade-back", "", false, "ran upgrade --back --apply"},
		{"fix", "", true, "ran fix --apply"},
		{"update-all", "", false, "ran update --all"},
		{"restore-test", "", false, "ran restore-test --auto"},
		{"adopt", "ntfy", false, "ran adopt ntfy"},
		{"movein", "ntfy,sonarr", true, "ran adopt --all ntfy sonarr --apply"},
		{"sso", "mealie,vikunja", true, "ran sso setup mealie vikunja --apply"},
		{"remove", "ntfy", false, "ran remove ntfy"},
		{"remove", "ntfy", true, "ran backup --apps ntfy --apply --no-color\n\n$ homelab remove ntfy --apply\nran remove ntfy --apply"},
	} {
		if err := a.Homelab(c.action, c.target, c.apply); err != nil {
			t.Errorf("%s: %v", c.action, err)
		}
		if !strings.Contains(w.lines("cli:log"), c.want) {
			t.Errorf("%s: no %q in\n%s", c.action, c.want, w.lines("cli:log"))
		}
	}
	if len(w.sent("cli:step")) == 0 {
		t.Error("the progress steps were not sent")
	}
	for _, bad := range [][2]string{{"melt", ""}, {"adopt", "nothing-like-it"}, {"movein", "ntfy,--root"}, {"movein", ""}, {"sso", "mealie,--root"}, {"remove", "nothing-like-it"}} {
		if err := a.Homelab(bad[0], bad[1], false); err == nil {
			t.Errorf("%q succeeded", bad)
		}
	}

	if err := a.AppAction("ntfy", "restart"); err != nil || !strings.Contains(w.lines("cli:log"), "ran restart ntfy") {
		t.Fatalf("AppAction: %v", err)
	}
	if err := a.AppAction("ntfy", "rollback"); err != nil || !strings.Contains(w.lines("cli:log"), "ran rollback ntfy --apply") {
		t.Fatalf("rollback: %v", err)
	}
	if err := a.AppAction("ntfy", "undo"); err != nil || !strings.Contains(w.lines("cli:log"), "ran rollback ntfy --undo --apply") {
		t.Fatalf("undo: %v", err)
	}
	for _, bad := range [][2]string{{"ntfy", "melt"}, {"nothing-like-it", "start"}} {
		if err := a.AppAction(bad[0], bad[1]); err == nil {
			t.Errorf("AppAction %q succeeded", bad)
		}
	}
	// What is deleted for good: the one that was pressed, and never none or a flag.
	if err := a.DeleteAside("ntfy", "20261230-030000"); err != nil || !strings.Contains(w.lines("cli:log"), "ran rollback --delete=20261230-030000 --apply -- ntfy") {
		t.Fatalf("DeleteAside: %v\n%s", err, w.lines("cli:log"))
	}
	if err := a.EmptyTrash("/Volumes/Media"); err != nil || !strings.Contains(w.lines("cli:log"), "ran media empty-trash --apply -- /Volumes/Media") {
		t.Fatalf("EmptyTrash: %v\n%s", err, w.lines("cli:log"))
	}
	for _, bad := range [][2]string{{"", "20261230-030000"}, {"ntfy", ""}} {
		if err := a.DeleteAside(bad[0], bad[1]); err == nil {
			t.Errorf("DeleteAside %q succeeded", bad)
		}
	}
	if err := a.EmptyTrash(""); err == nil {
		t.Error("EmptyTrash of no drive succeeded")
	}
	if err := a.StopUntil("ntfy", "2026-11-02T21:00:00Z"); err != nil || !strings.Contains(w.lines("cli:log"), "ran stop ntfy --until 2026-11-02T21:00:00Z") {
		t.Fatalf("StopUntil: %v\n%s", err, w.lines("cli:log"))
	}
	for _, bad := range [][2]string{{"ntfy", ""}, {"nothing-like-it", "1h"}} {
		if err := a.StopUntil(bad[0], bad[1]); err == nil {
			t.Errorf("StopUntil %q succeeded", bad)
		}
	}
	for _, c := range []struct {
		setting string
		on      bool
	}{{"updates", false}, {"updates", true}, {"alerts", false}, {"alerts", true}} {
		if err := a.SetAppSetting("ntfy", c.setting, c.on); err != nil {
			t.Errorf("SetAppSetting %s %v: %v", c.setting, c.on, err)
		}
	}
	for _, bad := range [][2]string{{"ntfy", "colour"}, {"nothing-like-it", "alerts"}} {
		if err := a.SetAppSetting(bad[0], bad[1], true); err == nil {
			t.Errorf("SetAppSetting %q succeeded", bad)
		}
	}
	if log, err := a.Logs("ntfy", 0); err != nil || !strings.Contains(log, "ran logs ntfy --tail 200") {
		t.Fatalf("Logs: %q %v", log, err)
	}
	if _, err := a.Logs("nothing-like-it", 10); err == nil {
		t.Fatal("Logs of an unknown app")
	}
	if wk, err := a.Weekly(); err != nil || wk.Title != "Homelab this week: all well" {
		t.Fatalf("Weekly: %+v %v", wk, err)
	}
	if err := a.RecoveryKit(); err == nil {
		t.Fatal("RecoveryKit: the launcher failed, but no error")
	}

	if err := a.PersonAction("add", "anna", "anna@example.com", []string{"immich", "paperless"}); err != nil ||
		!strings.Contains(w.lines("cli:log"), "ran person add anna --email anna@example.com --apps immich,paperless --apply") {
		t.Fatalf("PersonAction add: %v\n%s", err, w.lines("cli:log"))
	}
	if err := a.PersonAction("welcome", "anna", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := a.PersonAction("melt", "anna", "", nil); err == nil {
		t.Fatal("an unknown person action")
	}

	if _, err := a.RunSetup("nothing-like-it"); err == nil {
		t.Fatal("RunSetup of an unknown step")
	}
	if _, err := a.RunSetupChoice("nothing-like-it", 0); err == nil {
		t.Fatal("RunSetupChoice of an unknown step")
	}
	if _, err := a.runSteps([][]string{{"status"}, {"fail"}}); err == nil || !strings.Contains(w.lines("setup:log"), "ran status") {
		t.Fatalf("runSteps: %v\n%s", err, w.lines("setup:log"))
	}
	if _, err := a.MarkSetupDone("phone", true); err != nil {
		t.Fatal(err)
	}

	w.pick = ""
	if file, err := a.Move("out"); err != nil || file != "" {
		t.Fatalf("Move cancelled: %q %v", file, err)
	}
	w.pick = filepath.Join(t.TempDir(), "move.tar")
	if file, err := a.Move("out"); err != nil || file != w.pick || !strings.Contains(w.lines("cli:log"), "ran move out --to "+w.pick+" --apply") {
		t.Fatalf("Move out: %q %v", file, err)
	}
	if _, err := a.Move("in"); err != nil || !strings.Contains(w.lines("cli:log"), "ran move in "+w.pick+" --apply") {
		t.Fatalf("Move in: %v", err)
	}
	if goruntime.GOOS != "windows" {
		restoresFromABackup(t, a, w)
	}
	if _, err := a.Move("sideways"); err == nil {
		t.Fatal("an unknown direction")
	}

	spec := custom.Spec{Name: "My Notes", Image: "example/notes:1.2", Category: "documents", Port: 3000, Description: "notes", Volumes: []string{"/data"}, Env: map[string]string{"A": "1"}}
	if _, err := a.AddCustom(spec); err != nil || !strings.Contains(w.lines("cli:log"), "ran custom add my-notes --image example/notes:1.2") {
		t.Fatalf("AddCustom: %v\n%s", err, w.lines("cli:log"))
	}
	if _, err := a.AddCustom(custom.Spec{Name: "ntfy", Image: "x", Category: "documents"}); err == nil {
		t.Fatal("a custom app named like a catalog one")
	}
}

// The second copy's buttons each run their command, a drive named like a flag included.
func TestTheSecondCopysButtons(t *testing.T) {
	a, w := testApp(t)
	for want, press := range map[string]func() error{
		"ran second-copy on --apply -- /Volumes/-Spare music tv": func() error { return a.SetSecondCopy("/Volumes/-Spare", []string{"music", "tv"}) },
		"ran second-copy off --apply":                            a.SecondCopyOff,
		"ran second-copy stop":                                   a.StopSecondCopy,
		"ran second-copy run --no-color":                         func() error { return a.MakeSecondCopy(false) },
		"ran second-copy run --let-go":                           func() error { return a.MakeSecondCopy(true) },
	} {
		if err := press(); err != nil || !strings.Contains(w.lines("second-copy"), want) {
			t.Errorf("no %q (%v) in\n%s", want, err, w.lines("second-copy"))
		}
	}
	if v := a.SecondCopy(); v.On {
		t.Errorf("on before it was set up: %+v", v)
	}
}

// A second job waits for the first: the install lock.
func TestOneJobAtATime(t *testing.T) {
	a, _ := testApp(t, running("homelab_security", "ntfy"))
	a.install.Lock()
	defer a.install.Unlock()
	if !a.busy() {
		t.Fatal("not busy while a job runs")
	}
	for name, err := range map[string]error{
		"AppAction":    a.AppAction("ntfy", "start"),
		"StopUntil":    a.StopUntil("ntfy", "1h"),
		"DeleteAside":  a.DeleteAside("ntfy", "20261230-030000"),
		"EmptyTrash":   a.EmptyTrash("/Volumes/Media"),
		"Homelab":      a.Homelab("backup", "", true),
		"PersonAction": a.PersonAction("remove", "anna", "", nil),
	} {
		if err == nil || !strings.Contains(err.Error(), "running") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := a.Install([]string{"jellyfin"}, nil); err == nil {
		t.Error("Install while another runs")
	}
	if _, err := a.RunSetup("phone"); err == nil {
		t.Error("RunSetup while another runs")
	}
	if _, err := a.RunSetupChoice("backup", 0); err == nil {
		t.Error("RunSetupChoice while another runs")
	}
	if !a.beforeClose(context.Background()) {
		t.Error("quitting while a job runs was not held back")
	}
}

func TestInstallWithNothingToStart(t *testing.T) {
	a, _ := testApp(t, running("homelab_security", "ntfy"))
	started, err := a.Install([]string{"ntfy"}, map[string]string{"TZ": "Europe/Paris"})
	if err != nil || len(started) != 0 {
		t.Fatalf("%v %v", started, err)
	}
	if core.Env(a.root)["TZ"] != "Europe/Paris" {
		t.Fatal("the settings were not saved")
	}
}

func TestWire(t *testing.T) {
	a, w := testApp(t)
	links, err := a.Wire()
	if err != nil || len(links) != 0 || len(w.sent("link")) != 0 {
		t.Fatalf("nothing running: %v %v", links, err)
	}
}

// Restore from a backup: the folder found from whatever was opened, the
// passphrase in the command's environment and never in its log, and what is
// on its own drive named.
func restoresFromABackup(t *testing.T, a *App, w *window) {
	t.Helper()
	was := w.pick
	defer func() { w.pick = was }()
	if left := a.RestoreLeft(); left.From != "" {
		t.Errorf("a restore to carry on with: %+v", left)
	}
	w.pick = ""
	if r, err := a.RestoreFolder(); err != nil || r.From != "" {
		t.Errorf("cancelled: %+v, %v", r, err)
	}
	drive := t.TempDir()
	w.pick = drive
	if _, err := a.RestoreFolder(); err == nil || !strings.Contains(err.Error(), "No homelab backup") {
		t.Errorf("an empty folder: %v", err)
	}
	from := filepath.Join(drive, "Homelab")
	for _, job := range []string{"secrets", "photos"} {
		if err := os.MkdirAll(filepath.Join(from, job), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(from, job, "duplicati-1.dlist.zip.aes"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := a.RestoreFolder(); err != nil || r.From != from {
		t.Fatalf("the drive's backups: %+v, %v", r, err)
	}
	if _, err := a.RestoreBackup(from, "wrong"); err == nil || !strings.Contains(err.Error(), "the passphrase does not open it") {
		t.Errorf("a wrong passphrase: %v", err)
	}
	notBack, err := a.RestoreBackup(from, "sesame")
	if err != nil || strings.Join(notBack, ",") != "Photos" {
		t.Errorf("restored: %v, %v", notBack, err)
	}
	log := w.lines("cli:log")
	if !strings.Contains(log, "ran rebuild "+from+" --apply") || strings.Contains(log, "sesame") {
		t.Errorf("the log:\n%s", log)
	}
}
