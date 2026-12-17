package decypharrconf

import (
	"encoding/json"
	"strings"
	"testing"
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
		"download_folder":         "/downloads",
		"port":                    "8282",
		"use_auth":                true,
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
