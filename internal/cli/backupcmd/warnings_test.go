package backupcmd

import (
	"slices"
	"testing"
)

// What Duplicati v2.4.1.1 printed for a restore whole but for two links, and
// what is said of it: no line on how far it got, and no place inside its
// container.
func TestDuplicatisWarningsInPlainWords(t *testing.T) {
	const out = `Restore started at 12/29/2026 4:18:27 AM
  Listing remote folder ...
  Downloading file duplicati-20261229T041823Z.dlist.zip.aes (1.325 KiB) ...
  2 files need to be restored (4 bytes)
Skipping creation of symlink /restore/app/abs -> /config/lib/b because it points outside the restore target
Failed to apply metadata to file: "/restore/app/", message: The file '/restore/app' already exists. => The file '/restore/app' already exists.
Something new about /restore/app/a
  0 files need to be restored (0 bytes)
Verifying restored files ...
Completing restore on destination ...
Restored 3 (4 bytes) files to /restore
Duration of restore: 00:00:00
`
	want := []string{
		"app/abs is a link to a place outside its folder, so it was left out",
		"app/ came back, but not its date or who may open it",
		"Something new about app/a",
	}
	if got := warnings([]byte(out)); !slices.Equal(got, want) {
		t.Errorf("said %q, want %q", got, want)
	}
}
