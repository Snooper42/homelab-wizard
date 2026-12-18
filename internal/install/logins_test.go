package install

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/kept"
	"github.com/Snooper42/homelab-wizard/internal/qbitconf"
	"github.com/Snooper42/homelab-wizard/internal/selector"
)

// arr-loop item 1d: qBittorrent starts with the homelab's login, so it
// never prints a temporary password and wire can sign in at once.
func TestQbittorrentStartsWithItsLogin(t *testing.T) {
	media := t.TempDir()
	in, client, _ := fixture(t, nil,
		"PROTONVPN_WIREGUARD_PRIVATE_KEY=k",
		"MEDIA_ROOT="+media,
		"DOWNLOADS_ROOT="+filepath.Join(media, "downloads"),
		"QBITTORRENT_USER=admin",
		"QBITTORRENT_PASSWORD=",
	)
	root := in.Catalog.Root
	// A tick from before is for a password that's about to change.
	if err := kept.Mark(root, "QBITTORRENT_PASSWORD", true); err != nil {
		t.Fatal(err)
	}
	sel, err := selector.Resolve(in.Catalog, []string{"qbittorrent"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Problems) > 0 {
		t.Fatalf("problems: %v", plan.Problems)
	}
	if len(plan.Logins) != 1 || plan.Logins[0].App != "qbittorrent" {
		t.Fatalf("logins %+v", plan.Logins)
	}
	generated := false
	for _, c := range plan.EnvChanges {
		generated = generated || c.Key == "QBITTORRENT_PASSWORD" && c.Secret
	}
	if !generated {
		t.Fatalf("no password generated: %+v", plan.EnvChanges)
	}
	if err := Apply(context.Background(), plan, client, in.Catalog, in.EnvFile); err != nil {
		t.Fatal(err)
	}
	env, _ := envfile.Load(in.EnvFile)
	pw, _ := env.Get("QBITTORRENT_PASSWORD")
	conf := filepath.Join(root, "data", "appdata", "qbittorrent", qbitconf.Path)
	data, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	if pw == "" || !qbitconf.Verify(data, pw) {
		t.Fatalf("qBittorrent's file doesn't take .env's password %q:\n%s", pw, data)
	}
	if kept.Load(root)["QBITTORRENT_PASSWORD"] {
		t.Fatal("the old Saved tick stayed on a new password")
	}

	// Again: the file is there, so nothing is planned or changed.
	in.Containers = nil
	plan, err = Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Logins) != 0 {
		t.Fatalf("second plan: %+v", plan.Logins)
	}
	if err := Apply(context.Background(), plan, client, in.Catalog, in.EnvFile); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(conf)
	env, _ = envfile.Load(in.EnvFile)
	if pw2, _ := env.Get("QBITTORRENT_PASSWORD"); string(again) != string(data) || pw2 != pw {
		t.Fatal("a second install changed qBittorrent's login")
	}
}

// A qBittorrent that has its own settings keeps them, password and all.
func TestQbittorrentsOwnSettingsStay(t *testing.T) {
	media := t.TempDir()
	in, _, _ := fixture(t, nil,
		"PROTONVPN_WIREGUARD_PRIVATE_KEY=k",
		"MEDIA_ROOT="+media,
		"DOWNLOADS_ROOT="+filepath.Join(media, "downloads"),
		"QBITTORRENT_PASSWORD=",
	)
	conf := filepath.Join(in.Catalog.Root, "data", "appdata", "qbittorrent", qbitconf.Path)
	os.MkdirAll(filepath.Dir(conf), 0o755)
	os.WriteFile(conf, []byte("[Preferences]\n"), 0o644)
	sel, _ := selector.Resolve(in.Catalog, []string{"qbittorrent"}, nil)
	plan, err := Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Logins) != 0 {
		t.Fatalf("logins %+v", plan.Logins)
	}
	for _, c := range plan.EnvChanges {
		if c.Key == "QBITTORRENT_PASSWORD" {
			t.Fatalf("a password was made for a qBittorrent that has its own: %+v", c)
		}
	}
}

