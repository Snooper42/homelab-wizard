//go:build !windows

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

// scripts/mac-walk.py is for a Mac or Linux, and says so on Windows.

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
