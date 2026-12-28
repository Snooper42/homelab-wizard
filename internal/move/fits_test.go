package move

import (
	"archive/tar"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// bundleOf writes a move file of these entries: a name ending in / is a
// folder, "a -> b" a link, any other a file that holds its own name.
func bundleOf(t *testing.T, entries ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "move.tar")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tw := tar.NewWriter(f)
	add := func(h *tar.Header, body string) {
		h.Mode, h.Size = 0o700, int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	add(&tar.Header{Name: ManifestName, Typeflag: tar.TypeReg}, `{"made":"2026-10-01T00:00:00Z","from":"x"}`)
	for _, e := range entries {
		if name, to, ok := strings.Cut(e, " -> "); ok {
			add(&tar.Header{Name: name, Linkname: to, Typeflag: tar.TypeSymlink}, "")
		} else if strings.HasSuffix(e, "/") {
			add(&tar.Header{Name: e, Typeflag: tar.TypeDir}, "")
		} else {
			add(&tar.Header{Name: e, Typeflag: tar.TypeReg}, e)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func unpackAs(t *testing.T, bundle string, s system) (dir string, copied []string, err error) {
	t.Helper()
	dir = t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, _, copied, err = unpack(bundle, r, s)
	return dir, copied, err
}

// Everything the new computer can't hold is said at once, with nothing
// written: found one at a time, each try would end halfway.
func TestUnpackChecksEveryNameFirst(t *testing.T) {
	bundle := bundleOf(t, "data/appdata/a/fine.txt", "data/appdata/a/12:30.log", "data/appdata/a/nul.txt", "data/appdata/a/dot.", "data/appdata/a/Notes.md", "data/appdata/a/notes.md")
	dir, _, err := unpackAs(t, bundle, system{windows: true, foldsCase: true})
	if err == nil {
		t.Fatal("unpacked")
	}
	for _, want := range []string{"12:30.log", "nul.txt", "a/dot.", "Notes.md and data/appdata/a/notes.md", "move out again"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("doesn't say %q: %v", want, err)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("wrote %v first", left)
	}
	// A Mac's disk takes only the last two for one file. Windows, also when it
	// plays a Mac here, refuses the other names itself.
	mac := bundle
	if runtime.GOOS == "windows" {
		mac = bundleOf(t, "data/appdata/a/fine.txt", "data/appdata/a/Notes.md", "data/appdata/a/notes.md")
	}
	dir, _, err = unpackAs(t, mac, system{foldsCase: true})
	if err == nil || strings.Contains(err.Error(), "nul.txt") || !strings.Contains(err.Error(), "Notes.md and data/appdata/a/notes.md") {
		t.Errorf("on a Mac: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("on a Mac: wrote %v first", left)
	}
}

// Windows makes no links for most accounts, so a link inside the homelab
// folder becomes a copy of what it leads to, through other links too.
func TestUnpackCopiesLinksForWindows(t *testing.T) {
	bundle := bundleOf(t, "appdata/npm/live/x/cert.pem -> ../../archive/x/cert2.pem", "appdata/npm/archive/x/cert2.pem",
		"appdata/now -> npm/archive", "appdata/again -> now", "appdata/nothing -> gone.txt", "appdata/round -> round", "appdata/npm/up -> ../npm", "appdata/live -> npm/live")
	dir, copied, err := unpackAs(t, bundle, system{windows: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"appdata/npm/live/x/cert.pem", "appdata/now/x/cert2.pem", "appdata/again/x/cert2.pem", "appdata/live/x/cert.pem"} {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil || string(data) != "appdata/npm/archive/x/cert2.pem" {
			t.Errorf("%s: %q %v", rel, data, err)
		}
	}
	if info, err := os.Lstat(filepath.Join(dir, "appdata", "npm", "live", "x", "cert.pem")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("not a copy: %v %v", info, err)
	}
	slices.Sort(copied)
	if want := []string{"appdata/again", "appdata/live", "appdata/now", "appdata/npm/live/x/cert.pem"}; !slices.Equal(copied, want) {
		t.Errorf("copied %v, want %v", copied, want)
	}
}

// A link out of the homelab folder is refused before anything is written,
// but for one in an app's own data, where it names a path in its container.
func TestUnpackRefusesLinksOutside(t *testing.T) {
	for _, link := range []string{"data/people.json -> /etc/passwd", "stacks/custom/x -> ../../../x"} {
		dir, _, err := unpackAs(t, bundleOf(t, ".env", link), system{})
		if err == nil || !strings.Contains(err.Error(), "outside the homelab folder") {
			t.Errorf("%s: %v", link, err)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: wrote %v first", link, left)
		}
	}
	container := bundleOf(t, "data/appdata/a/log -> /config/log")
	if _, _, err := unpackAs(t, container, system{windows: true}); err == nil {
		t.Error("Windows can't make it, and there is nothing to copy")
	}
	if runtime.GOOS == "windows" {
		return
	}
	dir, _, err := unpackAs(t, container, system{})
	if to, _ := os.Readlink(filepath.Join(dir, "data", "appdata", "a", "log")); err != nil || to != "/config/log" {
		t.Errorf("an app's own link: %q %v", to, err)
	}
}

// Nothing is written, nor a mode set, through a link: one in the bundle, or
// one that was in the folder before, to outside the homelab or inside it.
func TestUnpackNeverFollowsALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		return // no link is ever made there
	}
	outside := t.TempDir()
	kept := filepath.Join(outside, "file")
	in := func(entries ...string) []string { return append([]string{"data/appdata/b/kept"}, entries...) }
	for _, c := range []struct {
		name    string
		entries []string
		before  string // a link already in the folder at data/appdata/a
		refused bool
	}{
		{"a folder that is a link outside", in("data/appdata/a -> "+outside, "data/appdata/a/file"), "", true},
		{"a folder that is a link inside", in("data/appdata/a -> b", "data/appdata/a/kept"), "", true},
		{"a file that is a link outside", in("data/appdata/a -> "+kept, "data/appdata/a"), "", false},
		{"a file that is a link inside", in("data/appdata/a -> b/kept", "data/appdata/a"), "", false},
		{"a folder's own mode", in("data/appdata/a -> "+outside, "data/appdata/a/"), "", false},
		{"a folder link here before, outside", in("data/appdata/a/file"), outside, true},
		{"a folder link here before, inside", in("data/appdata/a/kept"), "b", true},
		{"a file link here before", in("data/appdata/a"), kept, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := os.WriteFile(kept, []byte("mine"), 0o640); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(outside, 0o750); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "data", "appdata"), 0o755); err != nil {
				t.Fatal(err)
			}
			if c.before != "" {
				if err := os.Symlink(c.before, filepath.Join(dir, "data", "appdata", "a")); err != nil {
					t.Fatal(err)
				}
			}
			r, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if _, _, _, err := unpack(bundleOf(t, c.entries...), r, system{}); (err != nil) != c.refused {
				t.Errorf("refused %v, want %v: %v", err != nil, c.refused, err)
			}
			if data, _ := os.ReadFile(kept); string(data) != "mine" {
				t.Errorf("wrote outside: %q", data)
			}
			if data, _ := os.ReadFile(filepath.Join(dir, "data", "appdata", "b", "kept")); string(data) != "data/appdata/b/kept" {
				t.Errorf("wrote through a link inside: %q", data)
			}
			for path, mode := range map[string]os.FileMode{kept: 0o640, outside: 0o750} {
				if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
					t.Errorf("%s: %v %v, want mode %v", path, info.Mode(), err, mode)
				}
			}
		})
	}
}
