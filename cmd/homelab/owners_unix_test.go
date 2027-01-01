//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
)

// What a night brings back gets the owners today's files have, and what is new takes those of what is beside it: an
// app that runs as its own account could not write to it otherwise.
func TestANightsFilesGetTheirOwnersBack(t *testing.T) {
	dir := t.TempDir()
	bin, today, night := filepath.Join(dir, "bin"), filepath.Join(dir, "today"), filepath.Join(dir, "night")
	for _, p := range []string{"today/app.db", "today/sub/a b.txt", "night/app.db", "night/sub/a b.txt", "night/sub/gone since.txt", "night/old/deep/x", "night/same.txt", "today/same.txt"} {
		at := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("app.db", filepath.Join(night, "link")); err != nil {
		t.Fatal(err)
	}
	// Owners as a test's account can't set them: today's are 10001's in a folder of root's, the night's 501's.
	stat := `#!/bin/sh
shift 2
for p; do case "$PWD $p" in
*/night\ ./same.txt) o="501:20 640";;
*same.txt) o="501:20 640";;
*/today\ .) o="0:0 755";;
*/today*) o="10001:10001 660";;
*) o="501:20 444";;
esac; echo "$o $p"; done
`
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{"stat": stat, "chown": "#!/bin/sh\necho \"$2 $3\" >> \"$CHOWNED\"\n", "chmod": "#!/bin/sh\necho \"$1 $2\" >> \"$CHOWNED.modes\"\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil { // #nosec G306 -- run by the test
			t.Fatal(err)
		}
	}
	c := exec.Command("sh", "-c", backupcmd.OwnersScript, "sh", today, night)
	c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "CHOWNED="+filepath.Join(dir, "chowned"))
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	read := func(name string) map[string]string {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		got := map[string]string{}
		for _, l := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			is, p, _ := strings.Cut(l, " ")
			got[p] = is
		}
		return got
	}
	got, modes := read("chowned"), read("chowned.modes")
	// Today's own, and for one gone since, what it came back with, and its owner may write to it.
	for p, want := range map[string]string{"./app.db": "660", "./sub/a b.txt": "660", "./sub/gone since.txt": "644", "./old/deep/x": "644", "./link": ""} {
		if modes[p] != want {
			t.Errorf("%s is %q, want %q", p, modes[p], want)
		}
	}
	for _, p := range []string{"./app.db", "./sub", "./sub/a b.txt", "./sub/gone since.txt"} {
		if got[p] != "10001:10001" {
			t.Errorf("%s is %q's", p, got[p])
		}
	}
	if got["."] != "0:0" {
		t.Errorf("the folder is %q's", got["."])
	}
	if o, changed := got["./same.txt"]; changed {
		t.Errorf("one that was right was given to %q", o)
	}
	if got["./old"] == "" || got["./old"] != got["./old/deep/x"] {
		t.Errorf("a folder gone since is %q's, and what is in it %q's", got["./old"], got["./old/deep/x"])
	}
}
