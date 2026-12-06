package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// What an app prints of its own secrets never reaches a phone, the
// restart-loop alert, or a report, though .env does not hold it: every
// paired device may read logs, a look-only phone and a kiosk included.
// qBittorrent prints its Web UI admin password until a permanent one is
// set (its docs page says to read it there, on the computer); Jellyfin
// logs request URLs with their api_key.
func TestAnAppsOwnSecretsAreTakenOut(t *testing.T) {
	const pass, key = "Xq7rT2pLm", "0123456789abcdef0123456789abcdef"
	log := strings.Join([]string{
		"The WebUI administrator username is: admin",
		"The WebUI administrator password was not set. A temporary password is provided for this session: " + pass,
		"[INF] HTTP Response 200 to 172.18.0.5. GET /Items?api_key=" + key + "&Limit=1",
		`{"level":"info","password":"` + pass + `"}`,
		"Generated admin password: " + pass,
	}, "\n")
	h := &homelab{Homelab: &cli.Homelab{Root: t.TempDir()}}
	for name, out := range map[string]string{
		"a phone's Logs":         h.phoneLog(log),
		"the alert and a report": redact(log, nil),
	} {
		if strings.Contains(out, pass) || strings.Contains(out, key) {
			t.Errorf("%s kept an app's own secret:\n%s", name, out)
		}
		if !strings.Contains(out, "username is: admin") || !strings.Contains(out, "HTTP Response 200") {
			t.Errorf("%s lost the log's plain words:\n%s", name, out)
		}
	}
}

func TestPersonal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	t.Setenv("USER", "andrea")
	in := "use Proton Drive: " + home + "/Library/CloudStorage/ProtonDrive-andrea@proton.me-folder\nandrea@Andreas-Mac ~ % ls\nNPM_API_EMAIL=homelab@example.com\nsandreas stays"
	out := personal(in)
	for _, gone := range []string{home, "andrea@proton.me", "homelab@example.com", "andrea@Andreas"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q is still in:\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "~/Library/CloudStorage/ProtonDrive-[email]-folder") || !strings.Contains(out, "sandreas stays") {
		t.Errorf("%s", out)
	}
}

func TestRedact(t *testing.T) {
	secrets := map[string]string{"NPM_API_PASSWORD": "hunter2-long", "TUNNEL_TOKEN": "eyJhIjoiYWNjdCIsInQiOiJ0dW4tMSJ9"}
	in := strings.Join([]string{
		"password hunter2-long in a log",
		"token eyJhIjoiYWNjdCIsInQiOiJ0dW4tMSJ9",
		"other jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjMifQ.abc_def",
		"ntfy tk_AbCdEf123456789 and ?auth=QmVhcmVyIHRrX2FiY2RlZg",
		"Authorization: Bearer abcdefghijklmnop",
		"ping https://hc-ping.com/1234abcd-5678-90ef",
		"db postgres://immich:s3cret@db:5432/immich",
		"plain words stay",
	}, "\n")
	out := redact(in, secrets)
	for _, leak := range []string{"hunter2-long", "eyJhIjoi", "eyJhbGci", "tk_AbCdEf", "QmVhcmVy", "abcdefghijklmnop", "1234abcd", "s3cret"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked:\n%s", leak, out)
		}
	}
	for _, keep := range []string{"[redacted NPM_API_PASSWORD]", "[redacted TUNNEL_TOKEN]", "Bearer [redacted]", "hc-ping.com/[redacted]", "postgres://[redacted]db:5432", "auth=[redacted]", "plain words stay"} {
		if !strings.Contains(out, keep) {
			t.Errorf("want %q in:\n%s", keep, out)
		}
	}
}

// A phone's view of a log keeps out .env's secrets and anything shaped
// like a password or token.
func TestPhoneLogRedacts(t *testing.T) {
	root := t.TempDir()
	env := filepath.Join(root, ".env")
	_ = os.WriteFile(env, []byte("NPM_API_PASSWORD=hunter2-long\n"), 0o600)
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: env, UI: &ui.UI{Out: io.Discard}}}
	out := h.phoneLog("login with hunter2-long\nDB_PASSWORD=abc123xyz\nAuthorization: Bearer abcdefghijklmnop\nplain words stay")
	for _, leak := range []string{"hunter2-long", "abc123xyz", "abcdefghijklmnop"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "plain words stay") {
		t.Errorf("lost the log's text:\n%s", out)
	}
}
