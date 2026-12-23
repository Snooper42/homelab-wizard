package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/webpush"
)

// heard is what each device's push server was sent, by the device's own address, and how it answers.
type heard struct {
	mu     sync.Mutex
	texts  map[string][]pushed
	urgent map[string]bool
	answer map[string]error
}

func (x *heard) of(name string) []pushed { x.mu.Lock(); defer x.mu.Unlock(); return x.texts[name] }
func (x *heard) say(name string, err error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.answer[name] = err
}

// pushHome is a homelab with a key and the devices named, each having turned notifications on.
func pushHome(t *testing.T, names ...string) (*Homelab, *companion.Store, map[string]companion.Device, *heard) {
	t.Helper()
	root := t.TempDir()
	key, err := webpush.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("DESKTOP_ALERTS=false\nQUIET_HOURS=off\n"+PushKeyName+"="+key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	x := &heard{texts: map[string][]pushed{}, urgent: map[string]bool{}, answer: map[string]error{}}
	was := PushSend
	PushSend = func(_ context.Context, k string, to webpush.Subscription, text []byte, urgent bool) error {
		x.mu.Lock()
		defer x.mu.Unlock()
		name := to.Endpoint[strings.LastIndex(to.Endpoint, "/")+1:]
		if k != key {
			t.Errorf("%s: sent with another key", name)
		}
		if err := x.answer[name]; err != nil {
			return err
		}
		var p pushed
		if err := json.Unmarshal(text, &p); err != nil {
			t.Error(err)
		}
		x.texts[name] = append(x.texts[name], p)
		x.urgent[name] = urgent
		return nil
	}
	t.Cleanup(func() { PushSend = was })
	store := companion.NewStore(companion.StorePath(root))
	devices := map[string]companion.Device{}
	for _, name := range names {
		code, err := store.NewPairing(name, false, "")
		if err != nil {
			t.Fatal(err)
		}
		d, _, err := store.Pair(code, name)
		if err != nil {
			t.Fatal(err)
		}
		if d, err = store.SetPush(d.ID, subFor(name)); err != nil {
			t.Fatal(err)
		}
		devices[name] = d
	}
	return &Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}}, store, devices, x
}

