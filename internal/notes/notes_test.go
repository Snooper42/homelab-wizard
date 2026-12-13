package notes_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/notes"
	"github.com/Snooper42/homelab-wizard/internal/notes/notestest"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

func TestSlugAndNames(t *testing.T) {
	for in, want := range map[string]string{
		"My Vault":         "my-vault",
		"  Work -- 2026 ":  "work-2026",
		"Café notes":       "caf-notes",
		"Notes_(Personal)": "notes-personal",
		"!!!":              "",
	} {
		if got := notes.Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"", " Vault", "a/b", "..", `a\b`, "!!!", "tab\there", strings.Repeat("x", 101)} {
		if notes.CheckName(bad) == nil {
			t.Errorf("CheckName(%q) took it", bad)
		}
	}
	if err := notes.CheckName("My Vault"); err != nil {
		t.Error(err)
	}
	if notes.FolderID("My Vault") != "obsidian-my-vault" || notes.Database("My Vault") != "obsidian-my-vault" {
		t.Error("the folder ID and the database are obsidian-<slug>")
	}
}

// A vault's secrets in .env are marked secret by their names, so they are
// redacted from reports, logs and the phone like any password.
func TestLiveSyncKeysAreSecret(t *testing.T) {
	for _, k := range []string{notes.PassphraseKey("my-vault"), notes.IDKey("my-vault")} {
		if !strings.HasPrefix(k, "LIVESYNC_MY_VAULT_") || !settings.IsSecret(k, "") {
			t.Errorf("%s is not taken for a secret", k)
		}
	}
	code, err := notes.NewIDCode()
	if err != nil || !notes.ValidIDCode(code) {
		t.Fatalf("NewIDCode = %q, %v", code, err)
	}
	for _, bad := range []string{"", "sls-id-v1:abc", "sls-id-v2:" + strings.Repeat("a", 64), "sls-id-v1:" + strings.Repeat("A", 64), "sls-id-v1:" + strings.Repeat("g", 64)} {
		if notes.ValidIDCode(bad) {
			t.Errorf("ValidIDCode(%q)", bad)
		}
	}
}

func TestSyncthingAPIKeyIsTheGUIs(t *testing.T) {
	dir := t.TempDir()
	if _, err := notes.SyncthingAPIKey(dir); err == nil {
		t.Error("no config.xml should be an error")
	}
	xml := `<configuration><device id="X"></device><gui enabled="true" tls="false">
        <address>0.0.0.0:8384</address>
        <apikey>abcDEF123</apikey>
    </gui></configuration>`
	_ = os.WriteFile(filepath.Join(dir, "config.xml"), []byte(xml), 0o600)
	if key, err := notes.SyncthingAPIKey(dir); err != nil || key != "abcDEF123" {
		t.Errorf("key = %q, %v", key, err)
	}
	_ = os.WriteFile(filepath.Join(dir, "config.xml"), []byte(`<configuration><gui></gui><ApiKey>arr</ApiKey></configuration>`), 0o600)
	if _, err := notes.SyncthingAPIKey(dir); err == nil {
		t.Error("an *arr-style <ApiKey> is not Syncthing's")
	}
}

func TestAddFolderMakesTheVaultsFolderOnce(t *testing.T) {
	fake := &notestest.Syncthing{APIKey: "k", MyID: "MAC-1", IgnoresRefused: 2}
	st := &notes.Syncthing{URL: fake.Serve(t).URL, APIKey: "k", Retry: time.Millisecond}
	ctx := context.Background()
	added, err := st.AddFolder(ctx, "My Vault", notes.FolderPath("My Vault"))
	if err != nil || !added {
		t.Fatalf("AddFolder = %v, %v", added, err)
	}
	if len(fake.Folders) != 1 {
		t.Fatalf("folders: %v", fake.Folders)
	}
	f := fake.Folders[0]
	if f["id"] != "obsidian-my-vault" || f["label"] != "My Vault" || f["path"] != "/data/Obsidian/My Vault" {
		t.Errorf("folder: %v", f)
	}
	v := f["versioning"].(map[string]any)
	if v["type"] != "staggered" || v["params"].(map[string]any)["maxAge"] != "31536000" {
		t.Errorf("versioning: %v", v)
	}
	if devs := f["devices"].([]any); len(devs) != 1 || devs[0].(map[string]any)["deviceID"] != "MAC-1" {
		t.Errorf("shared with %v, want this Mac only", devs)
	}
	// Refused twice while the folder started, then taken.
	if !reflect.DeepEqual(fake.Ignores["obsidian-my-vault"], notes.Ignored) {
		t.Errorf("ignores: %v", fake.Ignores)
	}
	added, err = st.AddFolder(ctx, "My Vault", notes.FolderPath("My Vault"))
	if err != nil || added || len(fake.Folders) != 1 {
		t.Errorf("a second add made another folder (%v, %v, %d)", added, err, len(fake.Folders))
	}
	// A wrong key is an error, not a silent nothing.
	bad := &notes.Syncthing{URL: st.URL, APIKey: "wrong"}
	if _, err := bad.AddFolder(ctx, "Other", notes.FolderPath("Other")); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("wrong key: %v", err)
	}
}

