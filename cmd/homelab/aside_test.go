package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
)

// What a rollback set aside is deleted by its name, one at a time, only once applied; never one a rollback that was cut
// short still needs; and never from a phone. A --delete that names nothing never rolls back.
func TestWhatARollbackSetAsideIsDeletedOnlyWhenAsked(t *testing.T) {
	root, calls := toRollBack(t)
	dir := filepath.Join(root, "recovery-staging", backup.RolledBackFolder, "ntfy")
	first, second := filepath.Join(dir, "20261229-053100"), filepath.Join(dir, "20261230-053100")
	for _, d := range []string{first, second} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := (backup.UpdateCopy{App: "ntfy", When: time.Now(), Dir: d}).Save(); err != nil {
			t.Fatal(err)
		}
	}
	there := func() (n int) {
		for _, d := range []string{first, second} {
			if _, err := os.Stat(d); err == nil {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"ntfy", "--delete", "", "--apply"}, "is not set aside"},
		{[]string{"ntfy", "--delete", "..", "--apply"}, "is not set aside"},
		{[]string{"ntfy", "--delete", "20261229", "--apply"}, "20261229-053100"},
		{[]string{"..", "--delete", "ntfy", "--apply"}, "nothing of"},
		{[]string{"memos", "--delete", "20261229-053100", "--apply"}, "nothing of"},
		{[]string{"ntfy", "--delete", "20261229-053100", "--undo", "--apply"}, "usage"},
	} {
		if out, code := homelabCmd(t, root, "", append([]string{"rollback"}, c.args...)...); code == 0 || !strings.Contains(out, c.says) || there() != 2 {
			t.Errorf("%q: exit %d, %d left, want %q:\n%s", c.args, code, there(), c.says, out)
		}
	}
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--delete", "20261229-053100"); code != 0 || there() != 2 || !strings.Contains(out, "not touched") {
		t.Fatalf("a preview (exit %d, %d left):\n%s", code, there(), out)
	}

	// In a terminal it asks, and only a yes that is typed deletes.
	for _, typed := range []string{"\n", "n\n", ""} {
		if out, code := homelabTTY(t, root, typed, "rollback", "ntfy", "--delete", "20261229-053100"); there() != 2 || !strings.Contains(out, "can't be brought back") {
			t.Fatalf("answered %q (exit %d, %d left):\n%s", typed, code, there(), out)
		}
	}

	half := backup.UpdateCopy{App: "ntfy", When: time.Now(), Dir: second}
	if err := half.Begin(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"20261229-053100", "20261230-053100"} {
		if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--delete", id, "--apply"); code == 0 || there() != 2 || !strings.Contains(out, "homelab rollback ntfy --undo") {
			t.Fatalf("%s, while its rollback is cut short (exit %d, %d left):\n%s", id, code, there(), out)
		}
	}
	if err := half.Finish(); err != nil {
		t.Fatal(err)
	}

	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--delete", "20261229-053100", "--apply"); code != 0 || there() != 1 {
		t.Fatalf("exit %d, %d left:\n%s", code, there(), out)
	}
	if _, err := os.Stat(second); err != nil {
		t.Error("the other copy went too")
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "image tag") || strings.Contains(log, " stop ntfy") {
		t.Errorf("the app was touched:\n%s", log)
	}
	if out, code := homelabTTY(t, root, "y\n", "rollback", "ntfy", "--delete", "20261230-053100"); code != 0 || there() != 0 {
		t.Errorf("answered yes (exit %d, %d left):\n%s", code, there(), out)
	}
	if !companion.IsHostOnly("DeleteAside") || slices.Contains(companion.OnTheMirror, "DeleteAside") {
		t.Error("another device may delete it")
	}
}
