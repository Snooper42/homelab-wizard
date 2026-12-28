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
		return ParseSigned(out, "made-up")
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
		if out, err := c.CombinedOutput(); err != nil || strings.Contains(string(out), "s=") {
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
