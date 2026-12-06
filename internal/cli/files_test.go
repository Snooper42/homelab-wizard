package cli_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
)

// CopyTree keeps the folders and each file's mode, replaces what dst already
// held, and leaves links out.
func TestCopyTreeKeepsFoldersAndModes(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "top.txt"), []byte("top"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a", "b", "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "top.txt"), []byte("an older, longer copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("not to be copied"), 0o600); err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(outside, filepath.Join(src, "link")) == nil

	if err := cli.CopyTree(src, dst, false); err != nil {
		t.Fatalf("CopyTree: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "top.txt")); string(got) != "top" {
		t.Errorf("top.txt = %q, want %q (replaced, not appended to)", got, "top")
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "a", "b", "run.sh")); string(got) != "#!/bin/sh\n" {
		t.Errorf("a/b/run.sh = %q", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dst, "a", "b", "run.sh"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Errorf("run.sh mode = %v, want 0755", info.Mode().Perm())
		}
	}
	if linked {
		if _, err := os.Lstat(filepath.Join(dst, "link")); !os.IsNotExist(err) {
			t.Errorf("the link was copied (err %v); links are left out", err)
		}
	}
}

// Private copies are readable by this account alone, whatever the source's mode.
func TestCopyTreePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		return // Windows has no Unix modes to compare.
	}
	src, dst := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(src, ".env"), []byte("X=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cli.CopyTree(src, dst, true); err != nil {
		t.Fatalf("CopyTree: %v", err)
	}
	info, err := os.Stat(filepath.Join(dst, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf(".env mode = %v, want 0600", info.Mode().Perm())
	}
}

// A missing source copies nothing and is no error; dst is not even made.
func TestCopyTreeMissingSource(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "dst")
	if err := cli.CopyTree(filepath.Join(t.TempDir(), "gone"), dst, false); err != nil {
		t.Fatalf("CopyTree of a missing source: %v", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Errorf("dst was made (err %v)", err)
	}
}

// A file that can't be written is an error, not a silent skip.
func TestCopyTreeUnwritableDestination(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "file-not-folder")
	if err := os.WriteFile(dst, []byte("in the way"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cli.CopyTree(src, dst, false); err == nil {
		t.Error("CopyTree into a path that is a file: no error")
	}
}
