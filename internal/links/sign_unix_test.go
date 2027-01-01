//go:build !windows

package links

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The scripts, run for real on a folder: old links are signed again, everything else in them and beside them stays, and
// what an earlier run left halfway is cleared.
func TestResignScript(t *testing.T) {
	dir := t.TempDir()
	at := "http://localhost:8283/stream/" + signRelease + "/" + signFile + "/x.mkv?s="
	was := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	put := func(name, body string, mode os.FileMode) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, was, was); err != nil {
			t.Fatal(err)
		}
		return p
	}
	odd := put(`A "Show" $(x) \n/One's 100%.strm`, at+"old&amp;n=1\r\nsecond line\n", 0o640)
	bare := put("A/two.strm", at+"old", 0o644)
	right := put("A/three.strm", at+signWant+"\n", 0o644)
	other := put("A/four.strm", "http://tv.example.org/live?s=old\n", 0o644)
	raced := put("A/five.strm", at+"old\n", 0o644)
	half := put("B/.homelab-link.tmp", "http://loc", 0o600)
	put("A/new\nline.strm", at+"old\n", 0o644)
	put("A/t\tab.strm", at+"old\n", 0o644)

	read := func() SignedLibrary {
		t.Helper()
		out, err := exec.Command("sh", "-c", ReadLibraryScript, "sh", dir).Output()
		if err != nil {
			t.Fatal(err)
		}
		return ParseSigned(out, "made-up", func(string) bool { return true }, Own{})
	}
	l := read()
	if l.Links != 4 || len(l.Old) != 3 {
		t.Fatalf("read %+v", l)
	}
	put("A/five.strm", at+"newer\n", 0o644) // written by another meanwhile
	sign := func() {
		t.Helper()
		c := exec.Command("sh", "-c", ResignScript, "sh", dir)
		c.Stdin = strings.NewReader(ResignInput(append(l.Old, Resign{filepath.Join(dir, "gone.strm"), "a", "b"})))
		if out, err := c.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "0" {
			t.Fatalf("%v, printed %q", err, out)
		}
	}
	sign()
	for p, want := range map[string]string{
		odd: at + signWant + "&amp;n=1\r\nsecond line\n", bare: at + signWant, right: at + signWant + "\n",
		other: "http://tv.example.org/live?s=old\n", raced: at + "newer\n",
	} {
		if got, _ := os.ReadFile(p); string(got) != want {
			t.Errorf("%s holds %q, want %q", filepath.Base(p), got, want)
		}
	}
	if fi, _ := os.Stat(odd); fi.Mode().Perm() != 0o640 || !fi.ModTime().After(was) {
		t.Errorf("signed again: mode %v, date %v; Jellyfin reads it again only by a new date", fi.Mode(), fi.ModTime())
	}
	if fi, _ := os.Stat(right); !fi.ModTime().Equal(was) {
		t.Error("a right link was touched")
	}
	if _, err := os.Stat(half); err == nil {
		t.Error("what a run left halfway is still there")
	}
	if l = read(); len(l.Old) != 1 {
		t.Fatalf("left %+v", l.Old)
	}
	if sign(); len(read().Old) != 0 {
		t.Error("a second run didn't finish it")
	}
}

// A drive that keeps no owner or mode (exFAT) fails cp's part, and the link is written all the same. One that can't be
// written is counted, and stays whole.
func TestResignScriptWhereToolsFail(t *testing.T) {
	at := "http://localhost:8283/stream/" + signRelease + "/" + signFile + "/x.mkv?s="
	const real = `PATH=${PATH#*:}; `
	for name, c := range map[string]struct {
		tool, does string
		written    bool
	}{
		"cp keeps no owner":     {"cp", real + `cp "$2" "$3"; echo "cp: can't preserve ownership" >&2; exit 1`, true},
		"cp does nothing":       {"cp", "exit 1", true},
		"mv fails":              {"mv", "exit 1", false},
		"the end can't be read": {"tail", "exit 1", false},
		"it doesn't read back":  {"cmp", "exit 1", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir, bin := t.TempDir(), t.TempDir()
			p := filepath.Join(dir, "a.strm")
			if err := os.WriteFile(p, []byte(at+"old\nmore\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, c.tool), []byte("#!/bin/sh\n"+c.does+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			run := exec.Command("sh", "-c", ResignScript, "sh", dir)
			run.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			run.Stdin = strings.NewReader(ResignInput([]Resign{{p, at + "old", at + signWant}}))
			out, err := run.CombinedOutput()
			want, bad := at+"old\nmore\n", "1"
			if c.written {
				want, bad = at+signWant+"\nmore\n", "0"
			}
			if got, _ := os.ReadFile(p); err != nil || string(got) != want || strings.TrimSpace(string(out)) != bad {
				t.Errorf("holds %q, printed %q, %v; want %q and %s", got, out, err, want, bad)
			}
			if left, _ := os.ReadDir(dir); len(left) != 1 {
				t.Errorf("left %d files", len(left))
			}
		})
	}
}

// A library's link may be the same file as the one in Decypharr's own folder (Sonarr files with a hard link where it
// can), and Decypharr writes its own in place (v2.7.2, pkg/strm/reconcile.go, writeStrm). Written again by us it is a
// file of its own, which nothing Decypharr does reaches.
func TestALinkWrittenAgainIsNoLongerDecypharrs(t *testing.T) {
	dir := t.TempDir()
	theirs, ours := filepath.Join(dir, "strm.strm"), filepath.Join(dir, "library.strm")
	if err := os.WriteFile(theirs, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(theirs, ours); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("sh", "-c", ResignScript, "sh", dir)
	c.Stdin = strings.NewReader(ResignInput([]Resign{{ours, "one", "two"}}))
	if out, err := c.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "0" {
		t.Fatalf("%v, printed %q", err, out)
	}
	if got, _ := os.ReadFile(theirs); string(got) != "one\n" {
		t.Errorf("Decypharr's own became %q", got)
	}
	if err := os.WriteFile(theirs, []byte("three\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(ours); string(got) != "two\n" {
		t.Errorf("Decypharr's writing reached the library: %q", got)
	}
}
