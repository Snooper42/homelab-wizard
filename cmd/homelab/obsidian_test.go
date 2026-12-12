package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/notescmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/notes"
	"github.com/Snooper42/homelab-wizard/internal/notes/notestest"
)

// notesHomelab is a homelab with Syncthing and CouchDB running, each a
// stand-in for its API.
func notesHomelab(t *testing.T) (root, calls string, st *notestest.Syncthing, db *notestest.CouchDB) {
	t.Helper()
	calls = clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "syncthing", Image: "lscr.io/linuxserver/syncthing:latest", Running: true, Project: "homelab_cloud", Service: "syncthing"},
		{Name: "couchdb", Image: "couchdb:3", Running: true, Project: "homelab_cloud", Service: "couchdb"},
	})
	st = &notestest.Syncthing{APIKey: "stkey-0123456789", MyID: "MACMACM-AAAAAAA"}
	db = &notestest.CouchDB{User: "admin", Password: "couch-pw-0123456789"}
	port := func(raw string) string { u, _ := url.Parse(raw); return u.Port() }
	appdata, sync := t.TempDir(), t.TempDir()
	_ = os.MkdirAll(filepath.Join(appdata, "syncthing"), 0o755)
	_ = os.WriteFile(filepath.Join(appdata, "syncthing", "config.xml"), []byte(`<configuration><gui enabled="true"><apikey>stkey-0123456789</apikey></gui></configuration>`), 0o600)
	root, _ = clitest.RepoCopy(t,
		"APPDATA_ROOT="+appdata, "SYNC_ROOT="+sync,
		"SYNCTHING_PORT="+port(st.Serve(t).URL), "COUCHDB_PORT="+port(db.Serve(t).URL),
		"COUCHDB_USER=admin", "COUCHDB_PASSWORD=couch-pw-0123456789",
		"SYNCTHING_GUI_PASSWORD=__REPLACE_ME__", "TAILSCALE_HOST=homelab.tail1234.ts.net")
	return root, calls, st, db
}

func TestNotesAddPreviewsThenMakesTheVault(t *testing.T) {
	root, _, st, db := notesHomelab(t)

	out, code := homelabCmd(t, root, "", "notes", "add", "My Vault", "--via", "syncthing")
	if code != 0 || !strings.Contains(out, "Preview only") || !strings.Contains(out, "obsidian-my-vault") {
		t.Fatalf("preview (exit %d):\n%s", code, out)
	}
	if len(st.Folders) != 0 || st.GUIPassword != "" {
		t.Fatal("a preview changed Syncthing")
	}

	out, code = homelabCmd(t, root, "", "notes", "add", "My Vault", "--via", "syncthing", "--apply")
	if code != 0 {
		t.Fatalf("add --apply (exit %d):\n%s", code, out)
	}
	if len(st.Folders) != 1 || st.Folders[0]["id"] != "obsidian-my-vault" {
		t.Errorf("folders: %v", st.Folders)
	}
	sync := envValue(t, root, "SYNC_ROOT")
	if fi, err := os.Stat(filepath.Join(sync, "Obsidian", "My Vault")); err != nil || !fi.IsDir() {
		t.Errorf("the vault's folder on this Mac: %v", err)
	}
	pw := envValue(t, root, "SYNCTHING_GUI_PASSWORD")
	if pw == "" || envfile.Placeholder.MatchString(pw) || st.GUIUser != "admin" || st.GUIPassword == "" {
		t.Errorf("Syncthing's page got no login (.env %q, Syncthing %q)", pw, st.GUIUser)
	}
	if strings.Contains(out, pw) || strings.Contains(out, "stkey-0123456789") {
		t.Errorf("a secret was printed:\n%s", out)
	}
	if !strings.Contains(out, "MACMACM-AAAAAAA") {
		t.Errorf("this Mac's device ID is missing:\n%s", out)
	}

	// LiveSync for the same vault: made, with a warning that it now syncs twice.
	out, code = homelabCmd(t, root, "", "notes", "add", "My Vault", "--via", "livesync", "--apply")
	if code != 0 || !strings.Contains(out, "Two syncs") {
		t.Fatalf("livesync add (exit %d):\n%s", code, out)
	}
	if _, ok := db.DBs["obsidian-my-vault"]; !ok {
		t.Errorf("no database: %v", db.DBs)
	}
	pass, id := envValue(t, root, notes.PassphraseKey("my-vault")), envValue(t, root, notes.IDKey("my-vault"))
	if len(pass) < 20 || !notes.ValidIDCode(id) {
		t.Errorf(".env: passphrase %d characters, ID %q", len(pass), id)
	}
	if strings.Contains(out, pass) || strings.Contains(out, id) || strings.Contains(out, "couch-pw") {
		t.Errorf("a secret was printed:\n%s", out)
	}
	// A second add keeps the vault's secrets, so its devices keep working.
	if _, code = homelabCmd(t, root, "", "notes", "add", "My Vault", "--via", "livesync", "--apply"); code != 0 || envValue(t, root, notes.PassphraseKey("my-vault")) != pass || envValue(t, root, notes.IDKey("my-vault")) != id {
		t.Error("a second add changed the vault's secrets")
	}

	for _, bad := range [][]string{{"add", "My Vault"}, {"add", "a/b", "--via", "syncthing"}, {"add", "--via", "livesync"}} {
		if out, code := homelabCmd(t, root, "", append([]string{"notes"}, bad...)...); code == 0 {
			t.Errorf("notes %v was taken:\n%s", bad, out)
		}
	}
}

