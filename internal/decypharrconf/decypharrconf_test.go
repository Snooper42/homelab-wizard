package decypharrconf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
)

func TestFirstMakesLinkFilesOnly(t *testing.T) {
	b, err := First("https://decypharr.example.com")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, b)
	}
	want := map[string]any{
		"app_url":                 "https://decypharr.example.com",
		"default_download_action": "none",
		"folder_naming":           "filename_no_ext",
		"download_folder":         "/downloads",
		"port":                    "8282",
		"use_auth":                true,
		"enable_webdav_auth":      true,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	s, _ := got["strm"].(map[string]any)
	if s["enabled"] != true || s["path"] != StrmDir {
		t.Errorf("strm = %v, want enabled at %s", s, StrmDir)
	}
	d, _ := got["debrids"].([]any)
	if len(d) != 1 {
		t.Fatalf("debrids = %v, want one", d)
	}
	tb, _ := d[0].(map[string]any)
	if tb["provider"] != "torbox" || tb["download_uncached"] != true {
		t.Errorf("debrid = %v, want torbox fetching uncached", tb)
	}
}

// The key and the token come from the environment; the file never has a
// place for them.
func TestFirstHoldsNoSecret(t *testing.T) {
	b, err := First("https://decypharr.example.com")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"api_key", "api_token", "password", "secret", "token"} {
		if strings.Contains(string(b), `"`+k+`"`) {
			t.Errorf("first settings file has %q:\n%s", k, b)
		}
	}
}

func TestFirstRefusesBadAddress(t *testing.T) {
	for _, u := range []string{"", "decypharr.example.com", "ftp://decypharr.example.com", "https://", "https://me:pw@decypharr.example.com", "http://[::1"} {
		if _, err := First(u); err == nil {
			t.Errorf("First(%q) took it, want an error", u)
		}
	}
}

func TestFirstTakesTailnetAndLocalAddresses(t *testing.T) {
	for _, u := range []string{"https://mac.tail1234.ts.net:8283", "http://localhost:8283"} {
		b, err := First(u)
		if err != nil {
			t.Fatalf("First(%q): %v", u, err)
		}
		if !strings.Contains(string(b), `"app_url": "`+u+`"`) {
			t.Errorf("First(%q) lost the address:\n%s", u, b)
		}
	}
}

// The links point at Decypharr on the domain, else at its tailnet address,
// else at this machine, on DECYPHARR_PORT when one is set.
func TestAddress(t *testing.T) {
	c, err := catalog.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	a, ok := c.Get("decypharr")
	if !ok {
		t.Fatal("no decypharr in the catalog")
	}
	for _, tc := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"HOMELAB_DOMAIN": "example.net", "TAILSCALE_HOST": "mac.tail1234.ts.net"}, "https://decypharr.example.net"},
		{map[string]string{"TAILSCALE_HOST": "mac.tail1234.ts.net"}, "https://mac.tail1234.ts.net:8283"},
		{map[string]string{"DECYPHARR_PORT": "8399"}, "http://localhost:8399"},
		{map[string]string{}, "http://localhost:8283"},
	} {
		if got := Address(a, compose.MapLookup(tc.env)); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.env, got, tc.want)
		}
	}
}

// Decypharr's API takes the token in its own auth.json: that one is used
// over .env's, which is the fallback while there's no auth.json or no
// token in it.
func TestToken(t *testing.T) {
	dir := t.TempDir()
	if got := Token(dir, "from-env"); got != "from-env" {
		t.Fatalf("no auth.json: %q", got)
	}
	os.WriteFile(filepath.Join(dir, AuthFile), []byte(`{"username":"me","password":"$2a$hash"}`), 0o600)
	if got := Token(dir, "from-env"); got != "from-env" {
		t.Fatalf("no api_token in auth.json: %q", got)
	}
	os.WriteFile(filepath.Join(dir, AuthFile), []byte(`{"api_token":"from-app","username":"me"}`), 0o600)
	if got := Token(dir, "from-env"); got != "from-app" {
		t.Fatalf("auth.json's token not used: %q", got)
	}
	if got := Token("", "from-env"); got != "from-env" {
		t.Fatalf("no folder: %q", got)
	}
}

func TestFirstAuthIsTheTokenAlone(t *testing.T) {
	var a map[string]any
	if err := json.Unmarshal(FirstAuth("tok"), &a); err != nil {
		t.Fatal(err)
	}
	if len(a) != 2 || a["api_token"] != "tok" || a["token_only"] != true {
		t.Fatalf("%v", a)
	}
}

// Turning the check of links on or off leaves every other setting as it was.
func TestCheckLinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Path)
	if _, err := ReadLinks(dir); err == nil {
		t.Error("read settings that aren't there")
	}
	if err := CheckLinks(dir, true); err == nil {
		t.Error("made settings where there were none")
	}
	for _, bad := range []string{"", "{", "null", "[]"} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := CheckLinks(dir, true); err == nil {
			t.Errorf("wrote over %q", bad)
		}
		if got, _ := os.ReadFile(path); string(got) != bad {
			t.Errorf("%q became %q", bad, got)
		}
	}
	if err := os.WriteFile(path, []byte(`{"n":12345678901234567890,"strm":{"secret":"made-up","x":[1]},"a":null}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false} {
		if err := CheckLinks(dir, on); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadLinks(dir); err != nil || got != (Links{"made-up", on}) {
			t.Errorf("%t: %+v, %v", on, got, err)
		}
	}
	got, _ := os.ReadFile(path)
	for _, want := range []string{"12345678901234567890", `"x": [`, `"a": null`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("lost %s:\n%s", want, got)
		}
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
}

// The check is turned on in Decypharr's own settings only: ones that are a
// link to a file elsewhere are not read or copied.
func TestCheckLinksStaysInItsFolder(t *testing.T) {
	dir, outside := t.TempDir(), filepath.Join(t.TempDir(), "theirs.json")
	const theirs = `{"of": "theirs"}`
	if err := os.WriteFile(outside, []byte(theirs), 0o600); err != nil {
		t.Fatal(err)
	}
	at := filepath.Join(dir, Path)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, at); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if err := CheckLinks(dir, true); err == nil {
		t.Error("taken as its settings")
	}
	if fi, err := os.Lstat(at); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		data, _ := os.ReadFile(at)
		t.Errorf("a copy is in its folder: %s", data)
	}
	if data, _ := os.ReadFile(outside); string(data) != theirs {
		t.Errorf("the file elsewhere holds %s", data)
	}
}

// A sign-in file that is a link out of Decypharr's folder gives no token, not
// the one in Settings, which it may not take; one that stays inside works.
func TestOwnTokenStaysInItsFolder(t *testing.T) {
	const holds = `{"api_token":"made-up"}`
	dir, outside := t.TempDir(), filepath.Join(t.TempDir(), "theirs.json")
	at := filepath.Join(dir, AuthFile)
	for _, p := range []string{outside, filepath.Join(dir, "beside.json")} {
		if err := os.WriteFile(p, []byte(holds), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, at); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if got, err := OwnToken(dir, "from-settings"); got != "" || err == nil || Token(dir, "from-settings") != "" {
		t.Errorf("a link out: %q, %v", got, err)
	}
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if got, err := OwnToken(dir, "from-settings"); got != "from-settings" || err != nil {
		t.Errorf("none yet: %q, %v", got, err)
	}
	if err := os.Symlink("beside.json", at); err != nil {
		t.Fatal(err)
	}
	if got, err := OwnToken(dir, "from-settings"); got != "made-up" || err != nil {
		t.Errorf("a link inside: %q, %v", got, err)
	}
}
