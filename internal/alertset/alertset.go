// Package alertset is Settings › Alerts, for the computer's window, the web
// page and the iPhone app alike: what was chosen for each kind of alert
// (notify.Prefs), for this machine's screen (.env), and by each paired
// device (companion.Device), read and changed as one.
package alertset

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

// View is everything Settings › Alerts shows.
type View struct {
	Kinds []Kind `json:"kinds"`
	// Screen: alerts show on the homelab's own screen (DESKTOP_ALERTS).
	Screen      bool `json:"screen"`
	ScreenSound bool `json:"screenSound"`
	// Quiet is QUIET_HOURS as it is set: "22-7", or "off".
	Quiet       string `json:"quiet"`
	SummaryHour int    `json:"summaryHour"`
	// PausedUntil: every alert but the serious ones is held back until then; zero when they aren't.
	PausedUntil time.Time `json:"pausedUntil,omitzero"`
	// Devices are the paired devices alerts can come to: all of them for who may change things, else the one asking.
	Devices []Device `json:"devices"`
	// MayChange: the one asking may change what holds for everyone, not its own device's alone.
	MayChange bool `json:"mayChange"`
}

// Kind is a kind of alert with what was chosen for it.
type Kind struct {
	notify.KindInfo
	Choice notify.Choice `json:"choice"`
}

// Device is a paired device, as Alerts lists it.
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on"`           // notifications are turned on there
	Me   bool   `json:"me,omitempty"` // the one asking
	companion.DeviceAlerts
}

// Read is the view for caller, a paired device; nil: the homelab's own computer.
func Read(root string, caller *companion.Device, now time.Time) View {
	env := core.Env(root)
	p := notify.LoadPrefs(root, env)
	v := View{
		Screen: !strings.EqualFold(env["DESKTOP_ALERTS"], "false"), ScreenSound: p.ScreenSound, Quiet: env[notify.QuietHoursKey],
		SummaryHour: p.Hour(), Devices: []Device{}, MayChange: caller == nil || caller.CanChange,
	}
	if v.Quiet == "" {
		v.Quiet = notify.DefaultQuietHours
	}
	if p.Paused(now) {
		v.PausedUntil = p.PausedUntil
	}
	for _, k := range notify.Kinds {
		v.Kinds = append(v.Kinds, Kind{KindInfo: k, Choice: p.Kinds[k.ID]})
	}
	for _, d := range companion.NewStore(companion.StorePath(root)).Devices() {
		me := caller != nil && d.ID == caller.ID
		if d.Person != "" || d.Kiosk || d.Unencrypted || !v.MayChange && !me {
			continue
		}
		v.Devices = append(v.Devices, Device{ID: d.ID, Name: d.Name, On: d.Push != nil, Me: me, DeviceAlerts: d.Alerts})
	}
	return v
}

// Change is one change made on the page: what is nil stays.
type Change struct {
	// Kind and Choice: one kind's choice.
	Kind   notify.Kind    `json:"kind,omitempty"`
	Choice *notify.Choice `json:"choice,omitempty"`

	Screen      *bool   `json:"screen,omitempty"`
	ScreenSound *bool   `json:"screenSound,omitempty"`
	Quiet       *string `json:"quiet,omitempty"`
	SummaryHour *int    `json:"summaryHour,omitempty"`
	// Pause: for so many hours; UntilMorning; 0 ends it.
	Pause *int `json:"pause,omitempty"`

	// Device and Alerts: what one device hears.
	Device string                  `json:"device,omitempty"`
	Alerts *companion.DeviceAlerts `json:"alerts,omitempty"`
}

// Test is an alert of kind, as it looks: silent where that was chosen.
func Test(root string, id notify.Kind) notify.Message {
	m := notify.Message{Kind: id, Title: "A test", Body: "Alerts come here.", Priority: 3}
	if k, ok := notify.KindNamed(id); ok {
		m.Title, m.Body = k.Name, "A test: these alerts look like this."
	}
	if p := notify.LoadPrefs(root, nil); p.Kinds[id].SoundOff {
		m.Priority = 2
	}
	return m
}

// UntilMorning is a Pause until the quiet hours end, or 8 AM without any.
const UntilMorning = -1

func morning(quiet string, now time.Time) time.Time {
	hour := 8
	if _, to, ok := notify.QuietHours(quiet); ok {
		hour = to
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// Apply makes the change, and says what it was for the history.
func Apply(root string, c Change, now time.Time) (string, error) {
	env := map[string]string{}
	var did []string
	if c.Choice != nil {
		k, ok := notify.KindNamed(c.Kind)
		if !ok {
			return "", fmt.Errorf("there is no kind of alert called %q", c.Kind)
		}
		kept := *c.Choice
		if k.ID == notify.KindReady {
			env["READY_ALERTS"] = strconv.FormatBool(!kept.Off) // its own switch, which Requests reads
			kept.Off = false
		}
		if err := notify.SetChoice(root, k.ID, kept); err != nil {
			return "", err
		}
		did = append(did, k.Name)
	}
	if c.SummaryHour != nil && (*c.SummaryHour < 0 || *c.SummaryHour > 23) {
		return "", errors.New("the daily summary comes at an hour from 0 to 23")
	}
	if c.ScreenSound != nil || c.SummaryHour != nil {
		if err := notify.ChangePrefs(root, func(p *notify.Prefs) error {
			if c.ScreenSound != nil {
				p.ScreenSound = *c.ScreenSound
			}
			if c.SummaryHour != nil {
				p.SummaryHour = c.SummaryHour
			}
			return nil
		}); err != nil {
			return "", err
		}
		did = append(did, "how they come")
	}
	if c.Pause != nil {
		var until time.Time
		switch {
		case *c.Pause == UntilMorning:
			until = morning(core.Env(root)[notify.QuietHoursKey], now)
		case *c.Pause > 0:
			until = now.Add(time.Duration(min(*c.Pause, 24*7)) * time.Hour)
		}
		if err := notify.Pause(root, until, now); err != nil {
			return "", err
		}
		did = append(did, "paused or resumed")
	}
	if c.Screen != nil {
		env["DESKTOP_ALERTS"] = strconv.FormatBool(*c.Screen)
		did = append(did, "this computer's screen")
	}
	if c.Quiet != nil {
		if _, _, ok := notify.QuietHours(*c.Quiet); !ok && *c.Quiet != "off" {
			return "", errors.New("quiet hours are two different hours, such as 22-7, or off")
		}
		env[notify.QuietHoursKey] = *c.Quiet
		did = append(did, "quiet hours")
	}
	if len(env) > 0 {
		if err := settings.Save(root, env); err != nil {
			return "", err
		}
	}
	if c.Alerts != nil {
		d, err := SetDevice(root, c.Device, *c.Alerts)
		if err != nil {
			return "", err
		}
		did = append(did, d.Name)
	}
	if len(did) == 0 {
		return "", errors.New("nothing to change")
	}
	return "Alerts changed: " + strings.Join(did, ", "), nil
}

// SetDevice keeps what a device hears; a kind there isn't is dropped.
func SetDevice(root, id string, a companion.DeviceAlerts) (companion.Device, error) {
	var muted []string
	for _, k := range notify.Kinds {
		if slices.Contains(a.Muted, string(k.ID)) {
			muted = append(muted, string(k.ID))
		}
	}
	a.Muted = muted
	return companion.NewStore(companion.StorePath(root)).SetAlerts(id, a)
}
