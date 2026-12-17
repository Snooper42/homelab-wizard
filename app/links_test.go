package main

import "testing"

func TestLinksView(t *testing.T) {
	v, err := linksView([]byte("{\"schema\":1,\"type\":\"progress\"}\n{\"schema\":1,\"type\":\"links\",\"data\":{\"installed\":true,\"links\":{\"reached\":true,\"playing\":12,\"words\":\"Playing\"}}}\n"))
	if err != nil || !v.Installed || v.Links == nil || v.Links.Playing != 12 || v.Links.Words != "Playing" {
		t.Fatalf("%+v, %v", v, err)
	}
	if v, err := linksView([]byte(`{"schema":1,"type":"links","data":{"installed":false}}`)); err != nil || v.Installed || v.Links != nil {
		t.Fatalf("not installed: %+v, %v", v, err)
	}
	if _, err := linksView([]byte("")); err == nil {
		t.Fatal("no line, no error")
	}
}
