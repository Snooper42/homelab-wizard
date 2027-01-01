package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// Connect apps reads Kapowarr's own log for what its "Internal Server Error" was, and says only that: the log around it
// has the keys it was sent.
func TestWireSaysWhyKapowarrFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/auth":
			io.WriteString(w, `{"result": {"api_key": "kapowarrs-own-key"}}`)
		case r.Method == http.MethodGet:
			io.WriteString(w, `{"result": {"auth_username": ""}}`)
		default:
			w.WriteHeader(http.StatusInternalServerError)
			io.WriteString(w, `{"error": "InternalError", "result": {}}`)
		}
	}))
	defer srv.Close()
	_, port, _ := strings.Cut(strings.TrimPrefix(srv.URL, "http://"), ":")
	defer func(d time.Duration) { appscmd.WireWait = d }(appscmd.WireWait)
	appscmd.WireWait = time.Millisecond
	root, _ := clitest.RepoCopy(t, "KAPOWARR_USER=owner", "KAPOWARR_PASSWORD=a-made-up-password", "KAPOWARR_PORT="+port,
		"COMICVINE_API_KEY=a-made-up-vine-key", "DOWNLOADS_ROOT="+t.TempDir())
	calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "kapowarr", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "kapowarr"}})
	t.Setenv("FAKE_LOG", "[10:00:00][INFO] Settings changed: {'comicvine_api_key': 'a-made-up-vine-key', 'x': 'kapowarrs-own-key'}\n"+
		"\x1b[1;31:40m[10:00:01][ERROR] Exception on /api/settings [PUT]\nTraceback (most recent call last):\n"+
		"sqlite3.OperationalError: disk I/O error\x1b[0m\n")
	out, _ := homelabCmd(t, root, "", "wire", "--apply")
	if !strings.Contains(out, "Kapowarr can't write its database (disk I/O error): restart Kapowarr, then connect again") {
		t.Errorf("doesn't say why:\n%s", out)
	}
	for _, secret := range []string{"a-made-up-vine-key", "kapowarrs-own-key", "a-made-up-password", "Traceback", "Settings changed"} {
		if strings.Contains(out, secret) {
			t.Errorf("shows %q:\n%s", secret, out)
		}
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "logs --since 1m --tail 400 kapowarr") {
		t.Errorf("its log wasn't read:\n%s", log)
	}
}
