package health

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHeartbeat(t *testing.T) {
	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(data)
	}))
	defer srv.Close()
	if err := Heartbeat(context.Background(), srv.Client(), srv.URL+"/abc/", nil); err != nil || path != "/abc" {
		t.Fatalf("ok ping: %v %s", err, path)
	}
	if err := Heartbeat(context.Background(), srv.Client(), srv.URL+"/abc", []string{"docker engine: OrbStack is not running"}); err != nil || path != "/abc/fail" || body != "docker engine: OrbStack is not running" {
		t.Fatalf("fail ping: %v %s %q", err, path, body)
	}
}

// An address that can't be read is said without repeating it: it goes in the watchdog's log.
func TestAMistypedHeartbeatIsNotRepeated(t *testing.T) {
	err := Heartbeat(context.Background(), http.DefaultClient, "https://hc-ping.com/made-up-ping-key\x7f", nil)
	if err == nil || strings.Contains(err.Error(), "made-up-ping-key") {
		t.Errorf("got %v", err)
	}
}
