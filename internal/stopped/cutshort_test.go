package stopped

import (
	"path/filepath"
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
