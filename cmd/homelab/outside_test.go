package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// A stack run outside the homelab (data/outside.json) is checked and
// alerted about by the watchdog, never restarted, and its Radarr isn't
// taken for the homelab's.
func TestWatchdogChecksAnOutsideStack(t *testing.T) {
	var mu sync.Mutex
	var downs []string
	ntfy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Title") == core.DownTitle {
			downs = append(downs, string(body))
		}
	}))
	defer ntfy.Close()
	plex := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer plex.Close()
	u, _ := url.Parse(ntfy.URL)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "rusty-plex", Image: "plexinc/pms-docker", Running: true, Health: "healthy", Project: "rusty", Service: "plex"},
		{Name: "rusty-radarr", Image: "lscr.io/linuxserver/radarr", Running: true, Health: "unhealthy", Project: "rusty", Service: "radarr"},
		{Name: "rusty-kometa", Image: "kometateam/kometa", Running: false, Project: "rusty", Service: "kometa"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "DESKTOP_ALERTS=false", "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=tk_pub")
	status := filepath.Join(t.TempDir(), "checker.json")
	if err := os.WriteFile(status, []byte(`{"finished": "`+time.Now().UTC().Format(time.RFC3339)+`", "ok": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	config := `{"stacks": [{"name": "Rusty", "project": "rusty", "stopped": ["kometa"],
		"jobs": [{"name": "request checker", "status": ` + quote(status) + `, "max_age": "45m"}],
		"checks": [{"name": "Plex answers", "url": "` + plex.URL + `/identity"}]}]}`
	if err := os.MkdirAll(filepath.Dir(outside.File(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside.File(root), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	out, code := homelabCmd(t, root, "", "outside")
	for _, want := range []string{"Rusty: plex", "Rusty: radarr: running but unhealthy", "Rusty: request checker", "Rusty: Plex answers", "1 check(s) failing"} {
		if !strings.Contains(out, want) {
			t.Errorf("homelab outside (exit %d) is missing %q:\n%s", code, want, out)
		}
	}
	if code == 0 || strings.Contains(out, "kometa") {
		t.Errorf("homelab outside (exit %d), with kometa stopped on purpose:\n%s", code, out)
	}

	for range 3 {
		homelabCmd(t, root, "", "watchdog")
	}
	mu.Lock()
	alerted := strings.Join(downs, "\n")
	mu.Unlock()
	if !strings.Contains(alerted, "Rusty: radarr") {
		t.Errorf("no down alert names Rusty's Radarr: %q", alerted)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "restart") || strings.Contains(log, "rusty-radarr up") {
		t.Errorf("the watchdog touched an outside stack:\n%s", log)
	}
	if out, _ := homelabCmd(t, root, "", "status"); strings.Contains(out, "rusty-radarr") {
		t.Errorf("Status takes Rusty's Radarr for the homelab's:\n%s", out)
	}
}

func TestOutsideCommand(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "outside"); code != 0 || !strings.Contains(out, "no outside stacks") {
		t.Errorf("without data/outside.json (exit %d):\n%s", code, out)
	}
	if err := os.MkdirAll(filepath.Dir(outside.File(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside.File(root), []byte(`{"stacks": [{"name": "Rusty"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "outside"); code == 0 || !strings.Contains(out, "needs its Compose project") {
		t.Errorf("a stack without its project (exit %d):\n%s", code, out)
	}
	// The watchdog says so too, as a failing check.
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "outside stacks: data/outside.json") {
		t.Errorf("the watchdog with a bad data/outside.json:\n%s", out)
	}
}

// An outside job's own words go to an alert: a password or token in them,
// or one of .env's secrets, is hidden first.
func TestOutsideChecksHideSecrets(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "NTFY_PUBLISH_TOKEN=tk_outside_secret_value")
	status := filepath.Join(t.TempDir(), "sync.json")
	detail := `upload refused: token=abcd1234efgh5678 for https://me:hunter2pass@example.com (tk_outside_secret_value)`
	if err := os.WriteFile(status, []byte(`{"finished": "`+time.Now().UTC().Format(time.RFC3339)+`", "ok": false, "detail": `+quote(detail)+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(outside.File(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `{"stacks": [{"name": "Rusty", "project": "rusty", "jobs": [{"name": "sync", "status": ` + quote(status) + `, "max_age": "1h"}]}]}`
	if err := os.WriteFile(outside.File(root), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "outside")
	if code == 0 || !strings.Contains(out, "Rusty: sync: its last run failed: upload refused") {
		t.Fatalf("homelab outside (exit %d):\n%s", code, out)
	}
	for _, secret := range []string{"abcd1234efgh5678", "hunter2pass", "tk_outside_secret_value"} {
		if strings.Contains(out, secret) {
			t.Errorf("a secret in an outside job's words reached the output (%s):\n%s", secret, out)
		}
	}
}

// quote is s as a JSON string (a Windows path's backslashes).
func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }

// A container that isn't the homelab's, watched from the page or a terminal:
// the watchdog checks it from then on, and never touches it. A household
// member's phone isn't told it is there.
func TestWatchAnotherContainer(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "bot", Image: "me/bot:1", Running: true, Health: "unhealthy"},
		{Name: "sonarr", Image: "lscr.io/linuxserver/sonarr", Running: true, Project: "homelab_media", Service: "sonarr"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "DESKTOP_ALERTS=false")
	if out, _ := homelabCmd(t, root, "", "watchdog"); strings.Contains(out, "bot: ") {
		t.Errorf("checked without being watched:\n%s", out)
	}
	if out, code := homelabCmd(t, root, "", "outside", "watch", "sonarr"); code == 0 || !strings.Contains(out, "outside the homelab") {
		t.Errorf("the homelab's own Sonarr (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "outside", "watch"); code == 0 || !strings.Contains(out, "usage") {
		t.Errorf("no name (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "outside", "watch", "bot"); code != 0 {
		t.Fatalf("watch (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "outside"); code == 0 || !strings.Contains(out, "bot: running but unhealthy") {
		t.Errorf("homelab outside (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "bot: running but unhealthy") {
		t.Errorf("the watchdog:\n%s", out)
	}
	st, err := core.Status(t.Context(), root)
	if err != nil || len(st.Others) != 1 || !st.Others[0].Watched || st.Unmatched != 1 {
		t.Fatalf("Status: %+v, %v", st.Others, err)
	}
	if theirs := servecmd.OnlyTheirs(st, people.Person{}); len(theirs.Others) != 0 || theirs.Unmatched != 0 {
		t.Errorf("a member's phone is told of %+v", theirs.Others)
	}
	if out, code := homelabCmd(t, root, "", "outside", "unwatch", "bot"); code != 0 {
		t.Fatalf("unwatch (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "watchdog"); strings.Contains(out, "bot: ") {
		t.Errorf("still checked:\n%s", out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "restart bot") || strings.Contains(log, "stop bot") || strings.Contains(log, "rm bot") {
		t.Errorf("the container was touched:\n%s", log)
	}
}
