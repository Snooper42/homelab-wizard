package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/alertset"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/webpush"
)

// PushState is what the web page's Settings › Alerts asks about its own device.
type PushState struct {
	// On: the homelab has where this device's browser takes notifications.
	On bool `json:"on"`
	// Key is the homelab's public key, which a browser takes notifications for; "" before the first
	// device turns them on.
	Key string `json:"key,omitempty"`
}

// phonePush are the calls that turn a device's notifications on and off: each about the calling device
// alone, so one that may only look may have them too. What it hears is ForDevice's to say.
func (h *Cmd) phonePush() map[string]companion.Method {
	store := companion.NewStore(companion.StorePath(h.Root))
	return map[string]companion.Method{
		// Push(make): this device's state; with true, the homelab's key is made if there is none yet.
		"Push": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			d, ok := companion.Caller(ctx)
			if !ok {
				return nil, nil, errOnlyPaired
			}
			makeKey, _ := phoneArg[bool](args, 0)
			key, err := h.pushKey(makeKey)
			if err != nil {
				return nil, nil, err
			}
			st := PushState{On: key != "" && d.Push != nil}
			if key != "" {
				if st.Key, err = webpush.PublicKey(key); err != nil {
					return nil, nil, fmt.Errorf("%s in .env isn't one the homelab made: empty it", cli.PushKeyName)
				}
			}
			return st, nil, nil
		}},
		// SetPush(subscription, quiet): turns them on, with one sent at once to show they come (quiet
		// leaves it out: a browser that changed its address on its own); null turns them off.
		"SetPush": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			d, ok := companion.Caller(ctx)
			if !ok {
				return nil, nil, errOnlyPaired
			}
			sub, err := phoneArg[*webpush.Subscription](args, 0)
			if err != nil {
				return nil, nil, errors.New("not a browser's notifications")
			}
			quiet, _ := phoneArg[bool](args, 1)
			if d, err = store.SetPush(d.ID, sub); err != nil || sub == nil || quiet {
				return nil, nil, err
			}
			if err := h.PushTo(ctx, d, notify.Message{Title: "Alerts are on", Body: "The homelab's alerts come here."}); err != nil {
				_ = store.DropPush(d.ID, *sub)
				return nil, nil, fmt.Errorf("the first one didn't get through: %w", err)
			}
			return nil, nil, nil
		}},
		// AlertSettings(): Settings › Alerts, as this device may see it.
		"AlertSettings": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			d, ok := companion.Caller(ctx)
			if !ok {
				return nil, nil, errOnlyPaired
			}
			return alertset.Read(h.Root, &d, time.Now()), nil, nil
		}},
		// SetAlerts(change): what holds for everyone, or for another device.
		"SetAlerts": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			d, ok := companion.Caller(ctx)
			if !ok {
				return nil, nil, errOnlyPaired
			}
			c, err := phoneArg[alertset.Change](args, 0)
			if err != nil {
				return nil, nil, errors.New("SetAlerts takes the change")
			}
			did, err := alertset.Apply(h.Root, c, time.Now())
			if err != nil {
				return nil, nil, err
			}
			h.Record("settings", "", cli.WhoAsked(ctx), did)
			return alertset.Read(h.Root, &d, time.Now()), nil, nil
		}},
		// SetMyAlerts(alerts): what this very device hears, which one that may only look chooses too.
		"SetMyAlerts": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			d, ok := companion.Caller(ctx)
			if !ok {
				return nil, nil, errOnlyPaired
			}
			a, err := phoneArg[companion.DeviceAlerts](args, 0)
			if err != nil {
				return nil, nil, errors.New("SetMyAlerts takes what this device hears")
			}
			if _, err := alertset.SetDevice(h.Root, d.ID, a); err != nil {
				return nil, nil, err
			}
			return alertset.Read(h.Root, &d, time.Now()), nil, nil
		}},
		// TestAlert(kind): one alert to this device, as that kind looks there.
		"TestAlert": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			d, ok := companion.Caller(ctx)
			if !ok {
				return nil, nil, errOnlyPaired
			}
			kind, _ := phoneArg[notify.Kind](args, 0)
			d.Alerts.Muted = nil // asked for: it comes whatever the device hears
			m, ok := cli.ForDevice(d, alertset.Test(h.Root, kind))
			if !ok {
				return nil, nil, errors.New("turn notifications on for this device first")
			}
			return nil, nil, h.PushTo(ctx, d, m)
		}},
	}
}

var errOnlyPaired = errors.New("only a paired device has notifications")

// phoneArg is argument i as the page sent it, T's zero when it sent none.
func phoneArg[T any](args []json.RawMessage, i int) (v T, err error) {
	if i < len(args) {
		err = json.Unmarshal(args[i], &v)
	}
	return v, err
}

// pushKeyMu: two devices turning them on at once get one key.
var pushKeyMu sync.Mutex

// pushKey is the homelab's key from .env, made and kept there when there is none and makeOne says so.
func (h *Cmd) pushKey(makeOne bool) (string, error) {
	pushKeyMu.Lock()
	defer pushKeyMu.Unlock()
	key := h.EnvMap()[cli.PushKeyName]
	if key != "" || !makeOne {
		return key, nil
	}
	key, err := webpush.NewKey()
	if err != nil {
		return "", err
	}
	return key, h.SetEnv(cli.PushKeyName, key)
}