func TestAddFolderGivesUpWhenIgnoresStayRefused(t *testing.T) {
	fake := &notestest.Syncthing{APIKey: "k", MyID: "MAC-1", IgnoresRefused: 99}
	st := &notes.Syncthing{URL: fake.Serve(t).URL, APIKey: "k", Retry: time.Millisecond}
	if _, err := st.AddFolder(context.Background(), "V", notes.FolderPath("V")); err == nil {
		t.Error("ignores never taken should be an error")
	}
}

func TestGUIPasswordOnlyWhenNone(t *testing.T) {
	fake := &notestest.Syncthing{APIKey: "k"}
	st := &notes.Syncthing{URL: fake.Serve(t).URL, APIKey: "k"}
	ctx := context.Background()
	set, err := st.EnsureGUIPassword(ctx, "admin", "s3cretpass")
	if err != nil || !set || fake.GUIUser != "admin" || fake.GUIPassword == "" {
		t.Fatalf("set = %v, %v (%q)", set, err, fake.GUIUser)
	}
	was := fake.GUIPassword
	if set, err = st.EnsureGUIPassword(ctx, "admin", "another"); err != nil || set || fake.GUIPassword != was {
		t.Errorf("a login already set was replaced (%v, %v)", set, err)
	}
}

func TestSyncthingVaultsStates(t *testing.T) {
	root := t.TempDir()
	seen := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	fake := &notestest.Syncthing{
		APIKey: "k", MyID: "MAC",
		Devices:   []map[string]string{{"deviceID": "MAC", "name": "homelab"}, {"deviceID": "IPAD", "name": "iPad"}, {"deviceID": "PHONE", "name": "iPhone"}},
		Connected: map[string]bool{"IPAD": true},
		LastSeen:  map[string]time.Time{"IPAD": seen},
		Pending:   map[string]map[string]any{"NEW-AAAA": {"name": "Work iPad", "address": "100.64.0.9:22000", "time": seen}},
		Need:      map[string]int{"obsidian-busy/IPAD": 3},
	}
	folder := func(id, label string, devices ...string) map[string]any {
		var ds []any
		for _, d := range append([]string{"MAC"}, devices...) {
			ds = append(ds, map[string]any{"deviceID": d})
		}
		return map[string]any{"id": id, "label": label, "path": "/data/Obsidian/" + label, "devices": ds}
	}
	fake.Folders = []map[string]any{
		folder("obsidian-calm", "Calm", "IPAD"),
		folder("obsidian-busy", "Busy", "IPAD"),
		folder("obsidian-away", "Away", "IPAD", "PHONE"),
		folder("obsidian-clash", "Clash", "IPAD"),
		folder("photos", "Photos", "IPAD"), // not a vault
	}
	// The vault kept outside SYNC_ROOT (NOTES_FOLDER), seen at /vault.
	notesVault := folder("obsidian-notes", "Notes", "IPAD")
	notesVault["path"] = notes.VaultPath
	fake.Folders = append(fake.Folders, notesVault)
	outside := filepath.Join(t.TempDir(), "Proton Drive", "Notes")
	_ = os.MkdirAll(outside, 0o755)
	_ = os.WriteFile(filepath.Join(outside, "n.sync-conflict-20261210-101010-IPAD.md"), []byte("x"), 0o644)
	// A folder of that name under SYNC_ROOT is not the one shared.
	_ = os.MkdirAll(notes.HostPath(root, "Notes"), 0o755)
	clash := notes.HostPath(root, "Clash")
	_ = os.MkdirAll(filepath.Join(clash, "sub"), 0o755)
	_ = os.MkdirAll(filepath.Join(clash, ".stversions"), 0o755)
	_ = os.MkdirAll(filepath.Join(clash, ".obsidian", "plugins", "obsidian-livesync"), 0o755)
	for _, f := range []string{"a.md", "a.sync-conflict-20261210-101010-IPAD.md", "sub/b.sync-conflict-20261210-101011-IPAD.md", ".stversions/c.sync-conflict-20261201-000000-IPAD.md"} {
		_ = os.WriteFile(filepath.Join(clash, f), []byte("x"), 0o644)
	}
	st := &notes.Syncthing{URL: fake.Serve(t).URL, APIKey: "k"}
	me, vaults, pending, err := st.Vaults(context.Background(), root, outside)
	if err != nil {
		t.Fatal(err)
	}
	if me != "MAC" || len(pending) != 1 || pending[0].ID != "NEW-AAAA" || pending[0].Name != "Work iPad" {
		t.Errorf("me %q, pending %+v", me, pending)
	}
	got := map[string]notes.Vault{}
	for _, v := range vaults {
		got[v.Name] = v
	}
	if len(got) != 5 {
		t.Fatalf("vaults: %+v", vaults)
	}
	want := map[string]string{"Notes": notes.Conflicts, "Calm": notes.UpToDate, "Busy": notes.Syncing, "Away": notes.DeviceOffline, "Clash": notes.Conflicts}
	for name, state := range want {
		if got[name].State != state || got[name].Via != notes.ViaSyncthing {
			t.Errorf("%s: %s via %s, want %s", name, got[name].State, got[name].Via, state)
		}
	}
	if n := got["Notes"]; n.Conflicts != 1 || n.TwoSyncs {
		t.Errorf("Notes, outside SYNC_ROOT: %d conflicts, two syncs %v", n.Conflicts, n.TwoSyncs)
	}
	if c := got["Clash"]; c.Conflicts != 2 || !c.TwoSyncs {
		t.Errorf("Clash: %d conflicts (old versions left out), two syncs %v", c.Conflicts, c.TwoSyncs)
	}
	calm := got["Calm"]
	if len(calm.Devices) != 1 || calm.Devices[0].Name != "iPad" || !calm.Devices[0].Connected || calm.Devices[0].LastSeen == nil || !calm.Devices[0].LastSeen.Equal(seen) {
		t.Errorf("Calm's devices: %+v", calm.Devices)
	}
	for _, d := range got["Away"].Devices {
		if d.Name == "iPhone" && (d.Connected || d.LastSeen != nil) {
			t.Errorf("a device never seen has no last_seen: %+v", d)
		}
	}
}

