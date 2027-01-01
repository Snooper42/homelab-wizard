package notify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var evening = time.Date(2027, 1, 1, 19, 0, 0, 0, time.Local)

// With nothing chosen every alert goes everywhere at once, as it did before there were choices.
func TestNothingChosenSendsEverything(t *testing.T) {
	for _, k := range Kinds {
		got := Prefs{}.Decide(Message{Kind: k.ID, Priority: 4}, "22-7", evening)
		if !got.Screen || !got.Phones || got.Later || got.Message.Priority != 4 {
			t.Errorf("%s: %+v", k.ID, got)
		}
	}
}

func TestDecide(t *testing.T) {
	night := time.Date(2027, 1, 1, 23, 0, 0, 0, time.Local)
	for _, c := range []struct {
		name     string
		choice   Choice
		paused   bool
		priority int
		at       time.Time
		want     Way
	}{
		{"off", Choice{Off: true}, false, 5, evening, Way{}},
		{"phones only", Choice{ScreenOff: true}, false, 3, evening, Way{Phones: true, Message: Message{Priority: 3}}},
		{"screen only", Choice{PhonesOff: true}, false, 3, evening, Way{Screen: true, Message: Message{Priority: 3}}},
		{"silent", Choice{SoundOff: true}, false, 4, evening, Way{Screen: true, Phones: true, Message: Message{Priority: hushed}}},
		{"silent, its priority unsaid", Choice{SoundOff: true}, false, 0, evening, Way{Screen: true, Phones: true, Message: Message{Priority: hushed}}},
		{"in the summary", Choice{Summary: true}, false, 3, evening, Way{Later: true}},
		{"a serious one doesn't wait for it", Choice{Summary: true}, false, Serious, evening, Way{Screen: true, Phones: true, Message: Message{Priority: Serious}}},
		{"paused", Choice{}, true, 4, evening, Way{}},
		{"paused, serious", Choice{}, true, Serious, evening, Way{Screen: true, Phones: true, Message: Message{Priority: Serious}}},
		{"paused, serious ones held too", Choice{WaitsOff: true}, true, Serious, evening, Way{}},
		{"at night", Choice{}, false, 4, night, Way{Screen: true, Phones: true, Message: Message{Priority: hushed}}},
		{"at night, serious", Choice{}, false, Serious, night, Way{Screen: true, Phones: true, Message: Message{Priority: Serious}}},
		{"at night, serious ones quiet too", Choice{WaitsOff: true}, false, Serious, night, Way{Screen: true, Phones: true, Message: Message{Priority: hushed}}},
	} {
		p := Prefs{Kinds: map[Kind]Choice{KindBackups: c.choice}}
		if c.paused {
			p.PausedUntil = c.at.Add(time.Hour)
		}
		got := p.Decide(Message{Kind: KindBackups, Priority: c.priority}, "22-7", c.at)
		if got.Screen != c.want.Screen || got.Phones != c.want.Phones || got.Later != c.want.Later || got.Phones && got.Message.Priority != c.want.Message.Priority {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestChoicesAreKept(t *testing.T) {
	root := t.TempDir()
	if err := SetChoice(root, KindUpdates, Choice{Summary: true}); err != nil {
		t.Fatal(err)
	}
	if err := SetChoice(root, KindDown, Choice{Summary: true}); err == nil {
		t.Error("what stops may wait for the summary")
	}
	if err := SetChoice(root, "nothing", Choice{}); err == nil {
		t.Error("a kind there isn't was kept")
	}
	if got := LoadPrefs(root, nil).Kinds; len(got) != 1 || !got[KindUpdates].Summary {
		t.Errorf("kept %+v", got)
	}
	if err := SetChoice(root, KindUpdates, Choice{}); err != nil {
		t.Fatal(err)
	}
	if got := LoadPrefs(root, nil).Kinds; len(got) != 0 {
		t.Errorf("put back, still %+v", got)
	}
	// The switch from before the rest still turns its kind off.
	if !LoadPrefs(root, map[string]string{"READY_ALERTS": "False"}).Kinds[KindReady].Off {
		t.Error("READY_ALERTS=false is not heard")
	}
	// A record that can't be read silences nothing.
	if err := os.WriteFile(PrefsPath(root), []byte(`{"kinds":{"down":{"off":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadPrefs(root, nil); len(got.Kinds) != 0 {
		t.Errorf("a broken record chose %+v", got)
	}
}

func TestPauseEndsByItself(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []time.Time{evening, evening.Add(-time.Hour), evening.Add(8 * 24 * time.Hour)} {
		if Pause(root, bad, evening) == nil {
			t.Errorf("paused until %v", bad)
		}
	}
	if err := Pause(root, evening.Add(time.Hour), evening); err != nil {
		t.Fatal(err)
	}
	if p := LoadPrefs(root, nil); !p.Paused(evening) || p.Paused(evening.Add(time.Hour)) {
		t.Errorf("paused until %v", p.PausedUntil)
	}
	if err := Pause(root, time.Time{}, evening); err != nil || LoadPrefs(root, nil).Paused(evening) {
		t.Errorf("not ended: %v", err)
	}
}

// What waits comes once, after its hour, and what came since waits for the next; never an amount of money.
func TestTheDailySummary(t *testing.T) {
	root := t.TempDir()
	at := func(h int) time.Time { return time.Date(2027, 1, 1, h, 5, 0, 0, time.Local) }
	for _, m := range []struct {
		m  Message
		at time.Time
	}{
		{Message{Kind: KindUpdates, Title: "Homelab: apps updated tonight", Body: "Updated: Komga\nmore"}, at(4)},
		{Message{Kind: KindReady, Title: "$12 owed", Body: "$12", Kept: "a bill is due"}, at(9)},
		{Message{Kind: KindUpdates, Title: "Later"}, at(18)},
	} {
		if err := KeepForSummary(root, m.m, m.at); err != nil {
			t.Fatal(err)
		}
	}
	if kept, _ := os.ReadFile(filepath.Join(root, "data", "alerts-summary.json")); strings.Contains(string(kept), "$12") {
		t.Errorf("an amount in the file: %s", kept)
	}
	if got := SummaryDue(root, Prefs{}, at(17)); got != nil {
		t.Errorf("before its hour: %+v", got)
	}
	if got := SummaryDue(root, Prefs{PausedUntil: at(20)}, at(18)); got != nil {
		t.Errorf("while paused: %+v", got)
	}
	due := SummaryDue(root, Prefs{}, at(18))
	all := func(Kind) bool { return true }
	m, ok := Summary(due, all)
	if !ok || m.Title != "Your daily summary: 2 alerts" || m.Body != "Apps updated tonight: Updated: Komga\nA bill is due" {
		t.Errorf("the summary: %+v", m)
	}
	if got := SummaryDue(root, Prefs{}, at(19)); got != nil {
		t.Errorf("twice: %+v", got)
	}
	if got := SummaryDue(root, Prefs{}, at(18).AddDate(0, 0, 1)); len(got) != 1 {
		t.Errorf("the next day: %+v", got)
	}
	if _, ok := Summary(due, func(Kind) bool { return false }); ok {
		t.Error("a summary of nothing")
	}
	many := make([]Waiting, summaryShown+3)
	for i := range many {
		many[i].Line = "One"
	}
	if m, _ := Summary(many, all); !strings.HasSuffix(m.Body, "\nand 3 more") {
		t.Errorf("a long one: %q", m.Body)
	}
}
