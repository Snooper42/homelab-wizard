package main

import (
	"strings"
	"testing"
)

// The Notes card reads homelab notes status --json's "notes" line among the others; no vault is an empty list (not
// null, which the page would fail on), and no such line is an error rather than an empty card.
func TestNotesStatusReadsTheNotesLine(t *testing.T) {
	out := []byte(`{"schema":1,"type":"info","data":{"message":"x"}}
{"schema":1,"type":"notes","data":{"device_id":"MAC-1","vaults":[{"name":"Journal","via":"syncthing","state":"device_offline","devices":[{"id":"IPAD","name":"iPad","connected":false}],"conflicts":0,"address":"","two_syncs":false}]}}
`)
	st, err := notesStatus(out)
	if err != nil || st.DeviceID != "MAC-1" || len(st.Vaults) != 1 || st.Vaults[0].State != "device_offline" || st.Vaults[0].Devices[0].Name != "iPad" {
		t.Fatalf("notesStatus = %+v, %v", st, err)
	}
	if st.PendingDevices == nil {
		t.Error("no pending devices should be an empty list")
	}
	empty, err := notesStatus([]byte(`{"schema":1,"type":"notes","data":{"device_id":""}}` + "\n"))
	if err != nil || empty.Vaults == nil || len(empty.Vaults) != 0 {
		t.Errorf("no vaults: %+v, %v", empty, err)
	}
	if _, err := notesStatus([]byte(`{"schema":1,"type":"error","data":{"message":"Syncthing is not running"}}`)); err == nil {
		t.Error("an answer with no notes line read as an empty card")
	}
}

// Add a vault refuses a name that can't be a vault's, or a sync that isn't Syncthing or LiveSync, before anything runs
// (a's root is nowhere, so a command that ran would fail differently).
func TestAddNotesVaultRefusesBeforeRunning(t *testing.T) {
	a := &App{root: t.TempDir()}
	for _, c := range []struct{ name, via, want string }{
		{"  ", "syncthing", "name the vault"},
		{"a/b", "syncthing", "not a folder name"},
		{"Journal", "dropbox", "Syncthing or LiveSync"},
	} {
		if err := a.AddNotesVault(c.name, c.via); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("AddNotesVault(%q, %q) = %v, want %q", c.name, c.via, err, c.want)
		}
	}
}
