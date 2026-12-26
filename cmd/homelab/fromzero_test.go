package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/kit"
)

// packKit is the homelab folder's files as a release's app carries them.
func packKit(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "-C", clitest.RepoDir(), "ls-files").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	archive := filepath.Join(t.TempDir(), kit.FileName)
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := kit.Pack(f, clitest.RepoDir(), append(strings.Fields(string(out)), kit.Built...), "1.0.0", strings.Repeat("a", 40), 1); err != nil {
		t.Fatal(err)
	}
	return archive
}

// A new computer, from the app's first open to a running homelab: an empty
// home folder, no .env, the homelab's files as a release's app carries them,
// and each of the Welcome's picks installed the way its Start does. Every
// step finishes with nobody to answer a question or fill in a file.
func TestFromZero(t *testing.T) {
	archive := packKit(t)
	picks := 0
	for _, b := range clitest.CatalogOf(t).Bundles {
		if !b.Starter {
			continue
		}
		picks++
		t.Run(b.ID, func(t *testing.T) {
			calls := clitest.FakeDocker(t, nil)
			fakeSystemctl(t)
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			root := filepath.Join(home, "Homelab")
			if _, err := kit.Extract(archive, root); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, ".env")); !os.IsNotExist(err) {
				t.Fatalf("a new folder comes with an .env: %v", err)
			}

			for _, args := range [][]string{{"setup"}, {"up", "--apply"}, {"install", "@" + b.ID, "--apply"}, {"setup"}, {"status"}} {
				if out, code := homelabCmd(t, root, "", args...); code != 0 {
					t.Fatalf("homelab %s (exit %d):\n%s", strings.Join(args, " "), code, out)
				}
			}

			log := clitest.ReadCalls(t, calls)
			var ups []string
			for _, line := range strings.Split(log, "\n") {
				if _, apps, ok := strings.Cut(line, "up --detach"); ok {
					ups = append(ups, strings.Fields(apps)...)
				}
			}
			for _, id := range b.Apps {
				a, ok := clitest.CatalogOf(t).Get(id)
				if !ok {
					t.Fatalf("%s names %s, which isn't in the catalog", b.ID, id)
				}
				if a.Native() == nil && !slices.Contains(ups, id) {
					t.Errorf("%s was not started; Compose brought up %v", id, ups)
				}
			}

			fi, err := os.Stat(filepath.Join(root, ".env"))
			if err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
				t.Errorf(".env is %v, want 0600", fi.Mode().Perm())
			}
			for k, v := range envMapOf(t, root) {
				if strings.Contains(v, "REPLACE_ME") {
					t.Errorf("%s still holds the template's placeholder", k)
				}
			}
		})
	}
	if picks != 5 {
		t.Errorf("the Welcome has %d picks, want its 5", picks)
	}
}
