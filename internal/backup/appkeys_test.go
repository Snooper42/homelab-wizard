package backup

import (
	"archive/tar"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// asTheApp reads files as the container does.
func asTheApp(dir string, names []string, w io.Writer) error {
	tw := tar.NewWriter(w)
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "./" + n, Mode: 0o600, Size: int64(len(data))}); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
	}
	return tw.Close()
}

func appKeysHere(t *testing.T) (folders []AppsFolder, put func(rel, body string, mode fs.FileMode)) {
	t.Helper()
	root := t.TempDir()
	openFile = func(name string) (*os.File, error) {
		if strings.Contains(name, "key") {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
		}
		return os.Open(name)
	}
	mode := anyoneMayRead
	if runtime.GOOS == "windows" { // no modes there: each is opened, as one that is not everyone's
		anyoneMayRead = func(fs.FileInfo) bool { return false }
	}
	t.Cleanup(func() { openFile, anyoneMayRead = os.Open, mode })
	return []AppsFolder{{"appdata", filepath.Join(root, "data", "appdata")}, {"homelab-appdata", filepath.Join(root, "appdata")}}, func(rel, body string, mode fs.FileMode) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
}

// What only an app may read is copied from both folders and comes back where
// it is missing, never over a file that is there.
func TestAppKeysCopiedAndPutBack(t *testing.T) {
	folders, put := appKeysHere(t)
	put("data/appdata/npm/data/keys.json", "made up", 0o600)
	put("data/appdata/npm/plain.json", "everyone's", 0o600)
	put("appdata/frigate/key", "made up too", 0o600)
	put("appdata/big/key.bin", strings.Repeat("x", AppKeysMax+1), 0o600)
	dst := filepath.Join(t.TempDir(), "secrets", AppKeysFolder)
	var asked []string
	n, left, err := CopyAppKeys(folders, dst, func(dir string, names []string, w io.Writer) error {
		asked = append(asked, names...)
		return asTheApp(dir, names, w)
	})
	if err != nil || n != 2 || !slices.Equal(left, []string{"homelab-appdata/big/key.bin"}) {
		t.Fatalf("copied %d, left %q: %v", n, left, err)
	}
	if !slices.Equal(asked, []string{"npm/data/keys.json", "frigate/key"}) {
		t.Errorf("the container was asked for %q", asked)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "appdata", "npm", "data", "keys.json")); string(got) != "made up" {
		t.Errorf("the copy holds %q", got)
	}

	back := []AppsFolder{{"appdata", filepath.Join(t.TempDir(), "appdata")}, {"homelab-appdata", filepath.Join(t.TempDir(), "appdata")}}
	kept := filepath.Join(back[1].Dir, "frigate", "key")
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := PutAppKeysBack(dst, back); err != nil || n != 1 {
		t.Fatalf("put back %d: %v", n, err)
	}
	if got, _ := os.ReadFile(filepath.Join(back[0].Dir, "npm", "data", "keys.json")); string(got) != "made up" {
		t.Errorf("put back %q", got)
	}
	if got, _ := os.ReadFile(kept); string(got) != "newer" {
		t.Errorf("a file that was there became %q", got)
	}
}

// With nothing of the kind, no container runs and no copy is left behind; a
// night that can't read them keeps the last one's.
func TestAppKeysWithNoneAndWhenReadingFails(t *testing.T) {
	folders, put := appKeysHere(t)
	put("data/appdata/npm/keys.json", "made up", 0o600)
	dst := filepath.Join(t.TempDir(), AppKeysFolder)
	copied := filepath.Join(dst, "appdata", "npm", "keys.json")
	if _, _, err := CopyAppKeys(folders, dst, asTheApp); err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]ReadFor{
		"it fails":       func(string, []string, io.Writer) error { return errors.New("no such image") },
		"nothing comes":  func(_ string, _ []string, w io.Writer) error { return tar.NewWriter(w).Close() },
		"it is cut off":  func(_ string, _ []string, w io.Writer) error { _, err := w.Write(make([]byte, 100)); return err },
		"something else": func(dir string, _ []string, w io.Writer) error { return outside(w, "../../.env") },
		"another's":      func(dir string, _ []string, w io.Writer) error { return outside(w, "npm/plain.json") },
	} {
		if n, _, err := CopyAppKeys(folders, dst, read); err == nil || n != 0 {
			t.Errorf("%s: %d copied, %v", name, n, err)
		}
		if got, _ := os.ReadFile(copied); string(got) != "made up" {
			t.Errorf("%s: the last copy is now %q", name, got)
		}
	}
	if err := os.Remove(filepath.Join(folders[0].Dir, "npm", "keys.json")); err != nil {
		t.Fatal(err)
	}
	n, _, err := CopyAppKeys(folders, dst, func(string, []string, io.Writer) error { t.Error("a container ran for nothing"); return nil })
	if _, gone := os.Stat(dst); err != nil || n != 0 || !errors.Is(gone, fs.ErrNotExist) {
		t.Errorf("%d copied, %v; the old copy: %v", n, err, gone)
	}
}

func outside(w io.Writer, name string) error {
	tw := tar.NewWriter(w)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o600}); err != nil {
		return err
	}
	return tw.Close()
}

// A link in an app's folder doesn't lead a key out of it.
func TestAppKeysAreNotPutBackThroughALink(t *testing.T) {
	src, dir, elsewhere := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "appdata", "npm"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "appdata", "npm", "key"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "npm")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if _, err := PutAppKeysBack(src, []AppsFolder{{"appdata", dir}}); err == nil {
		t.Error("it said nothing")
	}
	if got, _ := os.ReadDir(elsewhere); len(got) > 0 {
		t.Errorf("%s was written outside the folder", got[0].Name())
	}
}

// What this account may not read no backup has, so an app with any of it can't go back to a night.
func TestUnreadable(t *testing.T) {
	appKeysHere(t)
	dir := t.TempDir()
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("plain.json")
	if lacks, err := Unreadable(dir); lacks || err != nil {
		t.Errorf("all may be read: %v, %v", lacks, err)
	}
	write("key")
	if lacks, err := Unreadable(dir); !lacks || err != nil {
		t.Errorf("one may not: %v, %v", lacks, err)
	}
}
