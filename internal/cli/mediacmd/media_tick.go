package mediacmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/romm"
)

// Tidy Up's timetable, run by the agent every minute.
const (
	scrubHour    = 3 // the nightly scrubber, daily at 03:00
	collectEvery = 5 * time.Minute
	// Audiobookshelf's podcasts are looked at every half hour: a missing
	// episode is asked for soon after it comes out, and a podcast whose
	// auto-download Audiobookshelf turned off is put back the same day.
	podcastsEvery = 30 * time.Minute
	// Games are looked over once a day (the scan moves nothing), so Library says what there is to file by itself.
	gamesEvery = 24 * time.Hour
	// guardFor is how long, once a day after the scrubber, songs are read for damage (media.GuardMusic).
	guardFor = 10 * time.Minute
)

// mediaTick is the agent's minute for Tidy Up: the inbox when Downloads
// changed, Tdarr's finished work every few minutes, the scrubber daily at
// 03:00, and Duplicati resumed after a job that crashed. Nothing while a
// job holds the lock.
func (h *Cmd) mediaTick(ctx context.Context, engine func(ctx context.Context, kind, action string, args []string) error) error {
	env := h.EnvMap()
	if off(env["TIDY_UP"]) || !core.SectionOn(env, core.ShowLibraryKey) {
		return nil
	}
	if media.Held(h.Root) {
		return nil
	}
	h.resumeDuplicati(ctx)
	rec := media.LoadRecord(h.Root)
	now := TickNow()
	home := HomeDir()
	var errs []error
	if !off(env["TIDY_INBOX"]) {
		sig := media.InboxSignature(media.InboxFolders(env, home), now, media.AppFolders(env, home)...)
		before := rec.Last["inbox"]["scan"].At
		if inboxDue(env["TIDY_INBOX_WHEN"], sig != rec.InboxSeen && !rec.InboxResting(sig, now), now, before) {
			if err := engine(ctx, "inbox", "scan", []string{"--apply"}); err != nil && !errors.Is(err, media.ErrBusy) {
				errs = append(errs, err)
			}
			rec = media.LoadRecord(h.Root)
			if last := rec.Last["inbox"]["scan"]; !last.At.Equal(before) { // it ran
				rec.InboxSwept(sig, !last.OK || len(anyList(last.Result["waiting"])) > 0)
				_ = rec.Save(h.Root)
			}
		}
	}
	for _, kind := range []string{"movies", "tv"} {
		if media.HasTdarrWork(home, kind) && now.Sub(rec.Last[kind]["collect"].At) >= collectEvery {
			if err := engine(ctx, kind, "collect", nil); err != nil && !errors.Is(err, media.ErrBusy) {
				errs = append(errs, err)
			}
		}
	}
	if podcastsDue(env, now, rec.Last["podcasts"]["tend"].At) {
		if err := engine(ctx, "podcasts", "tend", nil); err != nil && !errors.Is(err, media.ErrBusy) {
			errs = append(errs, err)
		}
	}
	if gamesDue(media.Library(env, home, "games"), now, rec.Last["games"]) {
		if err := engine(ctx, "games", "scan", nil); err != nil && !errors.Is(err, media.ErrBusy) {
			errs = append(errs, err)
		}
	}
	for _, kind := range []string{"movies", "tv", "books"} {
		if genresDue(kind, media.Library(env, home, kind), now, rec.Last[kind]["genre-counts"].At) {
			if err := engine(ctx, kind, "genre-counts", nil); err != nil && !errors.Is(err, media.ErrBusy) {
				errs = append(errs, err)
			}
		}
	}
	_ = romm.Look(ctx, h.Root, env) // what it was owed while it was stopped, or scanning
	h.restTdarr(ctx, env, home, now)
	h.rescueStalled(ctx, env, now) // before the rest: a rescued download is no longer pending
	h.mediaHealth(ctx, env, now)   // while they are up: a resting app says nothing
	h.mediaDrive(ctx, env, now)
	h.restArr(ctx, env, now)
	if !off(env["TIDY_SCRUB"]) && scrubDue(now, rec.LastScrub) {
		if err := engine(ctx, "scrubber", "scan", []string{"--apply"}); err != nil && !errors.Is(err, media.ErrBusy) {
			errs = append(errs, err)
		}
	}
	if scrubDue(now, media.GuardLast(h.Root)) && !media.Held(h.Root) {
		if err := media.GuardMusic(ctx, h.Root, media.Library(env, home, "music"), now, guardFor, func() bool { return media.Held(h.Root) }); err != nil {
			errs = append(errs, err)
		}
	}
	if st := library.LoadFix(h.Root); fixDue(st, now) && !media.Held(h.Root) {
		st.Began = now.UTC()
		if err := st.Save(h.Root); err != nil {
			errs = append(errs, err)
		} else if err := FixByItself(h); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// TickNow is the clock the minute reads: a test sets the hour, as some work waits for 03:00.
var TickNow = time.Now

// FixByItself starts homelab media fix --new as a process of its own, as it can take longer than the agent's minute;
// tests replace it.
var FixByItself = func(h *Cmd) error { return h.mediaBackground("fix", "--new", nil) }

// fixDue: what arrived is set right once a day after 03:00, and a Fix all that was cut off carries on, tried again
// hourly while it can't. Nothing by itself before Library was first checked.
func fixDue(st library.FixState, now time.Time) bool {
	if st.Looked.IsZero() || st.Running() != "" {
		return false
	}
	return st.Open && now.Sub(st.Began) >= time.Hour || scrubDue(now, st.Began)
}

// mediaRoom is the watchdog's levels for the media drive, for Library's
// engines: its getting-full percent (DISK_WARN_PERCENT), and whether the
// disk runway has it full within diskspace.RunwayWarnDays. While either
// holds, Library empties its own trash on the drive, oldest day first.
func mediaRoom(root, home string, env map[string]string, now time.Time) media.Room {
	room := media.Room{Percent: diskspace.WarnPercent(env)}
	hist := diskspace.LoadHistory(diskspace.HistoryPath(root))
	for _, v := range diskspace.Check(diskspace.Locations(root, home, env)) {
		if !slices.Contains(v.Names, "media") {
			continue
		}
		if days, _, ok := diskspace.Runway(hist[v.Names[0]], now); ok && days <= diskspace.RunwayWarnDays {
			room.Filling = true
		}
	}
	return room
}

// podcastsDue: Audiobookshelf has an API key here (without one Library
// can't read its podcasts), and the last look was half an hour ago.
func podcastsDue(env map[string]string, now, last time.Time) bool {
	return strings.TrimSpace(env["AUDIOBOOKSHELF_API_KEY"]) != "" && now.Sub(last) >= podcastsEvery
}

// gamesDue: a day since Games was last read (a filing and its Undo read it too), and RomM's
// games are there. A drive that's away is left alone until it's back.
func gamesDue(folder string, now time.Time, last map[string]media.Run) bool {
	for action, r := range last {
		if action != "bios" && now.Sub(r.At) < gamesEvery {
			return false
		}
	}
	fi, err := os.Stat(filepath.Join(folder, "roms"))
	return err == nil && fi.IsDir()
}

// genresDue: the genres Library's lists are narrowed by are read once at first, then nightly, so what
// arrived has its own the next day with nothing to press. A drive that's away waits, as does a books
// folder Calibre doesn't keep.
func genresDue(kind, folder string, now, last time.Time) bool {
	if !last.IsZero() && !scrubDue(now, last) {
		return false
	}
	if kind == "books" {
		fi, err := os.Stat(filepath.Join(folder, "metadata.db"))
		return err == nil && fi.Mode().IsRegular()
	}
	in, err := os.ReadDir(folder)
	return err == nil && slices.ContainsFunc(in, func(e os.DirEntry) bool { return !strings.HasPrefix(e.Name(), ".") })
}

// inboxDue is whether the agent sweeps the watched folders now, by
// TIDY_INBOX_WHEN: "daily" once after 03:00 (beside the nightly scrubber),
// "manual" never (Tidy up now does), else as things arrive: when the
// folders changed since the last sweep that left nothing waiting.
func inboxDue(when string, changed bool, now, last time.Time) bool {
	switch strings.ToLower(strings.TrimSpace(when)) {
	case "manual":
		return false
	case "daily":
		return scrubDue(now, last)
	}
	return changed
}

// scrubDue: 03:00 has passed today and the scrubber hasn't run since.
func scrubDue(now, last time.Time) bool {
	at := time.Date(now.Year(), now.Month(), now.Day(), scrubHour, 0, 0, 0, now.Location())
	return !now.Before(at) && last.Before(at)
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}