func TestCouchDBVaults(t *testing.T) {
	fake := &notestest.CouchDB{User: "admin", Password: "pw-123456"}
	db := &notes.CouchDB{URL: fake.Serve(t).URL, User: "admin", Password: "pw-123456"}
	ctx := context.Background()
	created, err := db.Create(ctx, "My Vault")
	if err != nil || !created {
		t.Fatalf("Create = %v, %v", created, err)
	}
	if created, err = db.Create(ctx, "My Vault"); err != nil || created {
		t.Errorf("a database there already: %v, %v", created, err)
	}
	if !db.Has(ctx, "My Vault") || db.Has(ctx, "Other") {
		t.Error("Has")
	}
	_, _ = db.Create(ctx, "Busy")
	fake.DBs["obsidian-my-vault"]["note1"] = map[string]any{"_conflicts": []string{"2-abc"}}
	fake.DBs["obsidian-my-vault"]["note2"] = map[string]any{}
	fake.DBs["unrelated"] = map[string]map[string]any{}
	fake.Tasks = []map[string]string{{"type": "indexer", "database": "shards/00000000-7fffffff/obsidian-busy.1765000000"}}
	vaults, err := db.Vaults(ctx, "https://homelab.tail.ts.net:5984")
	if err != nil {
		t.Fatal(err)
	}
	if len(vaults) != 2 {
		t.Fatalf("vaults: %+v", vaults)
	}
	busy, mine := vaults[0], vaults[1]
	if mine.Name != "My Vault" || mine.State != notes.Conflicts || mine.Conflicts != 1 || mine.Via != notes.ViaLiveSync || mine.Address != "https://homelab.tail.ts.net:5984" {
		t.Errorf("My Vault: %+v", mine)
	}
	if busy.Name != "Busy" || busy.State != notes.Syncing {
		t.Errorf("Busy: %+v", busy)
	}
	wrong := &notes.CouchDB{URL: db.URL, User: "admin", Password: "nope"}
	if _, err := wrong.Create(ctx, "X"); err == nil || !strings.Contains(err.Error(), ".env") || strings.Contains(err.Error(), "nope") {
		t.Errorf("a refused login says where it comes from, never what it is: %v", err)
	}
}

