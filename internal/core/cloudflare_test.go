package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A new Cloudflare token is kept only once Cloudflare takes it for the domain; the one there is stays otherwise, and
// no error says either.
func TestSetCloudflareToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-good" {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"success":false,"errors":[{"code":9109,"message":"Invalid access token"}]}`))
			return
		}
		w.Write([]byte(`{"success":true,"result":[{"id":"zone1","name":"example.test"}]}`))
	}))
	defer srv.Close()
	cloudflareAPI = srv.URL
	t.Cleanup(func() { cloudflareAPI = "" })
	root := t.TempDir()
	env := filepath.Join(root, ".env")
	for path, text := range map[string]string{
		filepath.Join(root, ".env.example"): "HOMELAB_DOMAIN=\nCLOUDFLARE_API_TOKEN=\n",
		env:                                 "HOMELAB_DOMAIN=example.test\nCLOUDFLARE_API_TOKEN=fake-old\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"", "two words", "fake-refused", "a\nHOMELAB_DOMAIN=evil.test"} {
		if err := SetCloudflareToken(context.Background(), root, bad); err == nil || bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("%q: %v", bad, err)
		}
		if got := Env(root)["CLOUDFLARE_API_TOKEN"]; got != "fake-old" {
			t.Fatalf("%q replaced the token there was: %q", bad, got)
		}
	}
	if err := SetCloudflareToken(context.Background(), root, " fake-good\n"); err != nil {
		t.Fatal(err)
	}
	if got := Env(root); got["CLOUDFLARE_API_TOKEN"] != "fake-good" || got["HOMELAB_DOMAIN"] != "example.test" {
		t.Errorf("not kept: %v", got)
	}
	if fi, err := os.Stat(env); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Errorf(".env: %v %v", fi.Mode(), err)
	}
}
