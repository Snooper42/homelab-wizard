package backup

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/history"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func listed(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func TestCopyRecordsTakesTheRecordsAndLeavesTheRest(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	write(t, filepath.Join(data, "phones.json"), `{"phones":[]}`)
	write(t, filepath.Join(data, "people.json"), `[]`)
	write(t, filepath.Join(data, "people", "anna.html"), "<p>Anna</p>")
	write(t, filepath.Join(data, "sso", "karakeep.env"), "OAUTH_CLIENT_SECRET=s")
	write(t, filepath.Join(data, "finance-ledger.json"), `{"transactions":[]}`)
	write(t, filepath.Join(data, "finance-receipts", "0123456789abcdef0123456789abcdef.jpg"), "a receipt")
	write(t, filepath.Join(data, "appdata", "ntfy", "user.db"), "app data")
	write(t, filepath.Join(data, "icons", "ntfy"), "icon")
	write(t, filepath.Join(data, "sync", "notes.txt"), "a synced file")
	write(t, filepath.Join(data, "notes.txt"), "not a record")

	dst := filepath.Join(t.TempDir(), "secrets", RecordsFolder)
	n, err := CopyRecords(data, dst)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"finance-ledger.json", "finance-receipts/0123456789abcdef0123456789abcdef.jpg", "people.json", "people/anna.html", "phones.json", "sso/karakeep.env"}
	if got := listed(t, dst); !slices.Equal(got, want) || n != len(want) {
		t.Fatalf("copied %d: %v, want %v", n, got, want)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(dst, "sso", "karakeep.env"))
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("a copied record is %v, want 0600", fi.Mode().Perm())
		}
	}

	// The next night: a phone removed and a person gone are gone from the
	// copy too, and nothing is left beside it.
	if err := os.Remove(filepath.Join(data, "phones.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(data, "people")); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyRecords(data, dst); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, dst); !slices.Equal(got, []string{"finance-ledger.json", "finance-receipts/0123456789abcdef0123456789abcdef.jpg", "people.json", "sso/karakeep.env"}) {
		t.Errorf("second night: %v", got)
	}
	if _, err := os.Stat(dst + ".new"); !os.IsNotExist(err) {
		t.Errorf("the working copy was left behind: %v", err)
	}
}

// A film moved to the homelab's own player finds its way back by data/links-player.json: each night's copy has it, as the
// .json record it is.
func TestTheNightlyCopyHasTheLinksWayBack(t *testing.T) {
	data, dst := t.TempDir(), filepath.Join(t.TempDir(), "secrets", RecordsFolder)
	const kept = `{"aaaa/bbbb":"http://links.example.org/stream/aaaa/1/Heat.mkv?s="}`
	write(t, filepath.Join(data, "links-player.json"), kept)
	if _, err := CopyRecords(data, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "links-player.json")); err != nil || string(got) != kept {
		t.Errorf("%s, %v", got, err)
	}
}

func TestCopyRecordsWithNothingToCopy(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "secrets", RecordsFolder)
	if n, err := CopyRecords(filepath.Join(root, "missing"), dst); err != nil || n != 0 {
		t.Fatalf("no data folder: %d, %v", n, err)
	}
	write(t, filepath.Join(dst, "old.json"), "{}")
	empty := filepath.Join(root, "data")
	if err := os.MkdirAll(filepath.Join(empty, "appdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if n, err := CopyRecords(empty, dst); err != nil || n != 0 {
		t.Fatalf("no records: %d, %v", n, err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Errorf("an old copy stayed with no records left: %v", err)
	}
}

// The record of what was done goes with the records, as a copy SQLite
// made, which opens on its own.
func TestCopyRecordsSnapshotsTheHistory(t *testing.T) {
	root := t.TempDir()
	d, err := history.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Add(history.Entry{Kind: "restart", App: "immich", Who: history.Watchdog, Text: "Restarted Immich"}); err != nil {
		t.Fatal(err)
	}
	defer d.Close() // still open, as the agent would have it
	dst := filepath.Join(t.TempDir(), "data")
	n, err := CopyRecords(filepath.Join(root, "data"), dst)
	if err != nil || n != 1 {
		t.Fatalf("copied %d: %v", n, err)
	}
	got, err := history.List(filepath.Dir(dst), history.Filter{})
	if err != nil || len(got) != 1 || got[0].Text != "Restarted Immich" {
		t.Fatalf("the copy: %+v %v", got, err)
	}
}

// A household member's own Finances (data/members/<username>/data: their
// plan, ledger and receipts, kept apart from the household's) are records
// too: the encrypted Secrets job takes them off-site with the rest, so a
// lost disk doesn't lose them.
func TestCopyRecordsTakesAMembersOwnFinances(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	write(t, filepath.Join(data, "members", "anna", "data", "finance.json"), `{"accounts":[]}`)
	write(t, filepath.Join(data, "members", "anna", "data", "finance-ledger.json"), `{"transactions":[]}`)
	write(t, filepath.Join(data, "members", "anna", "data", "finance-receipts", "0123456789abcdef0123456789abcdef.jpg"), "a receipt")
	dst := filepath.Join(t.TempDir(), "secrets", RecordsFolder)
	if _, err := CopyRecords(data, dst); err != nil {
		t.Fatal(err)
	}
	want := []string{"members/anna/data/finance-ledger.json", "members/anna/data/finance-receipts/0123456789abcdef0123456789abcdef.jpg", "members/anna/data/finance.json"}
	if got := listed(t, dst); !slices.Equal(got, want) {
		t.Fatalf("copied %v, want %v", got, want)
	}
}

// A records copy that can't be put in place leaves the last night's there,
// and one cut off between its two renames is put back by the next.
func TestCopyRecordsKeepsTheLastCopyWhenTheNewOneCannotGoIn(t *testing.T) {
	data, dst := t.TempDir(), filepath.Join(t.TempDir(), RecordsFolder)
	write(t, filepath.Join(data, "people.json"), "first")
	if _, err := CopyRecords(data, dst); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(data, "people.json"), "second")
	putInPlace = func(string, string) error { return errors.New("no space left on device") }
	t.Cleanup(func() { putInPlace = os.Rename })
	if _, err := CopyRecords(data, dst); err == nil {
		t.Error("a copy that did not go in is no error")
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "people.json")); string(got) != "first" {
		t.Fatalf("the last copy: %q", got)
	}
	if err := os.Rename(dst, dst+".old"); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyRecords(data, dst); err == nil {
		t.Error("a copy that did not go in is no error")
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "people.json")); string(got) != "first" {
		t.Errorf("the copy set aside was not put back: %q", got)
	}
	putInPlace = os.Rename
	if _, err := CopyRecords(data, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "people.json")); string(got) != "second" {
		t.Errorf("the new copy: %q", got)
	}
	if _, err := os.Stat(dst + ".old"); !os.IsNotExist(err) {
		t.Errorf("the copy set aside stayed: %v", err)
	}
}
