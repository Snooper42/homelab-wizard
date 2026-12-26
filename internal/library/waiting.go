// The media drive, asked before Library reads it: macOS holds the first read of a drive until
// someone clicks Allow on the Mac, and Library waited with it, a blank page on a phone away
// from home (the owner, Dec 25).

package library

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

var (
	// readDrive reads a little of a folder; it returns once the system lets it.
	readDrive = func(dir string) {
		if f, err := os.Open(dir); err == nil {
			_, _ = f.Readdirnames(1)
			_ = f.Close()
		}
	}
	touchFor = 3 * time.Second
	touches  = struct {
		sync.Mutex
		on map[string]chan struct{}
	}{on: map[string]chan struct{}{}}
)

// answers: dir can be read, within touchFor. One read waits at a time however often it is
// asked, and one that already waited that long is answered at once.
func answers(dir string) bool {
	touches.Lock()
	done, asked := touches.on[dir]
	if !asked {
		done = make(chan struct{})
		touches.on[dir] = done
		go func() {
			readDrive(dir)
			touches.Lock()
			delete(touches.on, dir)
			touches.Unlock()
			close(done)
		}()
	}
	touches.Unlock()
	wait := touchFor
	if asked {
		wait = touchFor / 10
	}
	select {
	case <-done:
		return true
	case <-time.After(wait):
		return false
	}
}

// waitingFor names the drive the libraries are on while the system doesn't let it be read
// yet; "" when it can be, or isn't plugged in.
func waitingFor(root string) string {
	if answers(root) {
		return ""
	}
	if d := diskspace.ExternalDrive(root); d != "" {
		return filepath.Base(d)
	}
	return filepath.Base(root)
}

// neverHere: the libraries are set to a drive that isn't plugged in and, as far as the homelab
// knows, never was: nothing on it was ever measured, and nothing ran on it. A drive that was
// here even once is only away.
func neverHere(root string, rec media.Record, sizes map[string]media.LibrarySize) bool {
	if diskspace.MissingDrive([]string{root}) == "" {
		return false
	}
	for _, s := range sizes {
		if s.Bytes > 0 {
			return false
		}
	}
	for _, kind := range media.Kinds {
		for _, r := range rec.Last[kind] {
			if r.OK {
				return false
			}
		}
	}
	return true
}