// Decypharr starts with link files on and the household's address in them,
// and its first file holds neither the TorBox key nor the sign-in token.
func TestDecypharrStartsMakingLinkFiles(t *testing.T) {
	media := t.TempDir()
	in, client, _ := fixture(t, nil,
		"MEDIA_ROOT="+media,
		"DOWNLOADS_ROOT="+filepath.Join(media, "downloads"),
		"HOMELAB_DOMAIN=example.net",
		"TORBOX_API_KEY=tb-not-a-real-key",
		"DECYPHARR_API_TOKEN=dt-not-a-real-token",
	)
	os.MkdirAll(filepath.Join(media, "downloads"), 0o755)
	sel, err := selector.Resolve(in.Catalog, []string{"decypharr"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Problems) > 0 {
		t.Fatalf("problems: %v", plan.Problems)
	}
	// Its settings and its sign-in (the token in Sign-in details, token only).
	if len(plan.Logins) != 2 || plan.Logins[0].App != "decypharr" || plan.Logins[1].App != "decypharr" {
		t.Fatalf("logins %+v", plan.Logins)
	}
	if err := Apply(context.Background(), plan, client, in.Catalog, in.EnvFile); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(in.Catalog.Root, "data", "appdata", "decypharr", decypharrconf.Path)
	data, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		AppURL string `json:"app_url"`
		Action string `json:"default_download_action"`
		Strm   struct {
			Enabled bool   `json:"enabled"`
			Path    string `json:"path"`
		} `json:"strm"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.AppURL != "https://decypharr.example.net" || got.Action != "none" || !got.Strm.Enabled || got.Strm.Path != decypharrconf.StrmDir {
		t.Fatalf("first settings %+v", got)
	}
	for _, secret := range []string{"tb-not-a-real-key", "dt-not-a-real-token"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("a secret from .env is in Decypharr's first file:\n%s", data)
		}
	}
	fi, err := os.Stat(conf)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("first file mode %v; want 0600", fi.Mode().Perm())
	}

	auth, err := os.ReadFile(filepath.Join(filepath.Dir(conf), decypharrconf.AuthFile))
	if err != nil {
		t.Fatal(err)
	}
	var a struct {
		APIToken  string `json:"api_token"`
		TokenOnly bool   `json:"token_only"`
		Username  string `json:"username"`
	}
	if json.Unmarshal(auth, &a) != nil || a.APIToken != "dt-not-a-real-token" || !a.TokenOnly || a.Username != "" || strings.Contains(string(auth), "tb-not-a-real-key") {
		t.Fatalf("first sign-in:\n%s", auth)
	}
	if fi, err := os.Stat(filepath.Join(filepath.Dir(conf), decypharrconf.AuthFile)); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("auth.json mode %v, %v; want 0600", fi.Mode().Perm(), err)
	}

	// Decypharr has its own settings and sign-in now: a second install leaves them.
	os.WriteFile(conf, []byte(`{"app_url":"https://elsewhere"}`), 0o600)
	in.Containers = nil
	if plan, err = Build(in, sel); err != nil || len(plan.Logins) != 0 {
		t.Fatalf("second plan: %+v, %v", plan.Logins, err)
	}
}

// Without a domain, the links point at the tailnet address, or at this
// machine when there's no tailnet either.
func TestDecypharrAddressWithoutADomain(t *testing.T) {
	for _, c := range []struct{ env, want string }{
		{"TAILSCALE_HOST=mac.tail1234.ts.net", "https://mac.tail1234.ts.net:8283"},
		{"DECYPHARR_PORT=8399", "http://localhost:8399"},
		{"", "http://localhost:8283"},
	} {
		in, _, _ := fixture(t, nil, "MEDIA_ROOT="+t.TempDir(), c.env)
		a, _ := in.Catalog.Get("decypharr")
		env, err := envfile.Load(in.EnvFile)
		if err != nil {
			t.Fatal(err)
		}
		if got := decypharrconf.Address(a, compose.MapLookup(env.Map())); got != c.want {
			t.Errorf("%q: address %q, want %q", c.env, got, c.want)
		}
	}
}

// A Decypharr already running outside the homelab (its own compose file)
// holds the install, so two never write the same links.
func TestDecypharrRunningElsewhereHoldsInstall(t *testing.T) {
	in, _, _ := fixture(t, []docker.FakeContainer{
		{Name: "decypharr", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_torbox", Service: "decypharr"},
	}, "MEDIA_ROOT="+t.TempDir(), "TORBOX_API_KEY=tb-not-a-real-key")
	sel, err := selector.Resolve(in.Catalog, []string{"decypharr"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Start) != 0 || len(plan.Logins) != 0 || len(plan.Skips) != 1 || !strings.HasPrefix(plan.Skips[0].Reason, "already running as container \"decypharr\"") {
		t.Fatalf("start %s, logins %+v, skips %+v", ids(plan.Start), plan.Logins, plan.Skips)
	}
}
