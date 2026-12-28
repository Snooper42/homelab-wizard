package main

import (
	"errors"
	"testing"
)

func TestBestView(t *testing.T) {
	line := []byte(`{"schema":1,"type":"links-best","data":{"on":true,"status":{"key":true,"waiting":[{"app":"sonarr","name":"Show","season":0}],"done":[]}}}`)
	d, err := bestView(line, nil)
	if err != nil || !d.On || d.Status == nil || !d.Status.Key || len(d.Status.Waiting) != 1 || d.Status.Waiting[0].Season == nil {
		t.Fatalf("%+v, %v", d, err)
	}
	if _, err := bestView([]byte(`{"schema":1,"type":"error","data":{"message":"Decypharr isn't running in the homelab"}}`), errors.New("exit 1")); err == nil || err.Error() != "Decypharr isn't running in the homelab" {
		t.Fatalf("why it failed: %v", err)
	}
	if _, err := bestView(nil, nil); err == nil {
		t.Fatal("no line, no error")
	}
}
