package tray

import (
	"errors"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// Quit on a Mac only stops the item: its library returns without saying so. What runs beside the item is told once
// either way, or the agent would end with its parts still running.
func TestAnItemThatGoesSaysSoOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	was := run
	t.Cleanup(func() { run = was })
	for name, item := range map[string]func(ready, exit func()){
		"it returns without a word (Quit on a Mac)": func(_, _ func()) {},
		"it says so itself (Linux and Windows)":     func(_, exit func()) { exit() },
	} {
		run = item
		ended := 0
		if !show(func(string) {}, 0, func() { ended++ }) {
			t.Errorf("%s: read as another item running", name)
		}
		if ended != 1 {
			t.Errorf("%s: told %d times", name, ended)
		}
	}
}

// An item asked to quit takes a moment to go. One that stays is said, so the agent goes on without its own.
func TestAnItemAlreadyThereIsWaitedFor(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	was := run
	t.Cleanup(func() { run = was })
	shown := false
	run = func(_, _ func()) { shown = true }

	l, err := core.ListenTray()
	if err != nil {
		t.Skipf("no socket here: %v", err)
	}
	if show(func(string) {}, 300*time.Millisecond, func() { t.Error("an item that never came up went") }) || shown {
		t.Fatal("shown beside another")
	}
	if _, err := core.ListenTray(); !errors.Is(err, core.ErrTrayRunning) {
		t.Fatalf("the other item's socket was taken: %v", err)
	}
	time.AfterFunc(300*time.Millisecond, func() { l.Close() })
	if !show(func(string) {}, 10*time.Second, func() {}) || !shown {
		t.Fatal("not shown once the other was gone")
	}
}
