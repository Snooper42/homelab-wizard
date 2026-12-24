package companion

import "testing"

// The Notes card reads homelab notes status --json's "notes" line among the others; no vault is an empty list (not
// null, which the page would fail on), and no such line is an error rather than an empty card.
func TestNotesStatusReadsTheNotesLine(t *testing.T) {
	out := []byte(`{"schema":1,"type":"info","data":{"message":"x"}}
{"schema":1,"type":"notes","data":{"device_id":"MAC-1","vaults":[{"name":"Journal","via":"syncthing","state":"device_offline","devices":[{"id":"IPAD","name":"iPad","connected":false}],"conflicts":0,"address":"","two_syncs":false}]}}
`)
	st, err := NotesStatus(out)
	if err != nil || st.DeviceID != "MAC-1" || len(st.Vaults) != 1 || st.Vaults[0].State != "device_offline" || st.Vaults[0].Devices[0].Name != "iPad" {
		t.Fatalf("NotesStatus = %+v, %v", st, err)
	}
	if st.PendingDevices == nil {
		t.Error("no pending devices should be an empty list")
	}
	empty, err := NotesStatus([]byte(`{"schema":1,"type":"notes","data":{"device_id":""}}` + "\n"))
	if err != nil || empty.Vaults == nil || len(empty.Vaults) != 0 {
		t.Errorf("no vaults: %+v, %v", empty, err)
	}
	if _, err := NotesStatus([]byte(`{"schema":1,"type":"error","data":{"message":"Syncthing is not running"}}`)); err == nil {
		t.Error("an answer with no notes line read as an empty card")
	}
}
