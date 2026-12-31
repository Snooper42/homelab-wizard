package wiring

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Radarr and Sonarr rest while nobody uses them (mediacmd's restArr). What was looked for, and how often, is kept
// through it, and they stay up while a look can still find something.

const (
	keepUnread = 7 * 24 * time.Hour // what an app was missing is kept this long after it was last asked
	seekFor    = 30 * time.Minute   // a round says so again well within this; with none, they may rest
	sentFor    = 3 * time.Hour      // the copies sent for a title keep the apps up no longer than this, once a day
)

// appOf is the app a title's key is of.
func appOf(key string) string {
	if strings.HasPrefix(key, "film-") {
		return "radarr"
	}
	return "sonarr"
}

// unread is whether an app didn't say this round what's missing, as it rests or was stopped, but did lately.
func (b *Best) unread(app string, now time.Time) bool {
	at, ok := b.Read[app]
	return ok && !at.Equal(now) && now.Sub(at) < keepUnread
}

// Seeks is whether a look soon can still find something that is missing: Radarr and Sonarr stay up for it.
func (b Best) Seeks(now time.Time) bool { return b.On && now.Sub(b.Seeking) < seekFor }

// seek notes whether a look soon can still find any of what's wanted. client has 0 for an app nothing is sent from.
func (b *Best) seek(want []wanted, client map[string]int, now time.Time) {
	b.Seeking = time.Time{}
	for _, t := range want {
		if n, asked := client[t.app]; asked && n == 0 {
			continue
		}
		if b.Titles[t.key].hopeful(now) {
			b.Seeking = now
			return
		}
	}
}

// note keeps what each title lacks. One with something new, as an episode that just aired, is looked for from the first
// look again: what was missing before may be what nobody has.
func (b *Best) note(want []wanted) {
	for _, t := range want {
		try, ids := b.Titles[t.key], slices.Sorted(maps.Keys(t.ids))
		if slices.Equal(ids, try.Missing) {
			continue
		}
		if len(try.Missing) > 0 {
			try.Since = time.Time{}
			if len(try.Sent) == 0 && slices.ContainsFunc(ids, func(id int) bool { return !slices.Contains(try.Missing, id) }) {
				try.Looks, try.Next = 0, time.Time{}
			}
		}
		try.App, try.Name, try.Season, try.Missing = t.app, t.name, t.season, ids
		b.Titles[t.key] = try
	}
}

// hopeful is whether a title's next look is worth staying up for. The first few are, and any after a copy was sent, or
// with another to try. After that it waits hours, or for a site or TorBox to come back, and the night's look will do:
// one that nobody has never keeps the apps up for good, nor does one whose copy is stuck on its way (sentFor).
func (t BestTry) hopeful(now time.Time) bool {
	long := !t.Since.IsZero() && now.Sub(t.Since) >= sentFor
	switch {
	case t.More:
		return !long
	case t.Never >= neverMax || t.Turned >= neverMax:
		return false
	case len(t.Sent) > 0:
		return !long
	case t.Looks < failedLooks:
		return true
	}
	return !t.Next.After(now) && (t.Why == WhyNone || t.Why == WhyNotReady)
}

// WaitUntil has what Status says of a title's next look be when the resting apps wake: none comes before.
func (b *Best) WaitUntil(wake time.Time) {
	for k, t := range b.Titles {
		if len(t.Sent) == 0 && t.Next.Before(wake) {
			t.Next = wake
			b.Titles[k] = t
		}
	}
}
