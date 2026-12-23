package people

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestHomeIsKeptAndRead(t *testing.T) {
	root := t.TempDir()
	if h := LoadHome(root, "anna"); !reflect.DeepEqual(h, Home{}) {
		t.Errorf("none kept yet: %+v", h)
	}
	want := Home{Order: []string{"immich-server", "jellyfin"}, Hidden: []string{"mealie"}, Start: "finances", Colour: "#7c3aed", Look: "dark"}
	if err := SaveHome(root, "anna", want); err != nil {
		t.Fatal(err)
	}
	if h := LoadHome(root, "anna"); !reflect.DeepEqual(h, want) {
		t.Errorf("read back %+v", h)
	}
	if h := LoadHome(root, "sam"); !reflect.DeepEqual(h, Home{}) {
		t.Errorf("Sam got Anna's: %+v", h)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(homePath(root, "anna")); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("file: %v %v", info, err)
		}
	}
	// A file someone broke is the usual Home, never an error on her phone.
	if err := os.WriteFile(homePath(root, "anna"), []byte(`{"start":"settings"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if h := LoadHome(root, "anna"); !reflect.DeepEqual(h, Home{}) {
		t.Errorf("a broken file: %+v", h)
	}
}

func TestHomeRefusesWhatIsNoHome(t *testing.T) {
	root := t.TempDir()
	for name, h := range map[string]Home{
		"a page that isn't theirs": {Start: "settings"},
		"a colour that is code":    {Colour: "red;background:url(//x)"},
		"another look":             {Look: "sepia"},
		"an app that is a path":    {Order: []string{"../.env"}},
		"a hidden one as markup":   {Hidden: []string{"<b>"}},
		"too many":                 {Order: strings.Split(strings.Repeat("a,", maxHomeApps)+"a", ",")},
	} {
		if SaveHome(root, "anna", h) == nil {
			t.Errorf("%s was kept", name)
		}
	}
	if err := SaveHome(root, "../anna", Home{}); err == nil {
		t.Error("a username that is a path was kept")
	}
	if left, _ := filepath.Glob(filepath.Join(root, "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
