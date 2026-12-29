package lockedfile

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInFolder(t *testing.T) {
	outside := t.TempDir()
	theirs := filepath.Join(outside, "theirs")
	put := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(theirs, "theirs")
	dir := filepath.Join(t.TempDir(), "app") // made as needed
	name := filepath.Join("in", "settings.json")
	for _, want := range []string{"one", "two"} {
		if err := WriteIn(dir, name, []byte(want), 0o640); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadIn(dir, name); err != nil || string(got) != want {
			t.Fatalf("read %q, %v", got, err)
		}
	}
	if fi, err := os.Stat(filepath.Join(dir, name)); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Errorf("its mode: %v %v", fi.Mode(), err)
	}
	up := filepath.Join("..", filepath.Base(dir)+"-other")
	if err := WriteIn(dir, up, []byte("x"), 0o600); err == nil {
		t.Error("wrote beside the folder")
	}
	if _, err := os.Lstat(filepath.Join(dir, up)); err == nil {
		t.Error("a file is beside the folder")
	}

	for at, to := range map[string]string{"link": theirs, "far": outside} {
		if err := os.Symlink(to, filepath.Join(dir, at)); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	for _, n := range []string{"link", filepath.Join("far", "theirs")} {
		if got, err := ReadIn(dir, n); err == nil {
			t.Errorf("read %s: %q", n, got)
		}
	}
	if err := WriteIn(dir, filepath.Join("far", "theirs"), []byte("ours"), 0o600); err == nil {
		t.Error("wrote through a folder that is a link")
	}
	if err := WriteIn(dir, "link", []byte("ours"), 0o600); err != nil {
		t.Errorf("a link of its name is replaced: %v", err)
	}
	if got, err := ReadIn(dir, "link"); err != nil || string(got) != "ours" {
		t.Errorf("after: %q %v", got, err)
	}
	if got, _ := os.ReadFile(theirs); string(got) != "theirs" {
		t.Errorf("the file elsewhere holds %q", got)
	}
	if all, _ := os.ReadDir(outside); len(all) != 1 {
		t.Errorf("%d files elsewhere", len(all))
	}
	// Nothing half made stays, whatever failed.
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}

	// The apps' data on another drive: the folder itself is a link.
	moved := filepath.Join(t.TempDir(), "app")
	if err := os.Symlink(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := WriteIn(moved, name, []byte("three"), 0o600); err != nil {
		t.Error(err)
	}
	if got, _ := ReadIn(dir, name); string(got) != "three" {
		t.Errorf("through its folder's link: %q", got)
	}
}
