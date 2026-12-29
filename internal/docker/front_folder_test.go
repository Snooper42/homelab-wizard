package docker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const someProxies = "http:\n  trusted_proxies:\n    - 10.0.0.1\n"

// Home Assistant's configuration is read and written in its own folder only.
func TestTrustFrontStaysInItsFolder(t *testing.T) {
	link := func(to, at string) {
		t.Helper()
		if err := os.Symlink(to, at); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	put := func(at string) {
		t.Helper()
		if err := os.WriteFile(at, []byte(someProxies), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "theirs.yaml")
	put(outside)
	same := func(what string) {
		t.Helper()
		if data, _ := os.ReadFile(outside); string(data) != someProxies {
			t.Errorf("%s: the file elsewhere holds %q", what, data)
		}
	}

	conf := filepath.Join(t.TempDir(), "configuration.yaml")
	link(outside, conf)
	changed, err := TrustFront(conf)
	if err == nil || changed || !strings.Contains(err.Error(), "configuration.yaml") {
		t.Errorf("a link out of its folder: %v, %v", changed, err)
	}
	if fi, err := os.Lstat(conf); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("a copy is in its folder")
	}
	same("the file")

	// What it is written to first is no name one can wait at.
	conf = filepath.Join(t.TempDir(), "configuration.yaml")
	put(conf)
	link(outside, conf+".homelab-tmp")
	if changed, err := TrustFront(conf); err != nil || !changed {
		t.Errorf("its own: %v, %v", changed, err)
	}
	if data, _ := os.ReadFile(conf); !strings.Contains(string(data), FrontProxyAddress) {
		t.Errorf("its own: %s", data)
	}
	same("the new file")

	// A link to nothing here, as one that only the container can follow:
	// nothing to change, and Home Assistant starts as before.
	conf = filepath.Join(t.TempDir(), "configuration.yaml")
	link("/config/not-on-this-machine.yaml", conf)
	if changed, err := TrustFront(conf); err != nil || changed {
		t.Errorf("a link to nothing here: %v, %v", changed, err)
	}
}
