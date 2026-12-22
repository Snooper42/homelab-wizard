package backupcmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Moving and rolling back refuse a folder inside the one they replace; a
// folder that only starts with the same letters is another folder.
func TestInsideFolder(t *testing.T) {
	root := t.TempDir()
	for _, c := range []struct {
		path string
		want bool
	}{
		{root, true},
		{filepath.Join(root, "appdata", "mealie"), true},
		{filepath.Join(root, "..") + string(filepath.Separator) + filepath.Base(root), true},
		{root + "-old", false},
		{filepath.Dir(root), false},
		{filepath.Join(root, "appdata", "..", "..", "elsewhere"), false},
		{filepath.Join(root, "..data"), true}, // a name that starts with two dots, not the folder above
	} {
		if got := insideFolder(c.path, root); got != c.want {
			t.Errorf("insideFolder(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

// Settings moved from another system: its folders are not this machine's.
func TestAbsElsewhere(t *testing.T) {
	for v, want := range map[string]bool{
		"/Volumes/Media": true, `D:\Media`: true, "d:/Media": true,
		"./backups": false, "~/Media": false, "": false, "D:": false, "ab:/x": false, "1:/x": false,
	} {
		if got := absElsewhere(v); got != want {
			t.Errorf("absElsewhere(%q) = %v, want %v", v, got, want)
		}
	}
}

// Duplicati puts a restored file under its source's own folders, or not:
// both are found, the plain place first, and none is an error, not empty.
func TestFindRestored(t *testing.T) {
	into := t.TempDir()
	rel := filepath.Join("secrets", "homelab.env")
	if _, err := findRestored(into, rel); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nothing restored: %v", err)
	}
	put := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(into, "source", rel), "under source")
	if data, err := findRestored(into, rel); err != nil || string(data) != "under source" {
		t.Fatalf("under source: %q, %v", data, err)
	}
	put(filepath.Join(into, rel), "plain")
	if data, err := findRestored(into, rel); err != nil || string(data) != "plain" {
		t.Fatalf("the plain place: %q, %v", data, err)
	}
}

// A failed restore says why, not where in Duplicati's code.
func TestWithoutTrace(t *testing.T) {
	out := "Restoring\n\nThe passphrase is wrong\n   at Duplicati.Library.Main.Run()\n--- End of stack trace ---\nExit 100"
	if got := string(withoutTrace([]byte(out))); got != "Restoring\nThe passphrase is wrong\nExit 100" {
		t.Errorf("got %q", got)
	}
}

// A registry with a port keeps it: its colon is no tag's.
func TestAReferencesRepository(t *testing.T) {
	const digest = "@sha256:0123"
	for ref, want := range map[string][2]string{ // without its digest, and its repository
		"postgres:16":                       {"postgres:16", "postgres"},
		"ghcr.io/a/b:latest" + digest:       {"ghcr.io/a/b:latest", "ghcr.io/a/b"},
		"registry.example.test:5000/a/b":    {"registry.example.test:5000/a/b", "registry.example.test:5000/a/b"},
		"registry.example.test:5000/a/b:v1": {"registry.example.test:5000/a/b:v1", "registry.example.test:5000/a/b"},
	} {
		if got := withoutDigest(ref); got != want[0] {
			t.Errorf("withoutDigest(%q) = %q", ref, got)
		}
		if got := RepositoryOf(ref); got != want[1] {
			t.Errorf("RepositoryOf(%q) = %q", ref, got)
		}
	}
}

// Restoring a database: PostgreSQL's expected complaints about the role and
// database that are there already are not failures; anything else is.
func TestDumpErrorsKeepsTheRealOnes(t *testing.T) {
	out := strings.Join([]string{
		"CREATE TABLE",
		`ERROR:  role "postgres" already exists`,
		`  ERROR:  relation "assets" does not exist  `,
		"FATAL:  the database system is shutting down",
	}, "\n")
	got := DumpErrors([]byte(out))
	if len(got) != 2 || got[0] != `ERROR:  relation "assets" does not exist` || !strings.HasPrefix(got[1], "FATAL:") {
		t.Errorf("got %q", got)
	}
}
