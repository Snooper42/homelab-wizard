package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Everything set aside is listed with its day and size, newest first: one cut short before its record was written too. An
// app whose rollback was cut short needs its copies, until it has run since.
func TestAsides(t *testing.T) {
	root := t.TempDir()
	name := func(app string) string { return "the " + app }
	if got := Asides(root, name); got == nil || len(got) != 0 {
		t.Fatalf("with nothing set aside: %v, want an empty list", got)
	}
	put := func(app, id, file, data string) {
		t.Helper()
		dir := filepath.Join(root, "recovery-staging", RolledBackFolder, app, id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("memos", "20261230-053100", "a.tar", "12345")
	put("memos", "20261230-053100-2", "a.tar", "1")
	put("mealie", "20261231-053100", "a.tar", "123")
	rec := UpdateCopy{App: "mealie", When: time.Date(2026, 12, 31, 5, 30, 59, 0, time.Local), Dir: filepath.Join(root, "recovery-staging", RolledBackFolder, "mealie", "20261231-053100")}
	if err := rec.Save(); err != nil {
		t.Fatal(err)
	}
	if err := rec.Begin(); err != nil {
		t.Fatal(err)
	}
	got := Asides(root, name)
	if len(got) != 3 || got[0].App != "mealie" || got[1].ID != "20261230-053100-2" || got[2].ID != "20261230-053100" {
		t.Fatalf("listed %+v", got)
	}
	if a := got[0]; !a.When.Equal(rec.When) || a.Name != "the mealie" || !a.Needed {
		t.Errorf("the one cut short: %+v", a)
	}
	if a := got[2]; !a.When.Equal(time.Date(2026, 12, 30, 5, 31, 0, 0, time.Local)) || a.Size != 5 || a.Needed {
		t.Errorf("one with no record: %+v", a)
	}
	if err := rec.NoteRan(); err != nil {
		t.Fatal(err)
	}
	if got := Asides(root, name); got[0].Needed {
		t.Error("the app has run since, and its copy still can't be deleted")
	}
}
