package carecmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A command shown to paste runs as it was meant: the shell reads back the
// same arguments, whatever is in them.
func TestQuoteArgsReadBackTheSame(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh here")
	}
	args := []string{"plain", "--set", "a b", "it's", `say "hi"`, "$HOME", "a;b", "x&y", "`id`", "*", "", "~", "k=v,/a/b:c"}
	line := "printf '%s\\n'"
	for _, a := range quoteArgs(args) {
		line += " " + a
	}
	out, err := exec.Command(sh, "-c", line).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := ""
	for _, a := range args {
		want += a + "\n"
	}
	if string(out) != want {
		t.Errorf("the shell read:\n%swant:\n%s", out, want)
	}
	if got := quoteArgs([]string{"update", "--all", "k=v"}); got[0] != "update" || got[1] != "--all" || got[2] != "k=v" {
		t.Errorf("plain words quoted: %q", got)
	}
}

// One image, however it's written, is one key, so cleanup never takes an
// image an app still names; a digest is kept, being another image.
func TestRefKey(t *testing.T) {
	for ref, want := range map[string]string{
		"docker.io/library/postgres":      "postgres:latest",
		"postgres:latest":                 "postgres:latest",
		"index.docker.io/library/redis:7": "redis:7",
		"registry.example.test:5000/a":    "registry.example.test:5000/a:latest",
		"docker.io/a/b:v1@sha256:01":      "a/b@sha256:01",
	} {
		if got := refKey(ref); got != want {
			t.Errorf("refKey(%q) = %q, want %q", ref, got, want)
		}
	}
}

// Only an old log of a run known to have changed nothing goes; anything
// that warned, failed, is new, or isn't Library's stays.
func TestQuietLibraryLogsKeepsWhatMatters(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	put := func(name, text string, age time.Duration) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	const old = 90 * 24 * time.Hour
	stay := map[string]string{
		"music-status-20260901-010203.jsonl": `{"type":"fail","message":"no"}` + "\n",
		"music-nosuch-20260901-010203.jsonl": `{"type":"result"}` + "\n",
		"music-run-20260901-010203.jsonl":    `{"type":"result","moved":3}` + "\n",
		"notes.txt":                          "mine",
	}
	for name, text := range stay {
		put(name, text, old)
	}
	put("music-status-20261220-010203.jsonl", `{"type":"result"}`+"\n", time.Hour)
	if n, freed := quietLibraryLogs(dir, now); n != 0 || freed != 0 {
		t.Errorf("removed %d logs (%d bytes)", n, freed)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 5 {
		t.Errorf("left %d: %v", len(left), err)
	}
	put("music-verify-20260901-010203.jsonl", `{"type":"result"}`+"\n", old)
	if n, freed := quietLibraryLogs(dir, now); n != 1 || freed == 0 {
		t.Errorf("an old look that found nothing wrong: removed %d (%d bytes)", n, freed)
	}
	if _, err := os.Stat(filepath.Join(dir, "music-verify-20260901-010203.jsonl")); !os.IsNotExist(err) {
		t.Errorf("it is still there: %v", err)
	}
	if n, _ := quietLibraryLogs(filepath.Join(dir, "gone"), now); n != 0 {
		t.Error("no folder")
	}
}
