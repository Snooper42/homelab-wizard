package move

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// Settings moved from another system: its folders are not this machine's.
func TestElsewhere(t *testing.T) {
	for v, want := range map[string]bool{
		"/Volumes/Media": true, `D:\Media`: true, "d:/Media": true,
		"./backups": false, "~/Media": false, "": false, "D:": false, "ab:/x": false, "1:/x": false,
	} {
		if got := elsewhere(v); got != want {
			t.Errorf("elsewhere(%q) = %v, want %v", v, got, want)
		}
	}
}

// Each folder a move or a rebuild stops for can be put right in the app, the
// two that Settings doesn't have as well, and nothing else can be set there.
func TestSetFolder(t *testing.T) {
	root, here := t.TempDir(), t.TempDir()
	gone := filepath.Join(here, "gone", "deeper")
	lines := "APPDATA_ROOT=" + gone + "\nADGUARD_USER=me\n"
	for _, p := range machinePaths {
		lines += p.key + "=" + gone + "\n"
	}
	file := filepath.Join(root, ".env")
	if err := os.WriteFile(file, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	now := func() map[string]string {
		env, err := envfile.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		return env.Map()
	}
	away := Missing(root, now())
	if len(away) != len(machinePaths)+1 || away[0].What != "the apps' data" || away[0].Path != gone {
		t.Fatalf("missing: %+v", away)
	}
	for _, bad := range []string{gone, "here", file} {
		if err := SetFolder(root, "MEDIA_ROOT", bad); err == nil {
			t.Errorf("took %q", bad)
		}
	}
	if err := SetFolder(root, "ADGUARD_USER", here); err == nil || now()["ADGUARD_USER"] != "me" {
		t.Errorf("set something that isn't a missing folder: %v", err)
	}
	for _, f := range away {
		if err := SetFolder(root, f.Key, here); err != nil || now()[f.Key] != here {
			t.Errorf("%s: %v", f.Key, err)
		}
	}
	if left := Missing(root, now()); len(left) != 0 {
		t.Errorf("still missing: %+v", left)
	}
	if err := SetFolder(root, "MEDIA_ROOT", here); err == nil {
		t.Error("set a folder nothing waits for any more")
	}
}
