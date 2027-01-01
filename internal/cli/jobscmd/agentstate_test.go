package jobscmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// The agent's note of when it last backed up and updated is replaced whole:
// a reader at that moment (another agent, one just starting after sleep)
// reads the old note or the new one, never half of one, which would read
// as no backup yet and start one at once.
func TestAgentStateIsReplacedWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.json")
	at := time.Date(2026, 11, 6, 2, 0, 0, 0, time.UTC)
	if err := saveAgentState(path, agentState{LastBackup: at, LastUpdate: at}); err != nil {
		t.Fatal(err)
	}
	var stop atomic.Bool
	var half atomic.Value
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			// As loadAgentState reads it, keeping what went wrong to say it.
			data, err := lockedfile.Read(path)
			var s agentState
			uerr := json.Unmarshal(data, &s)
			if err != nil || uerr != nil || s.LastBackup.IsZero() {
				var errno syscall.Errno
				code := ""
				if errors.As(err, &errno) {
					code = fmt.Sprintf(" (errno %d)", uintptr(errno))
				}
				half.Store(fmt.Sprintf("%d bytes, read error %v%s, unmarshal error %v", len(data), err, code, uerr))
				return
			}
		}
	}()
	for i := range 300 {
		if err := saveAgentState(path, agentState{LastBackup: at.Add(time.Duration(i) * time.Minute), LastUpdate: at}); err != nil {
			t.Fatal(err)
		}
	}
	stop.Store(true)
	wg.Wait()
	if v := half.Load(); v != nil {
		t.Errorf("a reader found no note (%s): it reads as no backup yet", v)
	}
}

// Two processes rotating one job's log at once (two agents for a moment,
// as one hands over to the next) each finish, and only the first of them
// splits it: a second cut would write the older half over with half of the
// newer one, and lose it.
func TestJobLogSplitsAtOnceAllFinish(t *testing.T) {
	dir := t.TempDir()
	path, older := filepath.Join(dir, "watchdog.log"), filepath.Join(dir, "watchdog.1.log")
	var all strings.Builder
	for i := range 4000 {
		fmt.Fprintf(&all, "watchdog: %d checks passed\n", i)
	}
	if err := os.WriteFile(path, []byte(all.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- cli.SplitLog(path, older, int64(all.Len()))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	first, err := os.ReadFile(older)
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(first)+string(second) != all.String() {
		t.Errorf("of %d bytes, %d and %d are left", all.Len(), len(first), len(second))
	}
}
