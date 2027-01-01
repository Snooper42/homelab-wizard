package notify

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An alert that doesn't say its kind has the one its topic is for, so a switched-off kind holds it back too.
func TestAnAlertsKind(t *testing.T) {
	for _, c := range []struct {
		topic string
		m     Message
		want  Kind
	}{
		{"homelab-alerts", Message{Kind: KindDrives}, KindDrives},
		{"duplicati-alerts", Message{Kind: KindLibrary}, KindLibrary},
		{"watchtower", Message{}, KindUpdates},
		{"duplicati-alerts", Message{}, KindBackups},
		{"homelab-alerts", Message{}, KindDown},
	} {
		got := KindOf(c.topic, c.m)
		if got != c.want {
			t.Errorf("%s %+v is %q, not %q", c.topic, c.m, got, c.want)
		}
		if k, ok := KindNamed(got); !ok || k.Name == "" {
			t.Errorf("%q has no name to choose it by", got)
		}
	}
}

// Choices that can't be read choose nothing, so every alert comes; the next change writes a whole file again.
func TestDamagedChoicesSendEverything(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(PrefsPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(PrefsPath(root), []byte(`{"kinds":{"down":{"off":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := LoadPrefs(root, nil); len(p.Kinds) != 0 || p.Hour() != DefaultSummaryHour {
		t.Errorf("read %+v", p)
	}
	hour := 7
	if err := ChangePrefs(root, func(p *Prefs) error { p.SummaryHour = &hour; return nil }); err != nil {
		t.Fatal(err)
	}
	if p := LoadPrefs(root, nil); p.Hour() != 7 || len(p.Kinds) != 0 {
		t.Errorf("kept %+v", p)
	}
	hour = 24 // no such hour
	if p := (Prefs{SummaryHour: &hour}); p.Hour() != DefaultSummaryHour {
		t.Errorf("hour %d", p.Hour())
	}
}

// A change that is refused, or can't be written, is said and changes nothing.
func TestAChangeThatFailsIsSaid(t *testing.T) {
	root := t.TempDir()
	no := errors.New("no such kind")
	if err := ChangePrefs(root, func(p *Prefs) error { p.ScreenSound = true; return no }); !errors.Is(err, no) {
		t.Errorf("refused: %v", err)
	}
	if LoadPrefs(root, nil).ScreenSound {
		t.Error("the refused change was kept")
	}
	blocked := t.TempDir()
	if err := os.WriteFile(filepath.Join(blocked, "data"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ChangePrefs(blocked, func(*Prefs) error { return nil }); err == nil {
		t.Error("a change that couldn't be kept was not said")
	}
	if err := KeepForSummary(blocked, Message{Title: "A drive is filling up"}, time.Now()); err == nil {
		t.Error("an alert that couldn't be kept for the summary was not said, so nobody would hear it")
	}
	if err := Snooze(blocked, "disk", time.Now().Add(time.Hour)); err == nil {
		t.Error("a snooze that couldn't be kept was not said")
	}
}

// A long alert is one line of the summary, cut, and the oldest give way once there are too many.
func TestTheSummaryStaysShort(t *testing.T) {
	root, at := t.TempDir(), time.Date(2026, 11, 13, 9, 0, 0, 0, time.Local)
	for range summaryMost + 5 {
		if err := KeepForSummary(root, Message{Title: "a drive", Body: strings.Repeat("é", 400) + "\nmore"}, at); err != nil {
			t.Fatal(err)
		}
	}
	due := SummaryDue(root, Prefs{}, at.Add(12*time.Hour))
	if len(due) != summaryMost {
		t.Errorf("%d kept", len(due))
	}
	if r := []rune(due[0].Line); len(r) != summaryLine+1 || !strings.HasPrefix(due[0].Line, "A drive: é") || strings.Contains(due[0].Line, "more") {
		t.Errorf("the line is %q", due[0].Line)
	}
}
