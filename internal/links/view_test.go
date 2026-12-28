package links

import "testing"

func TestReadView(t *testing.T) {
	v, err := ReadView([]byte("{\"schema\":1,\"type\":\"progress\"}\n{\"schema\":1,\"type\":\"links\",\"data\":{\"installed\":true,\"links\":{\"reached\":true,\"playing\":12,\"words\":\"Playing\"}}}\n"))
	if err != nil || !v.Installed || v.Links == nil || v.Links.Playing != 12 || v.Links.Words != "Playing" {
		t.Fatalf("%+v, %v", v, err)
	}
	if v, err := ReadView([]byte(`{"schema":1,"type":"links","data":{"installed":false}}`)); err != nil || v.Installed || v.Links != nil {
		t.Fatalf("not installed: %+v, %v", v, err)
	}
	if _, err := ReadView(nil); err == nil {
		t.Fatal("no line, no error")
	}
}
