package cli_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
)

// An agent started from an older plist keeps its PATH's order and gains the
// folders JobPath has since added (Docker Desktop's ~/.docker/bin, its
// credential helper's): nothing it found first changes, and none is twice.
func TestMergePath(t *testing.T) {
	sep := string(os.PathListSeparator)
	have := strings.Join([]string{"/Users/a/.orbstack/bin", "/opt/homebrew/bin", "/usr/bin"}, sep)
	more := strings.Join([]string{"/Users/a/.orbstack/bin", "/opt/homebrew/bin", "/Users/a/.docker/bin", "/usr/bin", ""}, sep)
	want := strings.Join([]string{"/Users/a/.orbstack/bin", "/opt/homebrew/bin", "/usr/bin", "/Users/a/.docker/bin"}, sep)
	if got := cli.MergePath(have, more); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := cli.MergePath("", "/usr/bin"); got != "/usr/bin" {
		t.Errorf("an empty PATH: %q", got)
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]float64{"512KiB": 512 << 10, "1.5GiB": 1.5 * (1 << 30), "300MB": 300e6, " 20MiB ": 20 << 20, "0B": 0, "junk": 0} {
		if got := cli.ParseSize(in); got != want {
			t.Errorf("parseSize(%q) = %v, want %v", in, got, want)
		}
	}
}

// Sizes read in the largest unit that keeps a whole number in front.
func TestSize(t *testing.T) {
	for in, want := range map[int64]string{0: "0 KB", 1536: "1 KB", 1 << 20: "1.0 MB", 300 << 20: "300.0 MB", 3 << 29: "1.5 GB"} {
		if got := cli.Size(in); got != want {
			t.Errorf("Size(%d) = %q, want %q", in, got, want)
		}
	}
}

// A time is said in minutes, then hours up to two days, then days; ahead
// as "in …", behind as "… ago".
func TestAgoAndUntil(t *testing.T) {
	now := time.Now()
	for d, want := range map[time.Duration]string{10 * time.Second: "just now", 5 * time.Minute: "5 min ago", 3 * time.Hour: "3 hours ago", 47 * time.Hour: "47 hours ago", 72 * time.Hour: "3 days ago"} {
		if got := cli.Ago(now.Add(-d)); got != want {
			t.Errorf("Ago(%v before) = %q, want %q", d, got, want)
		}
	}
	for d, want := range map[time.Duration]string{10 * time.Second: "now", 5*time.Minute + 30*time.Second: "in 5 min", 3*time.Hour + 30*time.Minute: "in 3 hours", 72*time.Hour + time.Hour: "in 3 days"} {
		if got := cli.Until(now.Add(d)); got != want {
			t.Errorf("Until(%v ahead) = %q, want %q", d, got, want)
		}
	}
}
