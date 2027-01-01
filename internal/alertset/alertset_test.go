package alertset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

var now = time.Date(2027, 1, 1, 19, 0, 0, 0, time.Local)

func home(t *testing.T, names ...string) (string, *companion.Store, map[string]companion.Device) {
	t.Helper()
	root := t.TempDir()
	env := "DESKTOP_ALERTS=true\nREADY_ALERTS=true\nQUIET_HOURS=22-7\n"
	for _, f := range []string{".env", ".env.example"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, devices := companion.NewStore(companion.StorePath(root)), map[string]companion.Device{}
	for _, name := range names {
		code, err := store.NewPairing(name, strings.HasPrefix(name, "my"), "")
		if err != nil {
			t.Fatal(err)
		}
		d, _, err := store.Pair(code, name)
		if err != nil {
			t.Fatal(err)
		}
		devices[name] = d
	}
	return root, store, devices
}

func ptr[T any](v T) *T { return &v }

func TestEachChangeIsKept(t *testing.T) {
	root, _, d := home(t, "my iPad")
	for _, c := range []Change{
		{Kind: notify.KindUpdates, Choice: &notify.Choice{Summary: true}},
		{Kind: notify.KindReady, Choice: &notify.Choice{Off: true}},
		{Screen: ptr(false)}, {ScreenSound: ptr(true)}, {SummaryHour: ptr(0)}, {Quiet: ptr("23-6")}, {Pause: ptr(UntilMorning)},
		{Device: d["my iPad"].ID, Alerts: &companion.DeviceAlerts{Muted: []string{"weekly", "nothing"}, Private: true}},
	} {
		did, err := Apply(root, c, now)
		if err != nil || !strings.HasPrefix(did, "Alerts changed: ") {
			t.Fatalf("%+v: %q, %v", c, did, err)
		}
	}
	v := Read(root, nil, now)
	kinds := map[notify.Kind]notify.Choice{}
	for _, k := range v.Kinds {
		kinds[k.ID] = k.Choice
	}
	if len(v.Kinds) != len(notify.Kinds) || !kinds[notify.KindUpdates].Summary || !kinds[notify.KindReady].Off || kinds[notify.KindDown] != (notify.Choice{}) {
		t.Errorf("the kinds: %+v", v.Kinds)
	}
	if v.Screen || !v.ScreenSound || v.SummaryHour != 0 || v.Quiet != "23-6" || !v.MayChange {
		t.Errorf("the rest: %+v", v)
	}
	// Until the quiet hours end.
	if want := time.Date(2027, 1, 2, 6, 0, 0, 0, time.Local); !v.PausedUntil.Equal(want) {
		t.Errorf("paused until %v", v.PausedUntil)
	}
	if got := v.Devices; len(got) != 1 || got[0].On || !got[0].Private || strings.Join(got[0].Muted, ",") != "weekly" {
		t.Errorf("the iPad: %+v", got)
	}
	// Ready to watch's own switch is where Requests reads it, and comes back on.
	if core.Env(root)["READY_ALERTS"] != "false" {
		t.Error("READY_ALERTS was not turned off")
	}
	if _, err := Apply(root, Change{Kind: notify.KindReady, Choice: &notify.Choice{}}, now); err != nil || core.Env(root)["READY_ALERTS"] != "true" {
		t.Errorf("not on again: %v", err)
	}
	if _, err := Apply(root, Change{Pause: ptr(0)}, now); err != nil || !Read(root, nil, now).PausedUntil.IsZero() {
		t.Errorf("the pause did not end: %v", err)
	}
}

func TestWhatCantBeIsRefused(t *testing.T) {
	root, _, _ := home(t)
	for _, c := range []Change{
		{}, {Kind: "nothing", Choice: &notify.Choice{}}, {Kind: notify.KindFinances, Choice: &notify.Choice{Summary: true}},
		{SummaryHour: ptr(24)}, {Quiet: ptr("7-7")}, {Quiet: ptr("22-7\nADGUARD_PASSWORD=x")}, {Device: "nobody", Alerts: &companion.DeviceAlerts{}},
	} {
		if did, err := Apply(root, c, now); err == nil {
			t.Errorf("%+v was taken: %s", c, did)
		}
	}
	if env := core.Env(root); env["QUIET_HOURS"] != "22-7" {
		t.Errorf("quiet hours are %q", env["QUIET_HOURS"])
	}
}

// A device that may change things sees them all; one that only looks, itself; nobody a member's or a wall screen.
func TestEachDeviceSeesWhatItMay(t *testing.T) {
	root, store, d := home(t, "my phone", "guest", "anna", "wall")
	if _, err := store.SetPerson(d["anna"].ID, "anna", "Anna"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.MarkKiosk(d["wall"].ID); err != nil {
		t.Fatal(err)
	}
	names := func(v View) string {
		var l []string
		for _, x := range v.Devices {
			if x.Me {
				x.Name += "*"
			}
			l = append(l, x.Name)
		}
		return strings.Join(l, ",")
	}
	me, guest := d["my phone"], d["guest"]
	if v := Read(root, &me, now); !v.MayChange || names(v) != "my phone*,guest" && names(v) != "guest,my phone*" {
		t.Errorf("mine: %v %s", v.MayChange, names(v))
	}
	if v := Read(root, &guest, now); v.MayChange || names(v) != "guest*" {
		t.Errorf("the guest's: %v %s", v.MayChange, names(v))
	}
}

func TestATestLooksAsItsKindDoes(t *testing.T) {
	root, _, _ := home(t)
	if m := Test(root, notify.KindWeekly); m.Title != "Weekly summary" || m.Silent() {
		t.Errorf("%+v", m)
	}
	if err := notify.SetChoice(root, notify.KindWeekly, notify.Choice{SoundOff: true}); err != nil {
		t.Fatal(err)
	}
	if m := Test(root, notify.KindWeekly); !m.Silent() {
		t.Errorf("a silent kind's test sounds: %+v", m)
	}
	if m := Test(root, ""); m.Title != "A test" {
		t.Errorf("a plain test: %+v", m)
	}
}
