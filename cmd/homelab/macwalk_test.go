package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// walk runs scripts/mac-walk.py with what a person types, on answers kept in its own folder.
func walk(t *testing.T, kept, typed string, args ...string) string {
	t.Helper()
	cmd := exec.Command("python3", append([]string{filepath.Join("..", "..", "scripts", "mac-walk.py"), "--kept", kept}, args...)...)
	cmd.Stdin = strings.NewReader(typed)
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1", "PYTHONIOENCODING=utf-8", "PATH="+onlyPython(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mac-walk %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// onlyPython is a PATH with Python alone: nothing here may open an app or touch the clipboard.
func onlyPython(t *testing.T) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(py)
}

// The master script asks a page at a time, keeps what was answered, carries on where it stopped, and prints it all once.
func TestMacWalkAsksAPageAtATimeAndCarriesOn(t *testing.T) {
	kept := filepath.Join(t.TempDir(), "walk.json")
	first := walk(t, kept, "nonsense\n2 s3\nstill grey\na\nq\n", "--no-look")
	for _, want := range []string{"Type a, s, q, or numbers", "2: what did it show?", "PAGE ", "right 1 4", "wrong 2", "skip 3", "2: still grey"} {
		if !strings.Contains(first, want) {
			t.Errorf("first run lacks %q:\n%s", want, first)
		}
	}
	pages := regexp.MustCompile(`Homelab walk: (\d+) pages`)
	before, again := pages.FindStringSubmatch(first), walk(t, kept, "q\n", "--no-look")
	after := pages.FindStringSubmatch(again)
	// The page answered whole is not asked again; the one with a step left out is.
	if before == nil || after == nil || before[1] == after[1] {
		t.Fatalf("pages before %v, after %v", before, after)
	}
	if paste := walk(t, kept, "", "--paste"); !strings.Contains(paste, "still grey") || strings.Count(paste, "PAGE ") != 2 {
		t.Errorf("--paste: %s", paste)
	}
	var file struct{ Pages map[string]any }
	if b, err := os.ReadFile(kept); err != nil || json.Unmarshal(b, &file) != nil || len(file.Pages) != 2 {
		t.Errorf("kept %d pages, %v", len(file.Pages), err)
	}
}

// Each item that waits for a real Mac is on a page, or answered by a command, or seen with another.
func TestMacWalkLeavesNoItemOut(t *testing.T) {
	read := func(parts ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	testing, checks, script := read("docs", "Testing.md"), read("internal", "maccheck", "checks.go"), read("scripts", "mac-walk.py")
	_, sittings, found := strings.Cut(testing, "## Short sittings")
	if !found {
		t.Fatal("docs/Testing.md has no short sittings")
	}
	sittings, _, _ = strings.Cut(sittings, "\n## ")
	open := 0
	for _, row := range regexp.MustCompile(`(?m)^\| ISSUE-(\d{4}) \|.*READY FOR MAC VERIFICATION.*$`).FindAllStringSubmatch(read("docs", "Known Issues.md"), -1) {
		open++
		if strings.Contains(row[0], "seen with") || strings.Contains(row[0], "not needed") {
			continue
		}
		if !strings.Contains(sittings, row[1]) && !strings.Contains(checks, `{"`+row[1]+`"`) && !strings.Contains(script, row[1]) {
			t.Errorf("ISSUE-%s waits for a real Mac, and nothing asks about it: give it a step in docs/Testing.md's short sittings", row[1])
		}
	}
	if open == 0 {
		t.Error("no item found in docs/Known Issues.md")
	}
}
