package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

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