func TestNotesStatusJSON(t *testing.T) {
	root, _, st, _ := notesHomelab(t)
	homelabCmd(t, root, "", "notes", "add", "Journal", "--via", "syncthing", "--apply")
	homelabCmd(t, root, "", "notes", "add", "Work", "--via", "livesync", "--apply")
	st.Devices = []map[string]string{{"deviceID": "MACMACM-AAAAAAA", "name": "homelab"}, {"deviceID": "IPAD", "name": "iPad"}}
	st.Folders[0]["devices"] = []any{map[string]any{"deviceID": "MACMACM-AAAAAAA"}, map[string]any{"deviceID": "IPAD"}}
	st.Pending = map[string]map[string]any{"PHONE-BBBBBBB": {"name": "iPhone", "address": "100.64.0.7:22000", "time": "2026-12-11T09:00:00Z"}}

	out, code := homelabCmd(t, root, "", "--json", "notes", "status")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var line struct {
		Schema int          `json:"schema"`
		Type   string       `json:"type"`
		Data   notes.Status `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &line); err != nil || line.Schema != 1 || line.Type != "notes" {
		t.Fatalf("%v:\n%s", err, out)
	}
	s := line.Data
	if s.DeviceID != "MACMACM-AAAAAAA" || len(s.PendingDevices) != 1 || s.PendingDevices[0].Name != "iPhone" {
		t.Errorf("device %q, pending %+v", s.DeviceID, s.PendingDevices)
	}
	if len(s.Vaults) != 2 {
		t.Fatalf("vaults: %+v", s.Vaults)
	}
	j, w := s.Vaults[0], s.Vaults[1]
	if j.Name != "Journal" || j.Via != "syncthing" || j.State != notes.DeviceOffline || len(j.Devices) != 1 || j.Devices[0].Name != "iPad" || j.Address != "" {
		t.Errorf("Journal: %+v", j)
	}
	if w.Name != "Work" || w.Via != "livesync" || w.State != notes.UpToDate || w.Address != "https://homelab.tail1234.ts.net:"+envValue(t, root, "COUCHDB_PORT") || w.TwoSyncs {
		t.Errorf("Work: %+v", w)
	}
	for _, secret := range []string{"stkey-0123456789", "couch-pw", envValue(t, root, notes.PassphraseKey("work"))} {
		if strings.Contains(out, secret) {
			t.Errorf("status --json holds a secret:\n%s", out)
		}
	}

	out, code = homelabCmd(t, root, "", "notes", "status")
	if code != 0 || !strings.Contains(out, "iPad offline") || !strings.Contains(out, "Up to date") || !strings.Contains(out, "Waiting to join: iPhone (PHONE)") {
		t.Errorf("status (exit %d):\n%s", code, out)
	}
}

// With CouchDB and Syncthing stopped, the vaults still show, as Not running.
func TestNotesStatusWithTheAppsStopped(t *testing.T) {
	root, _, _, _ := notesHomelab(t)
	homelabCmd(t, root, "", "notes", "add", "Journal", "--via", "syncthing", "--apply")
	homelabCmd(t, root, "", "notes", "add", "Work", "--via", "livesync", "--apply")
	clitest.FakeDocker(t, nil)
	out, code := homelabCmd(t, root, "", "--json", "notes", "status")
	var line struct{ Data notes.Status }
	if err := json.Unmarshal([]byte(out), &line); code != 0 || err != nil {
		t.Fatalf("exit %d, %v:\n%s", code, err, out)
	}
	if len(line.Data.Vaults) != 2 || line.Data.Vaults[0].State != notes.NotRunning || line.Data.Vaults[1].State != notes.NotRunning || line.Data.DeviceID != "" {
		t.Errorf("%+v", line.Data)
	}
}

// The Setup URI holds CouchDB's login and the vault's passphrase: it is
// printed only to a Terminal, and the generator gets them by name from
// the environment, never on its command line.
func TestNotesSetupURIOnlyInATerminal(t *testing.T) {
	root, calls, _, _ := notesHomelab(t)
	homelabCmd(t, root, "", "notes", "add", "Work", "--via", "livesync", "--apply")

	notescmd.StdoutIsTerminal = func() bool { return false }
	out, code := homelabCmd(t, root, "", "notes", "setup-uri", "Work")
	if code == 0 || !strings.Contains(out, "only in a terminal on this computer") || strings.Contains(out, "setuplivesync") {
		t.Fatalf("not a terminal (exit %d):\n%s", code, out)
	}
	notescmd.StdoutIsTerminal = func() bool { return true }
	t.Cleanup(func() { notescmd.StdoutIsTerminal = func() bool { return false } })
	if out, code = homelabCmd(t, root, "", "--json", "notes", "setup-uri", "Work"); code == 0 || strings.Contains(out, "setuplivesync") {
		t.Fatalf("--json (exit %d):\n%s", code, out)
	}
	if out, code = homelabCmd(t, root, "", "notes", "setup-uri", "Other"); code == 0 || !strings.Contains(out, "--via livesync") {
		t.Errorf("a vault never added (exit %d):\n%s", code, out)
	}

	_ = os.MkdirAll(filepath.Join(root, "config", "couchdb", "setup-uri"), 0o755)
	if out, code = homelabCmd(t, root, "", "notes", "setup-uri", "Work"); code == 0 || !strings.Contains(out, "generator is missing") {
		t.Errorf("no generator (exit %d):\n%s", code, out)
	}
	src, _ := os.ReadFile(filepath.Join(clitest.RepoDir(), "config", "couchdb", "setup-uri", "generate_setup_uri.ts"))
	_ = os.WriteFile(filepath.Join(root, "config", "couchdb", "setup-uri", "generate_setup_uri.ts"), src, 0o644)

	out, code = homelabCmd(t, root, "", "notes", "setup-uri", "Work")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "given=LIVESYNC_HOST,LIVESYNC_DB,LIVESYNC_USER,LIVESYNC_PASS,LIVESYNC_PASSPHRASE,id_recovery_code") {
		t.Errorf("the generator did not get all six:\n%s", out)
	}
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, "-e LIVESYNC_PASS ") || !strings.Contains(log, notescmd.SetupImage) {
		t.Errorf("docker run:\n%s", log)
	}
	for _, secret := range []string{"couch-pw-0123456789", envValue(t, root, notes.PassphraseKey("work")), envValue(t, root, notes.IDKey("work"))} {
		if strings.Contains(log, secret) {
			t.Errorf("a secret is on docker's command line:\n%s", log)
		}
	}
	if os.Getenv("LIVESYNC_PASS") != "" {
		t.Error("the password stayed in this process's environment")
	}
}

// Accept: a preview first, then the device that asked is added with every vault; one that never asked is refused.
func TestNotesAcceptAddsADeviceThatAsked(t *testing.T) {
	root, _, st, _ := notesHomelab(t)
	if _, code := homelabCmd(t, root, "", "notes", "add", "Journal", "--via", "syncthing", "--apply"); code != 0 {
		t.Fatal("add failed")
	}
	ipad := "IPADIPA-BBBBBBB-CCCCCCC"
	st.Pending = map[string]map[string]any{ipad: {"name": "iPad", "address": "100.64.0.7:22000", "time": "2026-12-11T10:00:00Z"}}

	out, code := homelabCmd(t, root, "", "notes", "accept", "STRANGE-1111111")
	if code == 0 || !strings.Contains(out, "hasn't asked to connect") {
		t.Fatalf("a device that never asked (exit %d):\n%s", code, out)
	}
	out, code = homelabCmd(t, root, "", "notes", "accept", strings.ToLower(ipad))
	if code != 0 || !strings.Contains(out, "Preview only") || !strings.Contains(out, "iPad") {
		t.Fatalf("preview (exit %d):\n%s", code, out)
	}
	if len(st.Devices) != 0 {
		t.Fatal("a preview added the device")
	}
	out, code = homelabCmd(t, root, "", "notes", "accept", ipad, "--apply")
	if code != 0 || !strings.Contains(out, "iPad added, with Journal") {
		t.Fatalf("accept --apply (exit %d):\n%s", code, out)
	}
	if len(st.Devices) != 1 || st.Devices[0]["deviceID"] != ipad {
		t.Errorf("devices: %v", st.Devices)
	}
}
