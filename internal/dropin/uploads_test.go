package dropin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A phone's file comes in parts, whole and with its own date at the end; a part sent twice, since its answer was lost,
// is there once, and what lies outside the file is refused.
func TestUploadsComeInParts(t *testing.T) {
	u := UploadsIn(t.TempDir())
	taken := time.Date(2026, 7, 4, 10, 0, 0, 0, time.UTC)
	part := func(id string, at int64, data string) (string, error) {
		return u.Take(Part{ID: id, Name: "IMG_1.jpg", Size: 9, At: at, Data: []byte(data), Modified: taken.UnixMilli()})
	}
	id, err := part("", 0, "abcd")
	if err != nil {
		t.Fatal(err)
	}
	for _, again := range []string{"XXXX", "efgh"} { // the second time is the one that counts
		if got, err := part(id, 4, again); err != nil || got != id {
			t.Fatalf("%q %v", got, err)
		}
	}
	for at, data := range map[int64]string{-1: "a", 9: "j", 8: "ij", 20: "a", 7: ""} {
		if _, err := part(id, at, data); err == nil {
			t.Errorf("took %q at %d", data, at)
		}
	}
	if _, err := part(id, 8, "i"); err != nil {
		t.Fatal(err)
	}
	path, err := u.Path(id)
	if err != nil || filepath.Base(path) != "IMG_1.jpg" {
		t.Fatalf("%s %v", path, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "abcdefghi" {
		t.Errorf("it reads %q", b)
	}
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(taken) {
		t.Errorf("its date: %v %v", info.ModTime(), err)
	}
	u.Off(id)
	if _, err := u.Path(id); err == nil {
		t.Error("still there once let go")
	}
}

// Nothing a phone says names a place outside its own folder, and what can't be a file here is refused before anything is kept.
func TestUploadsStayInTheirFolder(t *testing.T) {
	root := t.TempDir()
	u := UploadsIn(root)
	keep := filepath.Join(root, "data", "keep")
	if err := os.MkdirAll(keep, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"../keep", "keep", "..", "", strings.Repeat("a", 31), "/" + strings.Repeat("a", 32)} {
		u.Off(id)
		if _, err := u.Path(id); err == nil {
			t.Errorf("%q is a file", id)
		}
		if id != "" {
			if _, err := u.Take(Part{ID: id, Name: "a.pdf", Size: 1, Data: []byte("a")}); err == nil {
				t.Errorf("%q took a part", id)
			}
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("a folder beside it went")
	}
	id, err := u.Take(Part{Name: "../../../etc/passwd.pdf", Size: 1, Data: []byte("a")})
	if err != nil {
		t.Fatal(err)
	}
	if path, _ := u.Path(id); filepath.Dir(filepath.Dir(path)) != u.Dir {
		t.Errorf("it's in %s", path)
	}
	for name, p := range map[string]Part{
		"empty":     {Name: "a.pdf"},
		"too large": {Name: "a.pdf", Size: MaxUpload + 1, Data: []byte("a")},
		"no name":   {Name: " ", Size: 1, Data: []byte("a")},
		"hidden":    {Name: ".env", Size: 1, Data: []byte("a")},
		"no data":   {Name: "a.pdf", Size: 1},
	} {
		if _, err := u.Take(p); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	long, err := fileName(strings.Repeat("é", 300) + ".jpg")
	if err != nil || len(long) > 200 || !strings.HasSuffix(long, "é.jpg") {
		t.Errorf("a long name: %q %v", long, err)
	}
	if in, _ := os.ReadDir(u.Dir); len(in) != 1 {
		t.Errorf("%d are kept, want the one that was taken", len(in))
	}
}

// One left half-way goes after an hour; one still coming stays, and too many at once are refused.
func TestUploadsLeftHalfWayGo(t *testing.T) {
	u := UploadsIn(t.TempDir())
	first := func() (string, error) { return u.Take(Part{Name: "a.pdf", Size: 2, Data: []byte("a")}) }
	old, err := first()
	if err != nil {
		t.Fatal(err)
	}
	ago := time.Now().Add(-2 * time.Hour)
	path, _ := u.Path(old)
	for _, p := range []string{path, filepath.Dir(path)} {
		if err := os.Chtimes(p, ago, ago); err != nil {
			t.Fatal(err)
		}
	}
	for n := range uploadMany {
		if _, err := first(); err != nil {
			t.Fatalf("number %d: %v", n+1, err)
		}
	}
	if _, err := u.Path(old); err == nil {
		t.Error("the old one is still there")
	}
	if _, err := first(); err == nil {
		t.Error("one too many was taken")
	}
}

// From a phone a paper and a photo have their apps; Library's kinds are said to be its.
func TestPlacesForAPhone(t *testing.T) {
	for name, want := range map[string]struct {
		to      string
		library bool
	}{"IMG_1.HEIC": {"immich-server paperless", false}, "Lease.pdf": {"paperless", true}, "Heat (1995).mkv": {"", true}, "setup.exe": {"", false}, ".env": {"", false}} {
		to, library := PlacesFor(name)
		if strings.Join(to, " ") != want.to || library != want.library {
			t.Errorf("%s: %v %v", name, to, library)
		}
	}
}
