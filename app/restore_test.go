package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A move in stopped for a folder this computer doesn't have: the app names
// it, takes the one picked, and carries on without asking for the file.
func TestCarryOnMovingIn(t *testing.T) {
	a, w := testApp(t)
	was := w.pick
	defer func() { w.pick = was }()
	if left := a.MoveLeft(); left.From != "" || len(left.Missing) != 0 {
		t.Errorf("a move to carry on with: %+v", left)
	}
	if _, err := a.Move("on"); err == nil {
		t.Error("carried on with no move")
	}
	gone, here := filepath.Join(t.TempDir(), "old"), t.TempDir()
	file, err := os.OpenFile(filepath.Join(a.root, ".env"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString("\nKIWIX_ZIM_ROOT=" + gone + "\n")
	_ = file.Close()
	_ = os.MkdirAll(filepath.Join(a.root, "data"), 0o755)
	if err := os.WriteFile(filepath.Join(a.root, "data", "homelab-move.json"), []byte(`{"from":"the old Mac","made":"2026-10-01T00:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	waits := func() string {
		var keys []string
		for _, f := range a.MoveLeft().Missing {
			keys = append(keys, f.Key)
		}
		return strings.Join(keys, " ")
	}
	if left := a.MoveLeft(); left.From != "the old Mac" || !strings.Contains(waits(), "KIWIX_ZIM_ROOT") {
		t.Fatalf("left: %+v", left)
	}
	w.pick = ""
	if dir, err := a.MissingFolder("KIWIX_ZIM_ROOT"); err != nil || dir != "" || !strings.Contains(waits(), "KIWIX_ZIM_ROOT") {
		t.Errorf("cancelled: %q %v", dir, err)
	}
	w.pick = here
	if _, err := a.MissingFolder("TZ"); err == nil {
		t.Error("set a setting that is no missing folder")
	}
	if dir, err := a.MissingFolder("KIWIX_ZIM_ROOT"); err != nil || dir != here || strings.Contains(waits(), "KIWIX_ZIM_ROOT") {
		t.Errorf("picked: %q %v, still waits for %s", dir, err, waits())
	}
	if from, err := a.Move("on"); err != nil || from != "the old Mac" {
		t.Errorf("carry on: %q %v", from, err)
	}
	if log := w.lines("cli:log"); !strings.Contains(log, "ran move in --apply") {
		t.Errorf("the log:\n%s", log)
	}
	// Ended: what its file doesn't hold is named while its place here is empty.
	if left := a.MoveLeft(); len(left.NotBack) != 0 {
		t.Errorf("not back, before the end: %v", left.NotBack)
	}
	backups, media := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(backups, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backups, "photos", "duplicati-20261030T050000Z.dlist.zip.aes"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env, _ := os.ReadFile(filepath.Join(a.root, ".env"))
	env = append(env, "\nBACKUP_DESTINATION="+backups+"\nIMMICH_UPLOAD_LOCATION="+media+"\n"...)
	if err := os.WriteFile(filepath.Join(a.root, ".env"), env, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(a.root, "data", "homelab-move.json"), filepath.Join(a.root, "data", "homelab-move-done.json")); err != nil {
		t.Fatal(err)
	}
	if left := a.MoveLeft(); left.From != "" || strings.Join(left.NotBack, ",") != "Photos" {
		t.Errorf("after the end: %+v", left)
	}
	_ = os.WriteFile(filepath.Join(media, "a.jpg"), []byte("x"), 0o600)
	if left := a.MoveLeft(); len(left.NotBack) != 0 {
		t.Errorf("the photos are here: %v", left.NotBack)
	}
}
