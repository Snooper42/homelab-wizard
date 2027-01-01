package cli

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/webpush"
)

// Notifications on the web page's devices: an iPhone or iPad with the page on its Home Screen, or a
// browser, that turned them on (Settings › Alerts there). Beside ntfy, not in place of it: a device
// with neither the ntfy app nor its login gets the same alerts.

// PushKeyName is where in .env the homelab's own key for them is kept; made when the first device
// turns them on.
const PushKeyName = "WEB_PUSH_KEY"

// pushSubject is who the push servers may ask about a sender: the project's page, nothing of the household's.
const pushSubject = "https://github.com/Snooper42/homelab-wizard"

// PushSend sends one device its notification; tests replace it.
var PushSend = func(ctx context.Context, key string, to webpush.Subscription, text []byte, urgent bool) error {
	return webpush.Sender{Key: key, Subject: pushSubject}.Send(ctx, to, text, urgent)
}

// pushed is what the page's service worker shows (web/dist/sw.js).
type pushed struct {
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	Link   string `json:"link,omitempty"`   // the page a tap opens, homelab://…
	Silent bool   `json:"silent,omitempty"` // the quiet hours, or a kind without a sound
	// NoBadge: the icon doesn't count it.
	NoBadge bool `json:"noBadge,omitempty"`
}

// maxPushBody keeps a long list readable, and under what a push server takes.
const maxPushBody = 900

// ForDevice is m as device d may be told it, false for not at all: the alerts are the owner's, so a member's
// device, a wall screen and one paired without encryption hear none. An amount of money only goes where
// Finances may be seen; any other device hears its plain line. What the device itself chose (its Alerts) counts too.
func ForDevice(d companion.Device, m notify.Message) (notify.Message, bool) {
	if d.Push == nil || d.Person != "" || d.Kiosk || d.Unencrypted || slices.Contains(d.Alerts.Muted, string(m.Kind)) {
		return m, false
	}
	if d.Alerts.Private {
		m.Title, m.Body = "Homelab Wizard", "An alert"
		if k, ok := notify.KindNamed(m.Kind); ok {
			m.Body = k.Name
		}
		return m, true
	}
	if m.Kept != "" && !companion.FinancesAllow(d.Finances, companion.FinancesView) {
		m.Title, m.Body = m.Kept, ""
	}
	return m, true
}

// pushText is m as d's service worker reads it.
func pushText(d companion.Device, topic string, m notify.Message) []byte {
	body := m.Body
	if len(body) > maxPushBody {
		body = body[:maxPushBody]
		for !utf8.ValidString(body) {
			body = body[:len(body)-1]
		}
		body += "…"
	}
	link := notify.StatusLink
	switch {
	case m.Kept != "" && d.Finances != "":
		link = "homelab://finances"
	case topic == "duplicati-alerts":
		link = "homelab://backups"
	case len(m.Actions) > 0:
		link, _, _ = strings.Cut(m.Actions[0].URL, "?") // the page alone: a tap never does anything by itself
	}
	if !companion.MayOpen(d, link, nil) {
		link = notify.StatusLink
	}
	data, _ := json.Marshal(pushed{Title: m.Title, Body: body, Link: link, Silent: m.Silent(), NoBadge: d.Alerts.NoBadge})
	return data
}

// Push sends m to every device that turned notifications on and may be told it. One whose push server
// can't be reached now is kept and sent once it answers (PushUnsent); one turned off there is forgotten.
func (h *Homelab) Push(ctx context.Context, topic string, m notify.Message) (sent int) {
	return h.pushEach(ctx, topic, func(d companion.Device) (notify.Message, bool) { return ForDevice(d, m) })
}

// pushEach sends each device what tell says it hears.
func (h *Homelab) pushEach(ctx context.Context, topic string, tell func(d companion.Device) (notify.Message, bool)) (sent int) {
	key := h.EnvMap()[PushKeyName]
	if key == "" {
		return 0
	}
	store := companion.NewStore(companion.StorePath(h.Root))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, d := range store.Devices() {
		told, ok := tell(d)
		if !ok {
			continue
		}
		wg.Go(func() {
			err := h.pushTo(ctx, store, key, d, topic, told)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				sent++
			case webpush.CanGoLater(err):
				if err := notify.KeepUnpushed(h.Root, d.ID, topic, told, AlertNow()); err != nil {
					h.UI.Warn("could not keep the alert to send later: %v", err)
				}
			case !errors.Is(err, webpush.ErrGone):
				h.UI.Warn("could not notify %s: %v", d.Name, err)
			}
		})
	}
	wg.Wait()
	return sent
}

func (h *Homelab) pushTo(ctx context.Context, store *companion.Store, key string, d companion.Device, topic string, m notify.Message) error {
	err := PushSend(ctx, key, *d.Push, pushText(d, topic, m), m.Priority >= notify.Serious)
	if errors.Is(err, webpush.ErrGone) {
		// Only the one that is gone: the device may have turned them on anew meanwhile.
		_ = store.DropPush(d.ID, *d.Push)
	}
	return err
}

// PushTo sends d alone m, now, and says why it didn't get through: the first one, as d turns them on.
func (h *Homelab) PushTo(ctx context.Context, d companion.Device, m notify.Message) error {
	return h.pushTo(ctx, companion.NewStore(companion.StorePath(h.Root)), h.EnvMap()[PushKeyName], d, "", m)
}

// Pushes says whether a device turned notifications on: alerts reach someone, ntfy set up or not.
func (h *Homelab) Pushes() bool {
	if h.EnvMap()[PushKeyName] == "" {
		return false
	}
	for _, d := range companion.NewStore(companion.StorePath(h.Root)).Devices() {
		if _, ok := ForDevice(d, notify.Message{}); ok {
			return true
		}
	}
	return false
}

// SendNow sends m on someone's own ask (a test, the summary now), to the devices and to ntfy, and says where it went.
// Without ntfy's token the devices are enough.
func (h *Homelab) SendNow(ctx context.Context, topic string, m notify.Message) (string, error) {
	n := h.Push(ctx, topic, m)
	to := "1 device"
	if n > 1 {
		to = strconv.Itoa(n) + " devices"
	}
	if n > 0 && h.EnvMap()["NTFY_PUBLISH_TOKEN"] == "" {
		return to, nil
	}
	if err := h.Ntfy().Publish(ctx, topic, m); err != nil {
		return "", err
	}
	if n == 0 {
		return topic, nil
	}
	return topic + " and " + to, nil
}

// PushUnsent sends the notifications kept while their push servers couldn't be reached, each to the
// device it was for, if it is still paired and still wants them.
func (h *Homelab) PushUnsent(ctx context.Context, now time.Time) int {
	env := h.EnvMap()
	key := env[PushKeyName]
	if key == "" {
		return 0
	}
	store := companion.NewStore(companion.StorePath(h.Root))
	return notify.SendUnpushed(h.Root, env[notify.QuietHoursKey], now, func(device, topic string, m notify.Message) error {
		for _, d := range store.Devices() {
			if d.ID == device && d.Push != nil && !slices.Contains(d.Alerts.Muted, string(m.Kind)) {
				return h.pushTo(ctx, store, key, d, topic, m)
			}
		}
		return webpush.ErrGone
	}, webpush.CanGoLater)
}
