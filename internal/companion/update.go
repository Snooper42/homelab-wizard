package companion

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// UpdateAsked is a device on the web page asking the desktop app to put the
// update it found in place: which device, and when. It names no version and
// no address: the app installs only what it found itself, from its own
// releases, checked as ever (internal/selfupdate).
type UpdateAsked struct {
	From string    `json:"from,omitempty"`
	At   time.Time `json:"at"`
}

// updateAskFor is how long an ask waits for the app, so one left while the
// app was closed never updates it out of the blue later.
const updateAskFor = 30 * time.Second

// updateAskedPath is where homelab serve leaves it for the app, another process.
func updateAskedPath(root string) string {
	return filepath.Join(root, "data", "phone-update.json")
}

// ErrAppClosed is AskUpdate's answer when no app took it.
var ErrAppClosed = errors.New("Homelab Wizard isn't open on the computer: open it there, then try again") //nolint:staticcheck // shown as it is

// AskUpdate asks the desktop app to update itself, and waits for it to take
// the ask: ErrAppClosed when it doesn't within wait, and nothing is left behind.
func AskUpdate(ctx context.Context, root, from string, wait time.Duration) error {
	data, err := json.Marshal(UpdateAsked{From: shownTitle(from), At: time.Now().UTC()})
	if err != nil {
		return err
	}
	path := updateAskedPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	until := time.After(wait)
	for {
		select {
		case <-ctx.Done():
			_ = os.Remove(path)
			return ctx.Err()
		case <-until:
			if os.Remove(path) != nil {
				return nil // taken as the time ran out
			}
			return ErrAppClosed
		case <-time.After(200 * time.Millisecond):
			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				return nil
			}
		}
	}
}

// TakeUpdateAsk takes the ask, once; none, or one too old, is false.
func TakeUpdateAsk(root string, now time.Time) (UpdateAsked, bool) {
	path := updateAskedPath(root)
	data, err := os.ReadFile(path) // #nosec G304 -- the homelab's own file
	if err != nil {
		return UpdateAsked{}, false
	}
	_ = os.Remove(path)
	var a UpdateAsked
	if json.Unmarshal(data, &a) != nil || now.Sub(a.At) > updateAskFor || a.At.After(now.Add(time.Minute)) {
		return UpdateAsked{}, false
	}
	a.From = shownTitle(a.From)
	return a, true
}

// FollowUpdateAsk calls update for each ask, looking every `every` until ctx ends.
func FollowUpdateAsk(ctx context.Context, root string, every time.Duration, update func(UpdateAsked)) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if a, ok := TakeUpdateAsk(root, time.Now()); ok {
			update(a)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