// subFor is a browser's own: the standard's example keys (RFC 8291), at name's address.
func subFor(name string) *webpush.Subscription {
	return &webpush.Subscription{Endpoint: "https://web.push.apple.com/" + name,
		P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", Auth: "BTBZMqHH6r4Tts7J_aSIgg"}
}

// An alert reaches each of the owner's devices that turned them on: none a member's, a wall screen's, one paired
// without encryption, or one that turned them off; an amount only where Finances may be seen.
func TestAlertsGoToTheOwnersDevices(t *testing.T) {
	h, store, d, x := pushHome(t, "ipad", "phone", "anna", "wall", "plain", "off")
	for _, err := range []error{
		second(store.SetFinances(d["ipad"].ID, companion.FinancesView)), second(store.SetPerson(d["anna"].ID, "anna", "Anna")),
		second(store.MarkKiosk(d["wall"].ID)), second(store.MarkUnencrypted(d["plain"].ID)), second(store.SetPush(d["off"].ID, nil)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	h.Alert(context.Background(), "finances", notify.Message{Title: "Due tomorrow: Mortgage $1,845.00", Body: "From checking", Kept: "A bill is due tomorrow"})
	if got := x.of("ipad"); len(got) != 1 || got[0].Title != "Due tomorrow: Mortgage $1,845.00" || got[0].Link != "homelab://finances" {
		t.Errorf("the iPad that sees Finances: %+v", got)
	}
	if got := x.of("phone"); len(got) != 1 || got[0] != (pushed{Title: "A bill is due tomorrow", Link: notify.StatusLink}) {
		t.Errorf("the phone that doesn't: %+v", got)
	}
	for _, no := range []string{"anna", "wall", "plain", "off"} {
		if got := x.of(no); len(got) != 0 {
			t.Errorf("%s was told %+v", no, got)
		}
	}
}

func second[T any](_ T, err error) error { return err }

// A tap opens the alert's page and does nothing by itself; the quiet hours take its sound, unless it's serious.
func TestAPushSaysWhereAndHowLoud(t *testing.T) {
	h, _, _, x := pushHome(t, "ipad")
	if err := h.SetEnv(notify.QuietHoursKey, "22-7"); err != nil {
		t.Fatal(err)
	}
	was := AlertNow
	AlertNow = func() time.Time { return time.Date(2026, 12, 23, 23, 0, 0, 0, time.Local) }
	t.Cleanup(func() { AlertNow = was })
	h.Alert(context.Background(), "tunnel-watchdog", notify.Message{Title: "Immich is down", Actions: []notify.Action{{URL: "homelab://app/immich?do=restart"}}})
	h.Alert(context.Background(), "duplicati-alerts", notify.Message{Title: "Backups failing", Body: strings.Repeat("é", 1000), Priority: notify.Serious})
	got := x.of("ipad")
	if len(got) != 2 {
		t.Fatalf("sent %+v", got)
	}
	if got[0].Link != "homelab://app/immich" || !got[0].Silent {
		t.Errorf("at night: %+v", got[0])
	}
	if got[1].Link != "homelab://backups" || got[1].Silent || !x.urgent["ipad"] {
		t.Errorf("a serious one: link %q, silent %v, urgent %v", got[1].Link, got[1].Silent, x.urgent["ipad"])
	}
	if b := got[1].Body; len(b) > maxPushBody+len("…") || !strings.HasSuffix(b, "é…") {
		t.Errorf("a long list is %d bytes, ending %q", len(b), b[len(b)-6:])
	}
}

// What a push server couldn't take is sent once it answers, to that device alone, without the amount; a browser that
// takes no more is forgotten; and a refusal is not tried again.
func TestAPushThatCouldNotGoIsSentLater(t *testing.T) {
	h, store, d, x := pushHome(t, "ipad", "phone", "gone", "refused")
	if err := second(store.SetFinances(d["ipad"].ID, companion.FinancesView)); err != nil {
		t.Fatal(err)
	}
	away := later(t)
	x.say("ipad", away)
	x.say("gone", webpush.ErrGone)
	x.say("refused", errors.New("web.push.apple.com refused it (403)"))
	ctx := context.Background()
	h.Alert(ctx, "finances", notify.Message{Title: "Mortgage $1,845.00", Kept: "A bill is due"})
	file := filepath.Join(h.Root, "data", "notifications-unsent.json")
	kept, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(kept), "1,845") {
		t.Fatalf("kept for later: %v, %s", err, kept)
	}
	if n := h.PushUnsent(ctx, AlertNow()); n != 0 {
		t.Fatalf("%d sent while its server is away", n)
	}
	x.say("ipad", nil)
	x.say("refused", nil)
	if n := h.PushUnsent(ctx, AlertNow()); n != 1 {
		t.Fatalf("%d sent once it answered, want the iPad's", n)
	}
	if got := x.of("ipad"); len(got) != 1 || got[0].Title != "A bill is due" || !strings.Contains(got[0].Body, "sent late") {
		t.Errorf("the iPad heard %+v", got)
	}
	if len(x.of("phone")) != 1 || len(x.of("refused")) != 0 {
		t.Errorf("phone %v, refused %v", x.of("phone"), x.of("refused"))
	}
	if n := h.PushUnsent(ctx, AlertNow()); n != 0 {
		t.Errorf("%d sent twice", n)
	}
	i := slices.IndexFunc(store.Devices(), func(x companion.Device) bool { return x.ID == d["gone"].ID })
	if store.Devices()[i].Push != nil {
		t.Error("a browser that takes no more is still asked")
	}
}

// later is an error the way there gives, worth another try: the internet out.
func later(t *testing.T) error {
	t.Helper()
	key, _ := webpush.NewKey()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	err := webpush.Sender{Key: key, Subject: pushSubject}.Send(ctx, *subFor("x"), []byte("{}"), false)
	if !webpush.CanGoLater(err) {
		t.Fatalf("not worth another try: %v", err)
	}
	return err
}

// Without a key nothing was ever turned on: nothing is sent and nothing is kept.
func TestNoPushWithoutTheKey(t *testing.T) {
	h, _, _, x := pushHome(t, "ipad")
	if err := h.SetEnv(PushKeyName, ""); err != nil {
		t.Fatal(err)
	}
	h.Alert(context.Background(), "tunnel-watchdog", notify.Message{Title: "Immich is down"})
	if n := h.PushUnsent(context.Background(), AlertNow()); n != 0 || len(x.of("ipad")) != 0 {
		t.Errorf("%d late, %v sent", n, x.of("ipad"))
	}
}

// A test, or the summary asked for now, reaches the devices with no ntfy set up, and says so; with neither it says why not.
func TestSentNowReachesTheDevicesWithoutNtfy(t *testing.T) {
	h, store, d, x := pushHome(t, "ipad", "phone")
	to, err := h.SendNow(context.Background(), "tunnel-watchdog", notify.Message{Title: "Homelab test"})
	if err != nil || to != "2 devices" || len(x.of("ipad")) != 1 || !h.Pushes() {
		t.Errorf("sent to %q, %v", to, err)
	}
	for _, one := range d {
		if err := second(store.SetPush(one.ID, nil)); err != nil {
			t.Fatal(err)
		}
	}
	if h.Pushes() {
		t.Error("no device has them on")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if to, err := h.SendNow(ctx, "tunnel-watchdog", notify.Message{Title: "Homelab test"}); err == nil {
		t.Errorf("nobody heard it, yet it says %q", to)
	}
}
