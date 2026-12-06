package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
)

// An app's page shows the app's own icon, asked of the address the last
// Status gave it, and only while it runs.
func TestAppIcon(t *testing.T) {
	a, _ := testApp(t)
	ico := append([]byte{0, 0, 1, 0, 1, 0}, make([]byte, 40)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			_, _ = w.Write(ico)
			return
		}
		_, _ = w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()
	a.shown = []api.AppStatus{{ID: "vikunja", State: "running", URL: srv.URL}, {ID: "ntfy", State: "stopped", URL: srv.URL}}
	if got := a.AppIcon("vikunja"); !strings.HasPrefix(got, "data:image/x-icon;base64,") {
		t.Fatalf("AppIcon = %.40q", got)
	}
	if got := a.AppIcon("ntfy"); got != "" {
		t.Fatalf("a stopped app was asked: %.40q", got)
	}
	if got := a.AppIcon("jellyfin"); got != "" {
		t.Fatalf("an app not in Status was asked: %.40q", got)
	}
}

// Explain sends an app's log to the model, which OLLAMA_HOST may put on
// another computer: every secret value in .env is taken out first, not
// only what looks like a token (a generated pepper looks like nothing).
func TestExplainSendsNoSecret(t *testing.T) {
	a, _ := testApp(t)
	if _, err := os.Stat(filepath.Join(a.root, ".env.example")); err != nil {
		data, err := os.ReadFile(filepath.Join("..", ".env.example"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.root, ".env.example"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := "HOMEBOX_API_KEY_PEPPER=pepperValue123\nADGUARD_PASSWORD=adguardPw99\n"
	if err := os.WriteFile(filepath.Join(a.root, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	out := a.forModel("starting with pepperValue123\nlogin adguardPw99 ok\npassword=hunter22 too")
	for _, s := range []string{"pepperValue123", "adguardPw99", "hunter22"} {
		if strings.Contains(out, s) {
			t.Errorf("%s would reach the model:\n%s", s, out)
		}
	}
}
