package notify

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// notNow is Publish's error when ntfy itself couldn't take the alert
// (stopped, starting, or failing), not one it refused.
type notNow struct{ error }

func (e notNow) Unwrap() error { return e.error }

// CanGoLater says whether an alert that failed with err can be sent once
// ntfy answers.
func CanGoLater(err error) bool {
	var e notNow
	return errors.As(err, &e)
}

const (
	// unsentFor is how long an alert that couldn't be sent is still worth
	// sending; the computer's record of alerts keeps it either way.
	unsentFor = 12 * time.Hour
	// unsentMax is how many are kept, the newest.
	unsentMax = 20
)

// unsent is an alert ntfy couldn't take, as it is sent once it answers.
type unsent struct {
	// Device is the paired device a notification was for (KeepUnpushed); "" for ntfy's.
	Device   string    `json:"device,omitempty"`
	At       time.Time `json:"at"`
	Topic    string    `json:"topic"`
	Kind     Kind      `json:"kind,omitempty"`
	Title    string    `json:"title"`
	Body     string    `json:"body,omitempty"`
	Priority int       `json:"priority,omitempty"`
	Tags     []string  `json:"tags,omitempty"`
	Actions  []Action  `json:"actions,omitempty"`
}

func unsentPath(root string) string { return filepath.Join(root, "data", "alerts-unsent.json") }

// KeepUnsent keeps m to send later. Like the record of alerts, it never
// holds an amount of money: such an alert is kept as its plain line.
func KeepUnsent(root, topic string, m Message, at time.Time) error {
	return keepUnsent(unsentPath(root), "", topic, m, at)
}

func unpushedPath(root string) string {
	return filepath.Join(root, "data", "notifications-unsent.json")
}

// KeepUnpushed keeps a paired device's notification whose push server couldn't be reached, as
// KeepUnsent keeps ntfy's.
func KeepUnpushed(root, device, topic string, m Message, at time.Time) error {
	return keepUnsent(unpushedPath(root), device, topic, m, at)
}

func keepUnsent(path, device, topic string, m Message, at time.Time) error {
	if m.Kept != "" {
		m.Title, m.Body = m.Kept, ""
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- data/, as every record there
		return err
	}
	return lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		var list []unsent
		_ = json.Unmarshal(old, &list)
		list = append(list, unsent{Device: device, At: at, Topic: topic, Kind: m.Kind, Title: m.Title, Body: m.Body, Priority: m.Priority, Tags: m.Tags, Actions: m.Actions})
		if len(list) > unsentMax {
			list = list[len(list)-unsentMax:]
		}
		data, err := json.Marshal(list)
		return data, err == nil
	})
}

// SendUnsent sends the alerts kept, oldest first, each saying when it was
// from, and returns how many went. The first ntfy still can't take keeps
// that one and the rest for the next time; too old ones are dropped.
func (c *Client) SendUnsent(ctx context.Context, root, quietHours string, now time.Time) (sent int) {
	return sendUnsent(unsentPath(root), "ntfy wasn't answering", quietHours, now, func(u unsent, m Message) error { return c.Publish(ctx, u.Topic, m) }, CanGoLater)
}

// SendUnpushed sends the notifications KeepUnpushed kept, oldest first, through send, which gets the
// device each was for; later says which failures are worth another try. One device's trouble keeps
// its own only.
func SendUnpushed(root, quietHours string, now time.Time, send func(device, topic string, m Message) error, later func(error) bool) (sent int) {
	return sendUnsent(unpushedPath(root), "the internet was out", quietHours, now, func(u unsent, m Message) error { return send(u.Device, u.Topic, m) }, later)
}

func sendUnsent(path, why, quietHours string, now time.Time, send func(u unsent, m Message) error, later func(error) bool) (sent int) {
	if _, err := os.Stat(path); err != nil {
		return 0
	}
	_ = lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		var list []unsent
		_ = json.Unmarshal(old, &list) // one that doesn't read holds nothing to send
		var left []unsent
		away := map[string]bool{} // whose way there doesn't answer: the rest of theirs waits, in order
		for _, u := range list {
			if now.Sub(u.At) > unsentFor {
				continue
			}
			if away[u.Device] {
				left = append(left, u)
				continue
			}
			body := "From " + u.At.Local().Format("15:04") + ", sent late: " + why + "."
			if u.Body != "" {
				body = u.Body + "\n\n" + body
			}
			m := Hush(Message{Title: u.Title, Body: body, Priority: u.Priority, Tags: u.Tags, Actions: u.Actions, Kind: u.Kind}, quietHours, now)
			if err := send(u, m); later(err) {
				away[u.Device] = true
				left = append(left, u)
			} else if err == nil {
				sent++
			}
		}
		if len(left) == 0 {
			return nil, true
		}
		data, err := json.Marshal(left)
		return data, err == nil
	})
	return sent
}
