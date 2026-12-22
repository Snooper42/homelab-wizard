package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestExport(t *testing.T) {
	ctrs := append(ghostfolioDB(), docker.FakeContainer{Name: "homelab_immich-immich-database-1", Image: "postgres", Running: true, Project: "homelab_immich", Service: "immich-database"})
	calls := clitest.FakeDocker(t, ctrs)
	root, _ := clitest.RepoCopy(t, "IMMICH_UPLOAD_LOCATION=/Volumes/Photos")
	vault := filepath.Join(root, "recovery-staging", "secrets", "bitwarden_encrypted_export_20261001.json")
	if err := os.MkdirAll(filepath.Dir(vault), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vault, []byte(`{"encrypted":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "export")
	if o, code := homelabCmd(t, root, "", "export", "--to", out); code == 0 && !strings.Contains(o, "Preview") {
		t.Fatalf("without --apply it only shows the plan (exit %d):\n%s", code, o)
	}
	o, code := homelabCmd(t, root, "", "export", "--to", out, "--apply")
	if code != 0 {
		t.Fatalf("exit %d:\n%s\n%s", code, o, clitest.ReadCalls(t, calls))
	}
	for path, want := range map[string]string{
		"tables/ghostfolio-db/1/tx.csv":                      "1,coffee",
		"photos/albums.csv":                                  "Summer,anna@example.com,IMG_1.HEIC," + filepath.Join("/Volumes/Photos", "library", "anna", "IMG_1.HEIC"), // where the original is, in this system's terms
		"passwords/bitwarden_encrypted_export_20261001.json": "encrypted",
		"README.html":                                        "Photos (Immich)",
	} {
		data, err := os.ReadFile(filepath.Join(out, path))
		if err != nil || !strings.Contains(string(data), want) {
			t.Errorf("%s: %q, %v", path, data, err)
		}
	}
}

// --photos with the photos' drive unplugged is a failed export, said in the README too: it used to end well with
// "0 originals copied", which reads as if the photos were safe in it. Plugged in, the originals are there.
func TestExportSaysWhenThePhotosAreNotThere(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_immich-immich-database-1", Image: "postgres", Running: true, Project: "homelab_immich", Service: "immich-database"}})
	drive := filepath.Join(t.TempDir(), "Photos")
	root, _ := clitest.RepoCopy(t, "IMMICH_UPLOAD_LOCATION="+drive)

	out := filepath.Join(t.TempDir(), "unplugged")
	o, code := homelabCmd(t, root, "", "export", "--photos", "--to", out, "--apply")
	if code == 0 || !strings.Contains(o, "is its drive plugged in?") || strings.Contains(o, "originals copied") {
		t.Fatalf("exit %d with the drive unplugged:\n%s", code, o)
	}
	readme, err := os.ReadFile(filepath.Join(out, "README.html"))
	if err != nil || !strings.Contains(string(readme), "is its drive plugged in?") {
		t.Errorf("the README does not say the photos are missing: %v\n%s", err, readme)
	}

	original := filepath.Join(drive, "library", "anna", "IMG_1.HEIC")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(original, []byte("a photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	out = filepath.Join(t.TempDir(), "plugged")
	if o, code = homelabCmd(t, root, "", "export", "--photos", "--to", out, "--apply"); code != 0 || !strings.Contains(o, "1 originals copied") {
		t.Fatalf("exit %d with the drive there:\n%s", code, o)
	}
	if got, err := os.ReadFile(filepath.Join(out, "photos", "library", "anna", "IMG_1.HEIC")); err != nil || string(got) != "a photo" {
		t.Errorf("the original: %q, %v", got, err)
	}
	albums, err := os.ReadFile(filepath.Join(out, "photos", "albums.csv"))
	if err != nil || !strings.Contains(string(albums), "photos/library/anna/IMG_1.HEIC") {
		t.Errorf("the albums do not point at the copies: %v\n%s", err, albums)
	}
}

// The README counts the vault exports that are in the export, not the ones it meant to copy: someone who counts on
// it before wiping a Mac must not be told of a vault that isn't there.
func TestExportCountsOnlyTheVaultsItCopied(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "")
	secrets := filepath.Join(root, "recovery-staging", "secrets")
	if err := os.MkdirAll(secrets, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secrets, "bitwarden_encrypted_export_1.json"), []byte(`{"encrypted":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "gone.json"), filepath.Join(secrets, "bitwarden_encrypted_export_2.json")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "export")
	o, code := homelabCmd(t, root, "", "export", "--to", out, "--apply")
	if code == 0 || !strings.Contains(o, "the vault export bitwarden_encrypted_export_2.json") {
		t.Fatalf("exit %d with a vault that can't be read:\n%s", code, o)
	}
	readme, err := os.ReadFile(filepath.Join(out, "README.html"))
	if err != nil || !strings.Contains(string(readme), "1 encrypted vault exports") || strings.Contains(string(readme), "2 encrypted vault exports") {
		t.Errorf("the README's count: %v\n%s", err, readme)
	}
}
