package lockedfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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

// CreateIn makes an app's first file: in its folder only, through a link that
// stays there, and never over a file that must not be there yet.
func TestCreateIn(t *testing.T) {
	dir, outside := filepath.Join(t.TempDir(), "app"), t.TempDir()
	name := filepath.Join("in", "first.conf")
	read := func(n string) string {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Error(err)
		}
		return string(got)
	}
	if err := CreateIn(dir, name, []byte("the first, and long"), 0o600, os.O_EXCL); err != nil {
		t.Fatal(err)
	}
	if err := CreateIn(dir, name, []byte("again"), 0o600, os.O_EXCL); !errors.Is(err, fs.ErrExist) || read(name) != "the first, and long" {
		t.Errorf("over one that is there: %v, now %q", err, read(name))
	}
	if err := CreateIn(dir, name, []byte("short"), 0o600, 0); err != nil || read(name) != "short" {
		t.Errorf("written anew: %v, %q", err, read(name))
	}
	if err := CreateIn(dir, "in", []byte("x"), 0o600, 0); err == nil {
		t.Error("wrote a file over a folder")
	}

	for at, to := range map[string]string{"stays": "made.conf", "out": filepath.Join(outside, "made.conf"), "far": outside} {
		if err := os.Symlink(to, filepath.Join(dir, at)); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	if err := CreateIn(dir, "stays", []byte("ours"), 0o600, 0); err != nil || read("made.conf") != "ours" {
		t.Errorf("a link that stays: %v", err)
	}
	for _, n := range []string{"out", filepath.Join("far", "made.conf"), filepath.Join("far", "deep", "made.conf")} {
		err := CreateIn(dir, n, []byte("ours"), 0o600, 0)
		if err == nil || !strings.Contains(err.Error(), filepath.ToSlash(n)+" in "+dir+" is a link that leads out of that folder") {
			t.Errorf("%s: %v", n, err)
		}
	}
	// Whoever asks can tell that refusal, also wrapped, from any other error.
	_, refused := ReadIn(dir, "out")
	_, gone := ReadIn(dir, "not there")
	if !LeadsOut(fmt.Errorf("its key: %w", refused)) || gone == nil || LeadsOut(gone) || LeadsOut(nil) {
		t.Errorf("refused %v; not there %v", refused, gone)
	}
	if all, _ := os.ReadDir(outside); len(all) != 0 {
		t.Errorf("%s was made elsewhere", all[0].Name())
	}
}

// What can't be written says so, and leaves what was there and no half file.
func TestInFolderThatCannotBeWritten(t *testing.T) {
	top := t.TempDir()
	file := filepath.Join(top, "a file")
	if err := os.WriteFile(file, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The app's folder is a file.
	if _, err := ReadIn(file, "x"); err == nil {
		t.Error("read in a file")
	}
	if err := WriteIn(file, "x", nil, 0o600); err == nil {
		t.Error("wrote in a file")
	}
	if err := CreateIn(file, "x", nil, 0o600, 0); err == nil {
		t.Error("made one in a file")
	}
	// So is a folder on the way.
	for _, err := range []error{WriteIn(top, filepath.Join("a file", "x"), nil, 0o600), CreateIn(top, filepath.Join("a file", "x"), nil, 0o600, 0)} {
		if err == nil || strings.Contains(err.Error(), "is a link") {
			t.Errorf("a file on the way: %v", err)
		}
	}
	// A folder has the name.
	if err := os.MkdirAll(filepath.Join(top, "taken", "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	was := RenameWait
	RenameWait = 10 * time.Millisecond
	t.Cleanup(func() { RenameWait = was })
	if err := WriteIn(top, "taken", []byte("x"), 0o600); err == nil {
		t.Error("wrote a file over a folder")
	}
	if got, _ := os.ReadFile(file); string(got) != "kept" {
		t.Errorf("the file holds %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(top, "*.tmp*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}
