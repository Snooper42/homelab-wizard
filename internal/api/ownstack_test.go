package api

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/stacks"
)

// catalogCopy copies the catalog's compose files into a temp homelab folder.
func catalogCopy(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	src := filepath.Join(filepath.Dir(file), "..", "..")
	root := t.TempDir()
	files, _ := filepath.Glob(filepath.Join(src, "stacks", "*", "compose.yaml"))
	parts, _ := filepath.Glob(filepath.Join(src, "compose", "*.yaml"))
	files = append(append(files, parts...), filepath.Join(src, "compose.yaml"))
	for _, f := range files {
		if filepath.Base(filepath.Dir(f)) == "custom" {
			continue // this checkout's own apps, if any
		}
		rel, _ := filepath.Rel(src, f)
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		if err := os.WriteFile(filepath.Join(root, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A stack you made is a preset beside Household and Media automation, and
// installs by the same kind of token, to the same apps (and what they need).
func TestOwnStackShowsAndInstallsLikeABuiltInOne(t *testing.T) {
	root := catalogCopy(t)
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stacks.Save(root, stacks.Stack{Name: "Cloud", Description: "Files and passwords", Apps: []string{"nextcloud", "vaultwarden"}}, "", StackNames(c)); err != nil {
		t.Fatal(err)
	}
	c, err = catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var own, built Preset
	for _, p := range CatalogOf(c).Presets {
		switch {
		case p.ID == "cloud":
			own = p
		case p.Own:
			t.Errorf("a built-in set is marked as yours: %+v", p)
		case strings.HasPrefix(p.Token, "@") && built.ID == "":
			built = p
		}
	}
	if !own.Own || own.Token != "@cloud" || own.Name != "Cloud" || own.Description != "Files and passwords" || !slices.Equal(own.Apps, []string{"nextcloud", "vaultwarden"}) {
		t.Fatalf("your stack's preset: %+v", own)
	}
	if built.ID == "" {
		t.Fatal("no built-in set to compare with")
	}
	sel, err := selector.Resolve(c, []string{own.Token}, nil)
	if err != nil {
		t.Fatal(err)
	}
	byApps, err := selector.Resolve(c, own.Apps, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sel.Has("nextcloud") || !sel.Has("vaultwarden") || !slices.Equal(sel.IDs(), byApps.IDs()) {
		t.Fatalf("@cloud installs %v; its apps by name %v", sel.IDs(), byApps.IDs())
	}
	if issues := c.Validate(nil); slices.ContainsFunc(issues, func(i catalog.Issue) bool { return strings.Contains(i.Message, "cloud") }) {
		t.Fatalf("your stack made validate complain: %v", issues)
	}
}

// An app your stack named that has gone (your own app, removed) leaves the
// stack, never breaks the catalog; a stack named as an app is left out, said.
func TestOwnStackOutlivesItsApps(t *testing.T) {
	root := catalogCopy(t)
	path := filepath.Join(root, stacks.File)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte("stacks:\n  notes:\n    name: Notes\n    apps: [my-wiki, vaultwarden]\n  nextcloud:\n    name: Nextcloud\n    apps: [vaultwarden]\n"), 0o644)
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Preset{}
	for _, p := range CatalogOf(c).Presets {
		got[p.ID] = p
	}
	if p := got["notes"]; !p.Own || !slices.Equal(p.Apps, []string{"vaultwarden"}) {
		t.Fatalf("notes: %+v", p)
	}
	if p, ok := got["nextcloud"]; ok {
		t.Fatalf("a stack named as an app was kept: %+v", p)
	}
	var said bool
	for _, i := range c.Validate(nil) {
		if strings.Contains(i.Message, "my-wiki") && i.Error {
			t.Fatalf("a gone app is an error: %v", i)
		}
		said = said || (!i.Error && strings.Contains(i.Message, "your stack Nextcloud is left out"))
	}
	if !said {
		t.Fatal("the left-out stack was not said")
	}
}

// A pasted compose file is read against this homelab: a service named as an
// app here gets the next name, what it asked beyond an own app is said, and
// nothing is added; a category that isn't one is refused.
func TestReadComposeAddsNothingAndSaysWhatItLeftOut(t *testing.T) {
	root := catalogCopy(t)
	text := "services:\n  vaultwarden:\n    image: vaultwarden/server:1.32\n    privileged: true\n    ports: [\"8080:80\"]\n"
	if _, err := ReadCompose(root, text, "nope"); err == nil {
		t.Fatal("an unknown category was taken")
	}
	if _, err := ReadCompose(root, "services: {}", "cloud"); err == nil {
		t.Fatal("a file with no services was taken")
	}
	p, err := ReadCompose(root, text, "cloud")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Apps) != 1 || p.Apps[0].ID != "vaultwarden-2" || p.Apps[0].Port != 80 || p.Apps[0].Category != "cloud" {
		t.Fatalf("apps %+v", p.Apps)
	}
	if !slices.Contains(p.Left, "Vaultwarden: privileged left out") || !slices.Contains(p.Left, "Vaultwarden: named vaultwarden-2 (vaultwarden is taken)") {
		t.Fatalf("left %v", p.Left)
	}
	if _, err := os.Stat(filepath.Join(root, "stacks", "custom", "compose.yaml")); err == nil {
		t.Fatal("reading added an app")
	}
	if _, err := RemoveStack(root, "nothing-here"); err == nil {
		t.Fatal("removed a stack that isn't there")
	}
}
