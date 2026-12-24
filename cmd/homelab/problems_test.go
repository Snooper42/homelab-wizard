package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
)

// hourly is a log that says each of lines every hour of the last day, the last time ago before now.
func hourly(ago time.Duration, lines ...string) string {
	var b strings.Builder
	for h := 23; h >= 0; h-- {
		at := time.Now().Add(-ago - time.Duration(h)*time.Hour).UTC().Format(time.RFC3339Nano)
		for _, l := range lines {
			b.WriteString(at + " " + l + "\n")
		}
	}
	return b.String()
}

func proxyRunning(t *testing.T) string {
	t.Helper()
	a, _ := clitest.CatalogOf(t).Get("nginx-proxy-manager")
	return clitest.FakeDocker(t, []docker.FakeContainer{{Name: "npm-1", Image: "jc21/nginx-proxy-manager:latest", Running: true, Project: a.Project(), Service: a.ID}})
}

func problemsOf(t *testing.T, root string, args ...string) api.LogReport {
	t.Helper()
	out, code := homelabCmd(t, root, "", append([]string{"--json", "problems"}, args...)...)
	for _, line := range strings.Split(out, "\n") {
		var l struct {
			Type string        `json:"type"`
			Data api.LogReport `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "problems" {
			return l.Data
		}
	}
	t.Fatalf("exit %d, no problems line:\n%s", code, out)
	return api.LogReport{}
}

// The owner's Mac, Dec 24, 2026: a renewal failing every hour, visible in the proxy's own log alone. Its problems have a
// name and a way to the fix, and the text to copy says nothing of whose homelab it is.
func TestProblemsNamesWhatALogKeepsSaying(t *testing.T) {
	proxyRunning(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_LOG", hourly(10*time.Minute,
		"[SSL] › ✖  error     Error: Command failed: certbot renew --cert-name \"npm-1\" for *.casa.example.test",
		"Unknown X-Auth-Key or X-Auth-Email, 9109 Invalid access token",
		"GET https://mac.tail0000.ts.net/ from 100.101.2.3 as someone@mail.example.test in "+home+"/x password=made-up-password",
		"signed in with \x1b[36mpassword\x1b[0m=colored-password"))
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=casa.example.test")

	got := problemsOf(t, root, "nginx-proxy-manager")
	if got.App != "nginx-proxy-manager" || len(got.Problems) < 2 {
		t.Fatalf("%+v", got)
	}
	byID := map[string]logwatch.Problem{}
	for _, p := range got.Problems {
		byID[p.Known] = p
	}
	for _, id := range []string{"cloudflare-token", "certificate-renewal"} {
		if p := byID[id]; p.Title == "" || p.Count != 24 || !p.Repeating {
			t.Errorf("%s: %+v", id, p)
		}
	}
	// One button for the two: Renew, which asks for the new token itself.
	if fix := byID["certificate-renewal"].Fix; fix == nil || fix.Go != "renew" || byID["cloudflare-token"].Fix != nil {
		t.Errorf("their buttons: %+v, %+v", fix, byID["cloudflare-token"].Fix)
	}
	for _, want := range []string{"Nginx Proxy Manager: running", "Image: jc21/nginx-proxy-manager:latest", "Cloudflare refused the token", "24 times", "Last 96 lines"} {
		if !strings.Contains(got.Help, want) {
			t.Errorf("the text to copy has no %q", want)
		}
	}
	for _, private := range []string{"casa.example.test", "tail0000", "100.101.2.3", "someone@", home + "/", "made-up-password", "colored-password", "\x1b"} {
		if strings.Contains(got.Help, private) {
			t.Errorf("the text to copy has %q", private)
		}
	}

	out, _ := homelabCmd(t, root, "", "problems", "nginx-proxy-manager")
	if !strings.Contains(out, "Cloudflare refused the token") || strings.Contains(out, "Last 96 lines") {
		t.Errorf("in a terminal:\n%s", out)
	}
	out, _ = homelabCmd(t, root, "", "problems", "nginx-proxy-manager", "--copy")
	if !strings.HasPrefix(strings.TrimSpace(out), "Nginx Proxy Manager: running") {
		t.Errorf("--copy:\n%s", out)
	}
	for _, args := range [][]string{{"no-such-app"}, {"ntfy"}, {"ntfy", "vikunja"}} { // unknown, no container, too many
		if out, code := homelabCmd(t, root, "", append([]string{"problems"}, args...)...); code == 0 {
			t.Errorf("problems %v: no error:\n%s", args, out)
		}
	}
}

// The watchdog's look: a known problem that keeps coming back and a key turned away are failing checks, an error it
// doesn't know only a word on the app, and each goes once it is put right.
func TestWatchdogLooksThroughTheLogsAndAtTheKeys(t *testing.T) {
	proxyRunning(t)
	refuse := true
	cf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if refuse {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"success":false,"errors":[{"code":9109,"message":"Invalid access token"}],"result":null}`)
			return
		}
		fmt.Fprint(w, `{"success":true,"errors":[],"result":[{"id":"z1","name":"casa.example.test","status":"active"}]}`)
	}))
	t.Cleanup(cf.Close)
	saved := cli.CloudflareAPI
	cli.CloudflareAPI = cf.URL
	t.Cleanup(func() { cli.CloudflareAPI = saved })
	t.Setenv("FAKE_LOG", hourly(10*time.Minute, "Unknown X-Auth-Key or X-Auth-Email, 9109 Invalid access token"))
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=casa.example.test", "CLOUDFLARE_API_TOKEN=made-up")
	seen := func() map[string]bool {
		t.Helper()
		homelabCmd(t, root, "", "watchdog")
		st, is := health.LoadState(health.StatePath(root)), map[string]bool{}
		for _, m := range []map[string]bool{names(st.Failing), names(st.Pending), names(st.Found)} {
			for n := range m {
				is[n] = true
			}
		}
		return is
	}
	is := seen()
	if !is["log (Nginx Proxy Manager)"] || !is["saved key (Cloudflare API token)"] {
		t.Fatalf("the watchdog has %v", is)
	}
	info, err := os.Stat(filepath.Join(root, "data", "problems.json"))
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("what it found: %v, %v", info, err)
	}
	if out, _ := homelabCmd(t, root, "", "--json", "status"); !strings.Contains(out, `"repeating":"Cloudflare refused the token"`) {
		t.Error("the app's state doesn't say it")
	}
	if out, _ := homelabCmd(t, root, "", "problems"); !strings.Contains(out, "Nginx Proxy Manager: Cloudflare refused the token") || !strings.Contains(out, "CLOUDFLARE_API_TOKEN") {
		t.Errorf("homelab problems:\n%s", out)
	}

	// Put right: both go at the next look.
	refuse = false
	t.Setenv("FAKE_LOG", hourly(10*time.Minute, "could not read the picture of project 12 ERROR"))
	homelabCmd(t, root, "", "watchdog", "--now")
	if is := seen(); is["log (Nginx Proxy Manager)"] || is["saved key (Cloudflare API token)"] {
		t.Errorf("put right, and still %v", is)
	}
	if out, _ := homelabCmd(t, root, "", "--json", "status"); !strings.Contains(out, `"repeating":"Same error, 24 times"`) {
		t.Error("an error it doesn't know is not on the app")
	}
}

func names[V any](m map[string]V) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

// A password an app logs, not one of .env's, its name in a terminal's color: the color must not hide it from what takes
// passwords out, in anything that leaves this machine (Copy for help, the report, an alert about an app that keeps
// restarting).
func TestAColoredPasswordIsTakenOutOfEveryLog(t *testing.T) {
	const password = "colored-password-7"
	t.Setenv("FAKE_LOG", strings.Repeat("ERROR signed in with \x1b[36mpassword\x1b[0m="+password+" and failed\n", 5))
	root, calls, watchdog := restartLoop(t, 5, "restarting")
	alerts, _ := os.ReadFile(calls)
	said := map[string]string{"the watchdog": watchdog, "what it sent": string(alerts)}
	for name, args := range map[string][]string{"Copy for help": {"problems", "ntfy", "--copy"}, "the report": {"report", "--stdout"}} {
		said[name], _ = homelabCmd(t, root, "", args...)
	}
	for name, text := range said {
		if strings.Contains(text, password) {
			t.Errorf("%s has the password:\n%s", name, text)
		}
		if name != "what it sent" && !strings.Contains(text, "signed in with password=") {
			t.Errorf("%s has nothing of the log:\n%s", name, text)
		}
	}
}
