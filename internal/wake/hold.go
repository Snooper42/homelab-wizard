// Package wake opens an app that sleeps (internal/asleep) by its own address: a bookmark, or an app on a phone, not only
// Homelab Wizard's own page (the owner, Dec 28: "ad hoc me turning on an app that I need to use"). While an app sleeps
// its port on this computer is free, so the agent answers there itself (Server); the first real visit starts the app.
//
// The port must be free again as Docker starts the app. Everything that starts one goes through docker.Client.Compose,
// which holds the ports off first (Hold), in whichever process it runs.
package wake

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/proc"
)

const (
	// look is how often the server reads what sleeps, and who holds the ports off.
	look = 250 * time.Millisecond
	// letGo is how long a start waits for the ports, at most: then Docker says what is wrong with one still taken.
	letGo = 5 * time.Second
	// holdMost ends the hold of a process that never let it go.
	holdMost = time.Hour
)

// kept is data/wake.json: who answers for what sleeps, and where.
type kept struct {
	PID   int      `json:"pid"`
	Addrs []string `json:"addrs"`
}

func keptPath(root string) string { return filepath.Join(root, "data", "wake.json") }
func holdDir(root string) string  { return filepath.Join(root, "data", "wake-hold") }

func load(root string) kept {
	var k kept
	if b, err := lockedfile.Read(keptPath(root)); err == nil {
		_ = json.Unmarshal(b, &k)
	}
	return k
}

// save writes the record whole. With nothing answered for it is emptied, not removed: Windows won't remove a file that
// a start is reading at that moment, and the start then waited for ports let go long before.
func (k kept) save(root string) error {
	if len(k.Addrs) == 0 {
		if _, err := os.Stat(keptPath(root)); os.IsNotExist(err) {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(keptPath(root)), 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(k)
	return lockedfile.Write(keptPath(root), append(b, '\n'), 0o644)
}

var holds atomic.Int64

// Hold has the agent let go of every port it answers on, until done is called, and waits until it has. Where nothing
// is answered for (most homelabs, most of the time) it does nothing.
func Hold(root string) (done func()) {
	k := load(root)
	if len(k.Addrs) == 0 || !proc.Alive(k.PID) {
		return func() {}
	}
	if err := os.MkdirAll(holdDir(root), 0o755); err != nil {
		return func() {}
	}
	file := filepath.Join(holdDir(root), fmt.Sprintf("%d-%d", os.Getpid(), holds.Add(1)))
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		return func() {}
	}
	for end := time.Now().Add(letGo); time.Now().Before(end) && len(load(root).Addrs) > 0; {
		time.Sleep(look / 5)
	}
	return func() { _ = os.Remove(file) }
}

// held is whether a start holds the ports off now. What a process that ended left behind is cleared.
func held(root string, now time.Time) bool {
	entries, err := os.ReadDir(holdDir(root))
	if err != nil {
		return false
	}
	on := false
	for _, e := range entries {
		pid, _ := strconv.Atoi(strings.SplitN(e.Name(), "-", 2)[0])
		if fi, err := e.Info(); err != nil || !proc.Alive(pid) || now.Sub(fi.ModTime()) > holdMost {
			_ = os.Remove(filepath.Join(holdDir(root), e.Name()))
			continue
		}
		on = true
	}
	return on
}
