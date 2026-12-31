package stopped

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A person's own stop is theirs again once the data is whole; a job's isn't, and a half put back app is never due.
func TestHoldHalfGivesBackAPersonsStop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stopped.json")
	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	mine := Stop{Since: now.Add(-time.Hour), Until: now.Add(time.Hour)}
	if err := (Record{"immich": mine, "ntfy": Job(now)}).Save(path); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"immich", "ntfy", "immich"} { // twice: the first stop is still the one kept
		if err := HoldHalf(path, now, id); err != nil {
			t.Fatal(err)
		}
	}
	r := Load(path)
	if len(r.Due(now.AddDate(1, 0, 0))) != 0 || r["immich"].Why != HalfPutBack || r["ntfy"].Why != HalfPutBack || r["ntfy"].Was != nil {
		t.Errorf("held: %+v", r)
	}
	if err := JobDone(path); err != nil || len(Load(path)) != 2 {
		t.Errorf("a job's end cleared it: %v, %v", Load(path), err)
	}
	for _, id := range r.IDs() {
		if err := HalfDone(path, id); err != nil {
			t.Fatal(err)
		}
	}
	if r = Load(path); len(r) != 1 || !r["immich"].Since.Equal(mine.Since) || !r["immich"].Until.Equal(mine.Until) || r["immich"].Why != "" {
		t.Errorf("after: %+v", r)
	}
}

// An app is cut short while any copy of it is marked and hasn't been overtaken: one it was started after counts no
// more, another beside it still does, and neither says anything of another app.
func TestCutShort(t *testing.T) {
	root := t.TempDir()
	note := func(app, when, name string) {
		t.Helper()
		dir := filepath.Join(root, "recovery-staging", RolledBackFolder, app, when)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := func(app string, cut bool, when string) {
		t.Helper()
		if got := CutShort(root, app); got != cut {
			t.Errorf("%s, %s: cut short %v, want %v", app, when, got, cut)
		}
	}
	want("immich", false, "never rolled back")
	note("immich", "20260101-000000", "copy.json")
	want("immich", false, "a rollback that ended")
	note("immich", "20260102-000000", UnfinishedFile)
	want("immich", true, "cut short")
	want("immich-db", false, "another app")
	note("immich", "20260102-000000", RanFile)
	want("immich", false, "started since")
	note("immich", "20260103-000000", UnfinishedFile)
	want("immich", true, "cut short again")
	if err := (&CutShortError{App: "immich"}).Error(); !strings.Contains(err, "homelab rollback immich --undo") {
		t.Errorf("doesn't say what to do: %s", err)
	}
}

// The end of a hold that isn't there leaves the record alone: a person's stop, or none.
func TestHalfDoneWithoutAHold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stopped.json")
	if err := HalfDone(path, "ntfy"); err != nil {
		t.Fatal(err)
	}
	mine := Stop{Since: time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)}
	if err := (Record{"ntfy": mine}).Save(path); err != nil {
		t.Fatal(err)
	}
	if err := HalfDone(path, "ntfy"); err != nil || !Load(path)["ntfy"].Since.Equal(mine.Since) {
		t.Errorf("their stop is gone: %v, %v", Load(path), err)
	}
}