// Accept adds only a device that asked, and shares every vault with it, once; a folder's other settings stay.
func TestAcceptDeviceSharesEveryVaultOnce(t *testing.T) {
	ipad := "IPAD-AAAAAAA-BBBBBBB"
	fake := &notestest.Syncthing{APIKey: "k", MyID: "MAC-1",
		Pending: map[string]map[string]any{ipad: {"name": "iPad", "address": "100.64.0.7:22000", "time": "2026-12-11T10:00:00Z"}},
		Folders: []map[string]any{
			{"id": "obsidian-journal", "label": "Journal", "path": "/data/Obsidian/Journal", "rescanIntervalS": 3600.0, "devices": []any{map[string]any{"deviceID": "MAC-1"}}},
			{"id": "obsidian-work", "label": "Work", "path": "/data/Obsidian/Work", "devices": []any{map[string]any{"deviceID": "MAC-1"}}},
			{"id": "photos", "label": "Photos", "path": "/data/Photos", "devices": []any{map[string]any{"deviceID": "MAC-1"}}},
		}}
	st := &notes.Syncthing{URL: fake.Serve(t).URL, APIKey: "k"}
	ctx := context.Background()
	if _, _, err := st.AcceptDevice(ctx, "STRANGER-1"); !errors.Is(err, notes.ErrNotPending) {
		t.Fatalf("a device that never asked: %v", err)
	}
	if len(fake.Devices) != 0 {
		t.Fatalf("a device was added that never asked: %v", fake.Devices)
	}
	name, shared, err := st.AcceptDevice(ctx, ipad)
	if err != nil || name != "iPad" || !reflect.DeepEqual(shared, []string{"Journal", "Work"}) {
		t.Fatalf("AcceptDevice = %q, %v, %v", name, shared, err)
	}
	if len(fake.Devices) != 1 || fake.Devices[0]["deviceID"] != ipad || fake.Devices[0]["name"] != "iPad" {
		t.Errorf("devices: %v", fake.Devices)
	}
	ids := func(f map[string]any) []string {
		var out []string
		for _, d := range f["devices"].([]any) {
			out = append(out, d.(map[string]any)["deviceID"].(string))
		}
		return out
	}
	for _, f := range fake.Folders[:2] {
		if got := ids(f); !reflect.DeepEqual(got, []string{"MAC-1", ipad}) {
			t.Errorf("%s shared with %v", f["id"], got)
		}
	}
	if got := ids(fake.Folders[2]); !reflect.DeepEqual(got, []string{"MAC-1"}) {
		t.Errorf("a folder that isn't a vault was shared too: %v", got)
	}
	if fake.Folders[0]["rescanIntervalS"] != 3600.0 || fake.Folders[0]["path"] != "/data/Obsidian/Journal" {
		t.Errorf("the folder's other settings changed: %v", fake.Folders[0])
	}
	// Accepted: no longer waiting, so a second Accept is refused rather than sharing again.
	if _, _, err := st.AcceptDevice(ctx, ipad); !errors.Is(err, notes.ErrNotPending) {
		t.Errorf("a second accept: %v", err)
	}
}
