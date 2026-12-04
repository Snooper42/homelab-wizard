package stacks

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var apps = map[string]bool{"nextcloud": true, "immich-server": true, "vaultwarden": true, "syncthing": true}

var names = Names{
	Taken: func(id string) bool { return apps[id] || id == "arr" },
	App:   func(id string) bool { return apps[id] },
}

func TestSaveLoadEditRemove(t *testing.T) {
	root := t.TempDir()
	s, err := Save(root, Stack{Name: " Cloud ", Description: "Files, photos and passwords", Apps: []string{"nextcloud", "immich-server"}}, "", names)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "cloud" || s.Name != "Cloud" {
		t.Fatalf("saved %+v", s)
	}
	if _, err := Save(root, Stack{Name: "Home", Apps: []string{"vaultwarden"}}, "", names); err != nil {
		t.Fatal(err)
	}
	// Edited, renamed: its new ID, in its place in the list.
	if _, err := Save(root, Stack{Name: "My cloud", Apps: []string{"nextcloud", "syncthing"}}, "cloud", names); err != nil {
		t.Fatal(err)
	}
	all, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != "my-cloud" || all[0].Apps[1] != "syncthing" || all[0].Description != "" || all[1].ID != "home" {
		t.Fatalf("loaded %+v", all)
	}
	data, _ := os.ReadFile(filepath.Join(root, File))
	if !strings.HasPrefix(string(data), "# Your own stacks") || strings.Contains(string(data), "\n  cloud:") || !strings.Contains(string(data), "\n  my-cloud:\n    name: My cloud\n") {
		t.Fatalf("file:\n%s", data)
	}
	if err := Remove(root, "my-cloud"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(root, "my-cloud"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed twice: %v", err)
	}
	if err := Remove(root, "home"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, File)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the last stack removed, the file stays: %v", err)
	}
	if all, err := Load(root); err != nil || len(all) != 0 {
		t.Fatalf("none left: %+v %v", all, err)
	}
}

func TestSaveRefuses(t *testing.T) {
	root := t.TempDir()
	if _, err := Save(root, Stack{Name: "Cloud", Apps: []string{"nextcloud"}}, "", names); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		s    Stack
		was  string
		want string
	}{
		{Stack{Name: "  ", Apps: []string{"nextcloud"}}, "", "give the stack a name"},
		{Stack{Name: "!!", Apps: []string{"nextcloud"}}, "", "needs a letter"},
		{Stack{Name: "Vaultwarden", Apps: []string{"nextcloud"}}, "", "already an app or a set"},
		{Stack{Name: "Arr", Apps: []string{"nextcloud"}}, "", "already an app or a set"},
		{Stack{Name: "Cloud", Apps: []string{"nextcloud"}}, "", "already have a stack named Cloud"},
		{Stack{Name: "Empty"}, "", "tick an app"},
		{Stack{Name: "Twice", Apps: []string{"nextcloud", "nextcloud"}}, "", "ticked twice"},
		{Stack{Name: "Ghost", Apps: []string{"nope"}}, "", "nope is not an app"},
		{Stack{Name: "Other", Apps: []string{"nextcloud"}}, "gone", "not one of your stacks"},
	} {
		if _, err := Save(root, c.s, c.was, names); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want %q", c.s, err, c.want)
		}
	}
	if all, _ := Load(root); len(all) != 1 {
		t.Fatalf("a refused save was written: %+v", all)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"My Cloud!": "my-cloud", "  Media & TV ": "media-tv", "4K films": "stack-4k-films", "!!": ""} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestABrokenFileIsSaidNotOverwritten(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, File)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte("stacks: [oops\n"), 0o644)
	if _, err := Load(root); err == nil {
		t.Fatal("read a broken file")
	}
	if _, err := Save(root, Stack{Name: "Cloud", Apps: []string{"nextcloud"}}, "", names); err == nil {
		t.Fatal("saved over a broken file")
	}
	if data, _ := os.ReadFile(path); string(data) != "stacks: [oops\n" {
		t.Fatalf("the broken file was changed: %s", data)
	}
}

// Two saves at once (the app and the web page) both land.
func TestSavesAtOnceKeepBoth(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	for _, n := range []string{"One", "Two", "Three", "Four"} {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			if _, err := Save(root, Stack{Name: n, Apps: []string{"nextcloud"}}, "", names); err != nil {
				t.Error(err)
			}
		}(n)
	}
	wg.Wait()
	if all, _ := Load(root); len(all) != 4 {
		t.Fatalf("kept %d of 4", len(all))
	}
}
