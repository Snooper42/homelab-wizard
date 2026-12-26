package selfupdate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// What the look found is read by other programs while it is written: whole or
// not at all, with nothing left beside it.
func TestFound(t *testing.T) {
	config := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, config)
	}
	if f := LoadFound(); f.Ready || f.Version != "" {
		t.Fatalf("before any look: %+v", f)
	}
	for _, v := range []string{"0.73.0", "0.74.0"} { // the second replaces the first
		if err := SaveFound(Found{Ready: true, Version: v, Step: "app", Percent: 70, StepAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if f := LoadFound(); f.Version != "0.74.0" || f.Step != "app" || f.Percent != 70 {
		t.Fatalf("kept: %+v", f)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(FoundPath()), "*.tmp")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}

	// The app was closed halfway: nothing is under way any more, and the update still waits.
	if err := SaveFound(Found{Ready: true, Version: "0.74.0", Step: "app", Percent: 70, StepAt: time.Now().Add(-stepFor - time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if f := LoadFound(); f.Step != "" || f.Percent != 0 || !f.Ready {
		t.Errorf("a step nobody goes on with: %+v", f)
	}

	// It can't be put in place: said, and its own copy goes.
	if err := os.Remove(FoundPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(FoundPath(), "in the way"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SaveFound(Found{Ready: true}); err == nil {
		t.Error("saved over a folder")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(FoundPath()), "*.tmp")); len(left) > 0 {
		t.Errorf("left behind after a failure: %v", left)
	}
}
