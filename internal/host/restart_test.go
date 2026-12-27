package host

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// OrbStack is stopped, quit and opened again, in that order, and always opened once it was stopped.
func TestRestartRuntime(t *testing.T) {
	was := closing
	t.Cleanup(func() { closing = was })
	closing.pause = 0
	mac := For("darwin")
	for _, c := range []struct {
		name  string
		fails map[string]int // how many times each fails
		quits int            // how many looks until it is gone
		want  string         // what it ran
		err   string
	}{
		{"it goes at once", nil, 0, "orbctl stop, pkill, pgrep, open", ""},
		{"slow to go", nil, 2, "orbctl stop, pkill, pgrep, pgrep, pgrep, open", ""},
		{"macOS refuses to open it at first", map[string]int{"open": 2}, 0, "orbctl stop, pkill, pgrep, open, open, open", ""},
		{"it doesn't open", map[string]int{"open": 99}, 0, "orbctl stop, pkill, pgrep, open, open, open, open, open", "didn't open"},
		{"it doesn't stop: opened all the same", map[string]int{"orbctl": 1}, 0, "orbctl stop, pkill, pgrep, open", "didn't stop"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var ran []string
			ctx, cancel := context.WithCancel(context.Background())
			fails, quits := map[string]int{}, c.quits
			for k, n := range c.fails {
				fails[k] = n
			}
			closing.run = func(ctx context.Context, name string, args ...string) error {
				cancel() // whoever asked has gone
				if ctx.Err() != nil {
					t.Errorf("%s was given up on", name)
				}
				b := filepath.Base(name)
				if b == "orbctl" {
					ran = append(ran, b+" "+strings.Join(args, " "))
				} else {
					ran = append(ran, b)
				}
				if b == "pgrep" {
					if quits--; quits < 0 {
						return errors.New("none")
					}
					return nil
				}
				if b != "orbctl" && !slices.Contains(args, "OrbStack") {
					t.Errorf("%s %q isn't about OrbStack alone", b, args)
				}
				if fails[b] > 0 {
					fails[b]--
					return errors.New("no")
				}
				return nil
			}
			err := RestartRuntime(ctx, mac)
			if got := strings.Join(ran, ", "); got != c.want {
				t.Errorf("ran %s\nwant %s", got, c.want)
			}
			if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
				t.Errorf("said %v, want %q", err, c.err)
			}
		})
	}
	closing.run = func(context.Context, string, ...string) error { t.Error("ran something"); return nil }
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if RestartRuntime(gone, mac) == nil || RestartRuntime(context.Background(), For("linux")) == nil || RestartRuntime(context.Background(), For("windows")) == nil {
		t.Error("began when it may not")
	}
}
