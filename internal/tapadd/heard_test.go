package tapadd

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The steps to set it up wait for the Shortcut: that it got through, what went wrong, and that a purchase came in.
func TestTheStepsKnowTheShortcutGotThrough(t *testing.T) {
	root, key := homelab(t)
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	k := &Taker{Root: root, Now: func() time.Time { return now }}
	stands := func() Heard {
		t.Helper()
		l, err := Set(root, base, "")
		if err != nil || !l.On {
			t.Fatalf("%+v %v", l, err)
		}
		return l.Heard
	}
	if h := stands(); h != (Heard{}) {
		t.Fatalf("before anything: %+v", h)
	}
	if _, err := k.Add("wrong", sent("Cafe", "4", "")); err == nil || stands() != (Heard{}) {
		t.Errorf("another key got through: %v %+v", err, stands())
	}
	// Run by hand there is nothing to send: it got through, and nothing is added.
	for _, body := range []string{`{}`, `{"shop":"","amount":" ","card":""}`} {
		if said, err := k.Add(key, []byte(body)); err != nil || !strings.HasPrefix(said, "Got through") {
			t.Errorf("%s: %q %v", body, said, err)
		}
	}
	if h := stands(); !h.At.Equal(now) || !h.Added.IsZero() || h.Problem != "" || len(ledger(t, root)) != 0 {
		t.Errorf("tried: %+v", h)
	}
	// A shop and no amount is a purchase gone wrong, not a try.
	now = now.Add(time.Minute)
	if _, err := k.Add(key, sent("Cafe", "", "")); err == nil || stands().Problem != "no amount was sent" {
		t.Errorf("no amount: %v %+v", err, stands())
	}
	now = now.Add(time.Minute)
	if _, err := k.Add(key, sent("Cafe", "4.50", "Amex Gold Card")); err != nil {
		t.Fatal(err)
	}
	if h := stands(); !h.Added.Equal(now) || !h.At.Equal(now) || h.Problem != "" {
		t.Errorf("paid: %+v", h)
	}
	if data, err := os.ReadFile(heardPath(root)); err != nil || strings.Contains(string(data), "Cafe") || strings.Contains(string(data), "4.5") || strings.Contains(string(data), key) {
		t.Errorf("it keeps more than when: %s %v", data, err)
	}
	// With a new key nothing got through yet.
	if l, err := Set(root, base, "on"); err != nil || l.Heard != (Heard{}) {
		t.Errorf("a new key: %+v %v", l, err)
	}
}
