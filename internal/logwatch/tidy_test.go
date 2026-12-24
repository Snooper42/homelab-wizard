package logwatch

import (
	"fmt"
	"strings"
	"testing"
)

// Decypharr's log as the owner pasted it (Dec 24, 2026): colors as [36m, and one line every ten seconds.
func TestTidySaysARepeatedLineOnce(t *testing.T) {
	var b strings.Builder
	b.WriteString("2026-12-24T04:20:00.5Z \x1b[90m2026-12-23 23:20:00\x1b[0m \x1b[32m| INFO  |\x1b[0m [arr] Grabbed a season\n")
	for i := range 40 {
		fmt.Fprintf(&b, "2026-12-24T04:2%d:%02d.1Z \x1b[90m2026-12-23 23:2%d:%02d\x1b[0m \x1b[31m| ERROR |\x1b[0m [arr] Failed \x1b[36marr=\x1b[0mmusic\r\n", 1+i/6, i%6*10, 1+i/6, i%6*10)
	}
	b.WriteString("[1:46:00 AM] done\n\n\n[1:47:00 AM] done in 5 s\n[1:48:00 AM] done in 6 s\n")
	want := strings.Join([]string{
		"2026-12-24T04:20:00.5Z 2026-12-23 23:20:00 | INFO  | [arr] Grabbed a season",
		"2026-12-24T04:27:30.1Z 2026-12-23 23:27:30 | ERROR | [arr] Failed arr=music (40 times)",
		"[1:46:00 AM] done", "", "", "[1:47:00 AM] done in 5 s", "[1:48:00 AM] done in 6 s",
	}, "\n")
	if got := Tidy(b.String()); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTidyKeepsWhatIsNotRepeated(t *testing.T) {
	for _, log := range []string{"", "one", "one\ntwo\none", "Two\nAMD\nTwo", "level=info\nlevel=warn", "12:30\n12:31"} {
		if got := Tidy(log); got != log {
			t.Errorf("%q became %q", log, got)
		}
	}
	if got := Tidy("time=\"2026-12-24T01:02:03Z\" level=error msg=no\ntime=\"2026-12-24T01:03:03-05:00\" level=error msg=no"); !strings.HasSuffix(got, "msg=no (2 times)") || strings.Contains(got, "01:02") {
		t.Errorf("got %q", got)
	}
}
