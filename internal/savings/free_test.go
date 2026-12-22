package savings

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// freeRoot is a homelab folder with the real list and a pretend Applications folder holding apps.
func freeRoot(t *testing.T, apps ...string) string {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	doc, err := os.ReadFile(filepath.Join(repoRoot(), "docs", "Free Software.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "Free Software.md"), doc, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, a := range apps {
		if err := os.Mkdir(filepath.Join(bin, a), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	was := appDirs
	appDirs = func() []string { return []string{bin, filepath.Join(bin, "none")} }
	t.Cleanup(func() { appDirs = was })
	return root
}

func usedNow(t *testing.T, root string) map[string]bool {
	t.Helper()
	list, err := LoadFree(root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, f := range list {
		if f.Used {
			out[f.Replaces] = true
		}
	}
	return out
}

func TestFreeListIsWhole(t *testing.T) {
	list, err := LoadFree(freeRoot(t))
	if err != nil || len(list) != 21 {
		t.Fatalf("%d programs, %v", len(list), err)
	}
	seen := map[string]bool{}
	for _, f := range list {
		if f.Used || seen[f.Replaces] || f.Group == "" || f.Annual <= 0 || f.Monthly <= 0 || len(f.Apps) == 0 {
			t.Errorf("%+v", f)
		}
		// A year is never dearer than twelve single months.
		if f.Annual > 12*f.Monthly+0.12 {
			t.Errorf("%s: $%.2f a year at $%.2f a month", f.Replaces, f.Annual, f.Monthly)
		}
		seen[f.Replaces] = true
	}
	// A service docs/Savings.md already counts is not counted here again.
	rows, err := Load(repoRoot())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if seen[r.Replaces] {
			t.Errorf("%s is in both lists", r.Replaces)
		}
	}
	if got := FreeAnnual(freeRoot(t)); got != 0 {
		t.Errorf("nothing installed saves %.2f", got)
	}
}

func TestFreeFindsWhatIsInstalled(t *testing.T) {
	root := freeRoot(t, "FreeCAD.app", "MuseScore 4.app", "Ardour8.app", "GIMP-2.10.app", "OBS.app", "ONLYOFFICE.app", "Blender Launcher.app", "Buzzkill.app", "UTM.txt")
	used := usedNow(t, root)
	for _, want := range []string{"SOLIDWORKS for Makers", "Sibelius Artist", "Pro Tools Artist", "Photoshop and Lightroom", "Camtasia", "Microsoft 365 (Word, Excel, PowerPoint)"} {
		if !used[want] {
			t.Errorf("%s: its free program is installed", want)
		}
	}
	// A name that only starts alike, or isn't a program, is not it.
	for _, not := range []string{"Maya Indie", "Otter.ai Pro", "Parallels Desktop"} {
		if used[not] {
			t.Errorf("%s ticked by another program", not)
		}
	}
	if want := 48 + 99 + 99 + 239.88 + 179.88 + 99.99; math.Abs(FreeAnnual(root)-want) > 0.005 {
		t.Errorf("saved %.2f, want %.2f", FreeAnnual(root), want)
	}
}

func TestFreeTicksWinAndAreKept(t *testing.T) {
	root := freeRoot(t, "FreeCAD.app")
	if err := SetFree(root, "SOLIDWORKS for Makers", false); err != nil {
		t.Fatal(err)
	}
	if err := SetFree(root, "Figma Professional", true); err != nil {
		t.Fatal(err)
	}
	if used := usedNow(t, root); used["SOLIDWORKS for Makers"] || !used["Figma Professional"] || len(used) != 1 {
		t.Errorf("used: %v", used)
	}
	if err := SetFree(root, "Something else", true); err == nil {
		t.Error("a program that isn't in the list was kept")
	}
	// A spoiled file is as none, and the next tick mends it.
	for _, bad := range []string{"null", "{not json"} {
		if err := os.WriteFile(FreePath(root), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if used := usedNow(t, root); !used["SOLIDWORKS for Makers"] {
			t.Errorf("after %q: %v", bad, used)
		}
		if err := SetFree(root, "SOLIDWORKS for Makers", false); err != nil || len(usedNow(t, root)) != 0 {
			t.Errorf("after %q: %v", bad, err)
		}
	}
}

func TestAdobeNeverCountsMoreThanTheWholeSuite(t *testing.T) {
	root := freeRoot(t, "Inkscape.app", "Scribus.app")
	if got := FreeAnnual(root); math.Abs(got-551.76) > 0.005 {
		t.Errorf("two programs: %.2f", got)
	}
	for _, p := range []string{"Photoshop and Lightroom", "Premiere Pro", "Audition"} {
		if err := SetFree(root, p, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := FreeAnnual(root); math.Abs(got-AdobeAll) > 0.005 {
		t.Errorf("all five: %.2f, want %.2f", got, AdobeAll)
	}
}

func TestFreeWithoutTheList(t *testing.T) {
	root := t.TempDir()
	if _, err := LoadFree(root); err == nil {
		t.Error("no list, no error")
	}
	if SetFree(root, "Figma Professional", true) == nil {
		t.Error("ticked without a list")
	}
	if FreeAnnual(root) != 0 {
		t.Error("a saving without a list")
	}
}
