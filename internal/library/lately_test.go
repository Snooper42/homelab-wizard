package library

import (
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Home's Lately: what happened by itself or from another device in the last
// day, each thing once, the updates in one line, and gone after the day.
func TestLatelyIsTheLastDaysNews(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	ago := func(h float64) time.Time { return now.Add(-time.Duration(h * float64(time.Hour))) }
	done := []history.Entry{
		{At: ago(1), Kind: "heal", Who: history.Watchdog, Text: "Restarted Navidrome: it had lost its drive"},
		{At: ago(2), Kind: "heal", Who: history.Watchdog, Text: "Restarted Navidrome: it stopped answering"},
		{At: ago(3), Kind: "restart", Who: history.ThisComputer, Text: "Restarted Immich"},
		{At: ago(4), Kind: "stop", Who: "A phone", Text: "Stopped Mealie"},
		{At: ago(5), Kind: "settings", Who: "A phone", Text: "Changed settings: QUIET_HOURS"},
		{At: ago(5), Kind: "finances", Who: "A phone", Text: "Changed the Finances plan"},
		{At: ago(5), Kind: "copy", Who: "A phone", Text: "Immich's password copied on A phone"},
		{At: ago(8), Kind: "update", Who: history.Nightly, Text: "Updated Immich"},
		{At: ago(8.1), Kind: "update", Who: history.Nightly, Text: "Updated Gitea"},
		{At: ago(25), Kind: "heal", Who: history.Watchdog, Text: "Restarted Komga: it stopped answering"},
	}
	library := []media.Activity{
		{At: ago(30), Kind: "movies", Text: "Movies shrunk"},
		{At: ago(6), Kind: "music", Text: "Songs filed", Sub: "4 songs"},
	}
	got := latelyDone(done, library, now)
	want := []LatelyDone{
		{At: ago(1), Text: "Restarted Navidrome", More: "it had lost its drive"},
		{At: ago(4), Text: "Stopped Mealie"},
		{At: ago(6), Text: "Songs filed", More: "4 songs"},
		{At: ago(8), Text: "Updated 2 apps", More: "Gitea, Immich"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if one := latelyDone(done[7:8], nil, now); len(one) != 1 || one[0].Text != "Updated Immich" {
		t.Fatalf("one update names its app: %+v", one)
	}
	if none := latelyDone(done[9:], library[:1], now); none == nil || len(none) != 0 {
		t.Fatalf("a day later there is nothing, as a list: %+v", none)
	}
	var many []history.Entry
	for i := range 9 {
		many = append(many, history.Entry{At: ago(float64(i)), Kind: "heal", Text: "Restarted app " + string(rune('a'+i))})
	}
	if got := latelyDone(many, nil, now); len(got) != latelyMost || got[0].Text != "Restarted app a" {
		t.Fatalf("the newest few: %+v", got)
	}
}

// Nothing kept yet, and nothing running: lists, not nulls, and no error.
func TestLatelyOnANewHomelab(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, err := ReadLately(t.TempDir(), time.Now())
	if err != nil || got.Running.Lock != nil || got.Shrinking == nil || got.Done == nil || len(got.Done)+len(got.Shrinking) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}
