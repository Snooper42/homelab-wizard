package install

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/selector"
)

// An app's first files are made in its own folder only. A kept folder may have
// links in it: one that stays inside works, one that leads out is refused by
// its name, and nothing is made there.
func TestFirstFilesStayInTheirFolder(t *testing.T) {
	for _, c := range []struct{ name, app, link, to string }{
		{"a starter file", "home-assistant", "configuration.yaml", "made.yaml"},
		{"a login's folder", "qbittorrent", "qBittorrent", "made"},
	} {
		for _, out := range []bool{true, false} {
			media := t.TempDir()
			in, client, _ := fixture(t, nil, "PROTONVPN_WIREGUARD_PRIVATE_KEY=k", "MEDIA_ROOT="+media, "DOWNLOADS_ROOT="+filepath.Join(media, "downloads"), "QBITTORRENT_PASSWORD=made-up")
			seed := filepath.Join(in.Catalog.Root, "config", "home-assistant")
			data := filepath.Join(in.Catalog.Root, "data", "appdata", c.app)
			outside := t.TempDir()
			for _, d := range []string{seed, data} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(seed, "configuration.yaml"), []byte("http: {}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			to, made := c.to, filepath.Join(data, c.to)
			if out {
				made = filepath.Join(outside, c.to)
				to = made
			}
			if c.app == "qbittorrent" {
				if err := os.Mkdir(made, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(to, filepath.Join(data, c.link)); err != nil {
				t.Skipf("no links here: %v", err)
			}
			sel, err := selector.Resolve(in.Catalog, []string{c.app}, nil)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := Build(in, sel)
			if err != nil {
				t.Fatal(err)
			}
			err = Apply(context.Background(), plan, client, in.Catalog, in.EnvFile)
			if c.app == "qbittorrent" {
				made = filepath.Join(made, "qBittorrent.conf")
			}
			_, there := os.Stat(made)
			if out && (err == nil || !strings.Contains(err.Error(), c.link) || !os.IsNotExist(there)) {
				t.Errorf("%s, a link out: %v; made there: %v", c.name, err, there == nil)
			}
			if !out && (err != nil || there != nil) {
				t.Errorf("%s, a link inside: %v, %v", c.name, err, there)
			}
		}
	}
}
