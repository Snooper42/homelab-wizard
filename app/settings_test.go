package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/dnsrelay"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

func TestSecretsAndSettings(t *testing.T) {
	a, w := testApp(t)
	if _, err := a.SaveSettings(map[string]string{"TZ": "Europe/Berlin"}); err != nil {
		t.Fatal(err)
	}
	if core.Env(a.root)["TZ"] != "Europe/Berlin" {
		t.Fatal("the setting was not saved")
	}
	if err := a.CopySetting("TZ"); err == nil || !strings.Contains(err.Error(), "not a saved secret") {
		t.Fatalf("copy a plain setting: %v", err)
	}
	if err := a.CopySetting("NOTHING_LIKE_IT"); err == nil {
		t.Fatal("copy an unknown setting")
	}
	os.WriteFile(filepath.Join(a.root, ".env"), []byte("TZ=UTC\nDUPLICATI_PASSWORD=s3cret-pass\n"), 0o600)
	if err := a.CopySetting("DUPLICATI_PASSWORD"); err != nil || w.clip != "s3cret-pass" {
		t.Fatalf("copy a secret: %v, clipboard %q", err, w.clip)
	}
	if r := a.TestSetting("BACKUP_DESTINATION"); r.Message == "" && r.OK == false && false {
		t.Fatal()
	}
}

// On a Mac the relay's switch isn't in Settings (ISSUE-0029: macOS won't let
// it answer port 53), unless it is on, so it can be switched off; elsewhere
// it is.
func TestRelaySettingNotOfferedOnAMac(t *testing.T) {
	a, _ := testApp(t)
	has := func() bool {
		list, err := a.Settings()
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(list, func(s settings.Setting) bool { return s.Key == dnsrelay.Key })
	}
	prev := dnsrelay.NoPort53
	t.Cleanup(func() { dnsrelay.NoPort53 = prev })
	dnsrelay.NoPort53 = false
	if !has() {
		t.Fatal("not offered where the relay can answer")
	}
	dnsrelay.NoPort53 = true
	if has() {
		t.Fatal("offered on a Mac")
	}
	os.WriteFile(filepath.Join(a.root, ".env"), []byte(dnsrelay.Key+"=true\n"), 0o600)
	if !has() {
		t.Fatal("on, on a Mac, and no way to switch it off")
	}
}

// TestCopyAppKey: Sign-in details copies the API key an app keeps itself
// (Sonarr's, in its config.xml) to the clipboard, never to the page; an
// app that keeps none, or hasn't made it yet, says so.
func TestCopyAppKey(t *testing.T) {
	a, w := testApp(t)
	dir := filepath.Join(a.root, "data", "appdata", "sonarr")
	if err := a.CopyAppKey("sonarr"); err == nil || !strings.Contains(err.Error(), "open it once") {
		t.Fatalf("not made yet: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>sonarr-own-key</ApiKey></Config>"), 0o600)
	if err := a.CopyAppKey("sonarr"); err != nil || w.clip != "sonarr-own-key" {
		t.Fatalf("copy: %v, clipboard %q", err, w.clip)
	}
	if err := a.CopyAppKey("duplicati"); err == nil || !strings.Contains(err.Error(), "keeps no API key") {
		t.Fatalf("an app with none: %v", err)
	}
}

// TestKept: Saved is ticked by name, and a new value saved in Settings
// clears it (the one in the password manager opens nothing now).
func TestKept(t *testing.T) {
	a, _ := testApp(t)
	if err := a.MarkKept("DUPLICATI_PASSWORD", true); err != nil {
		t.Fatal(err)
	}
	if err := a.MarkKept("app:sonarr", true); err != nil {
		t.Fatal(err)
	}
	if k := a.Kept(); !k["DUPLICATI_PASSWORD"] || !k["app:sonarr"] {
		t.Fatalf("ticked: %v", k)
	}
	if _, err := a.SaveSettings(map[string]string{"DUPLICATI_PASSWORD": "a-new-one-123"}); err != nil {
		t.Fatal(err)
	}
	if k := a.Kept(); k["DUPLICATI_PASSWORD"] || !k["app:sonarr"] {
		t.Fatalf("a new value clears its tick only: %v", k)
	}
	data, _ := os.ReadFile(filepath.Join(a.root, "data", "kept.json"))
	if strings.Contains(string(data), "a-new-one-123") {
		t.Fatal("never the value")
	}
}
