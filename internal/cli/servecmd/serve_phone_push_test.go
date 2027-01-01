package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/alertset"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/webpush"
)

const browsersOwn = `{"endpoint":"https://web.push.apple.com/abc","p256dh":"BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4","auth":"BTBZMqHH6r4Tts7J_aSIgg"}`

// A device turns its notifications on: the homelab's key is made once and kept in .env alone, the first one is sent at
// once, and only that device's own record changes. One that doesn't get through leaves them off.
func TestADeviceTurnsItsAlertsOnAndOff(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	var refuse error
	was := cli.PushSend
	cli.PushSend = func(_ context.Context, _ string, to webpush.Subscription, text []byte, _ bool) error {
		sent = append(sent, to.Endpoint+" "+string(text))
		return refuse
	}
	t.Cleanup(func() { cli.PushSend = was })
	store := companion.NewStore(companion.StorePath(root))
	pair := func(name string) companion.Device {
		code, err := store.NewPairing(name, false, "")
		if err != nil {
			t.Fatal(err)
		}
		d, _, err := store.Pair(code, name)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	ipad, other := pair("ipad"), pair("other")
	call := func(d companion.Device, name string, args ...string) (any, error) {
		raw := make([]json.RawMessage, len(args))
		for i, a := range args {
			raw[i] = json.RawMessage(a)
		}
		for _, now := range store.Devices() {
			if now.ID == d.ID {
				d = now
			}
		}
		got, _, err := h.PhoneMethods()[name].Call(companion.WithCaller(context.Background(), d), raw)
		return got, err
	}
	if st, err := call(ipad, "Push"); err != nil || st != (PushState{}) {
		t.Fatalf("before: %+v, %v (looking makes no key)", st, err)
	}
	st, err := call(ipad, "Push", "true")
	key := st.(PushState).Key
	if err != nil || len(key) != 87 {
		t.Fatalf("with a key: %+v, %v", st, err)
	}
	private := h.EnvMap()[cli.PushKeyName]
	if again, _ := call(other, "Push", "true"); private == "" || again.(PushState).Key != key || strings.Contains(key, private) {
		t.Fatal("a second device got another key, or the homelab's own half")
	}

	refuse = errors.New("web.push.apple.com refused it (403)")
	if _, err := call(ipad, "SetPush", browsersOwn); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("the first one refused: %v", err)
	}
	if st, _ := call(ipad, "Push"); st.(PushState).On {
		t.Error("on, though the first one didn't get through")
	}
	refuse, sent = nil, nil
	if _, err := call(ipad, "SetPush", browsersOwn); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || !strings.Contains(sent[0], "Alerts are on") {
		t.Errorf("the first one: %q", sent)
	}
	if st, _ := call(ipad, "Push"); !st.(PushState).On {
		t.Error("not on")
	}
	if st, _ := call(other, "Push"); st.(PushState).On {
		t.Error("the other device's are on too")
	}
	if _, err := call(ipad, "SetPush", browsersOwn, "true"); err != nil || len(sent) != 1 {
		t.Errorf("quietly: %v, %d sent", err, len(sent))
	}
	phones, _ := json.Marshal(store.Phones())
	if strings.Contains(string(phones), "web.push") {
		t.Error("the list of devices says where one takes its notifications")
	}
	if _, err := call(ipad, "SetPush", "null"); err != nil {
		t.Fatal(err)
	}
	if st, _ := call(ipad, "Push"); st.(PushState).On {
		t.Error("still on after turning them off")
	}
	for _, bad := range []string{`{"endpoint":"https://10.0.0.30/x","p256dh":"x","auth":"y"}`, `"x"`} {
		if _, err := call(ipad, "SetPush", bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	if fi, err := os.Stat(filepath.Join(root, ".env")); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Errorf(".env: %v %v", fi, err)
	}
	for _, name := range []string{"Push", "AlertSettings", "SetAlerts", "SetMyAlerts", "TestAlert"} {
		if _, _, err := h.PhoneMethods()[name].Call(context.Background(), nil); err == nil {
			t.Errorf("%s answered no device", name)
		}
	}

	// Settings › Alerts: a device chooses for itself; what holds for everyone is a change.
	if m := h.PhoneMethods(); !m["SetAlerts"].Change || !m["SetAlerts"].Private || m["SetMyAlerts"].Change || !m["SetMyAlerts"].Private || !m["TestAlert"].Private {
		t.Error("who may call what changed")
	}
	v, err := call(ipad, "SetMyAlerts", `{"muted":["weekly","nothing"],"private":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if l := v.(alertset.View).Devices; len(l) != 1 || !l[0].Me || !l[0].Private || strings.Join(l[0].Muted, ",") != "weekly" {
		t.Errorf("its own: %+v", l)
	}
	for _, d := range store.Devices() {
		if d.ID == other.ID && (d.Alerts.Private || len(d.Alerts.Muted) > 0) {
			t.Errorf("the other device's changed too: %+v", d.Alerts)
		}
	}
	if _, err := call(ipad, "TestAlert", `"weekly"`); err == nil {
		t.Error("a test to a device that has them off")
	}
	if _, err := call(ipad, "SetPush", browsersOwn, "true"); err != nil {
		t.Fatal(err)
	}
	sent = nil
	if _, err := call(ipad, "TestAlert", `"weekly"`); err != nil || len(sent) != 1 || strings.Contains(sent[0], "look like this") || !strings.Contains(sent[0], "Weekly summary") {
		t.Errorf("a muted kind's test, its details hidden: %v %q", err, sent)
	}
	if v, err := call(ipad, "SetAlerts", `{"kind":"updates","choice":{"summary":true}}`); err != nil || !v.(alertset.View).Kinds[2].Choice.Summary {
		t.Errorf("a kind's choice: %+v, %v", v, err)
	}
	if _, err := call(ipad, "SetAlerts", `"x"`); err == nil {
		t.Error("a change that isn't one was taken")
	}
}
