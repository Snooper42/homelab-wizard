package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/storage"
)

// Storage protections (the owner, Dec 2: the Mac and the media drive both
// at 10% free, and nothing said): a heads-up when a disk is getting full,
// with what grew; the homelab's own leftovers cleared every week
// (selfclean.go); and what grew in the Sunday summary. Each has its switch
// in Settings › Storage.

// growthKey is the Sunday summary's switch for what grew; anything but
// false is on.
const growthKey = "DIGEST_GROWTH"

// libraryNames are Library's libraries as people say them.
var libraryNames = map[string]string{"music": "Music", "books": "Books", "movies": "Movies", "tv": "TV", "audiobooks": "Audiobooks"}

// libraryMeasureAge is how old Library's own measure of a library may be
// for the nightly reading; an older one is measured again (Library
// measures when its screen is open, which may not be every week).
const libraryMeasureAge = 6 * 24 * time.Hour

// growthMeasures are the sizes the homelab already has: each app's folder,
// as the nightly backup just measured it, and each library, as Library
// last measured it (again, when that is older than six days).
func (h *homelab) growthMeasures(rec storage.Record, env map[string]string, now time.Time) []diskspace.Measure {
	var out []diskspace.Measure
	dir := appdata.Dir(h.root)
	for _, f := range rec.Apps {
		out = append(out, diskspace.Measure{Name: h.appName(f.App), Path: filepath.Join(dir, f.App), Bytes: f.Bytes})
	}
	home, _ := os.UserHomeDir()
	sizes := media.LoadSizes(home)
	for _, kind := range media.Kinds {
		folder := media.Library(env, home, kind)
		if fi, err := os.Stat(folder); err != nil || !fi.IsDir() {
			continue // not set up, or its drive unplugged
		}
		n := sizes[kind].Bytes
		if s, ok := sizes[kind]; !ok || now.Sub(s.At) > libraryMeasureAge {
			m, err := media.MeasureFolder(folder)
			if err != nil {
				continue
			}
			n = m
		}
		out = append(out, diskspace.Measure{Name: libraryNames[kind], Path: folder, Bytes: n})
	}
	return out
}

// recordGrowth keeps tonight's sizes, for what grew this week.
func (h *homelab) recordGrowth(rec storage.Record, now time.Time) {
	if err := diskspace.RecordGrowth(diskspace.GrowthPath(h.root), now, h.growthMeasures(rec, h.envMap(), now)); err != nil {
		h.ui.Warn("recording what each folder takes: %v", err)
	}
}

// fillingWords are what Home and the alert say of a disk getting full:
// "the Media drive is getting full", and "97 GB free of 931 GB (10%). Grew
// most this week: TV +12 GB, Music +3.0 GB."
func fillingWords(v diskspace.Volume, machine string, grew []diskspace.Measure) (title, body string) {
	title = v.Named(machine) + " is getting full"
	body = v.Describe() + "."
	if w := diskspace.GrowthWords(diskspace.OnDisk(grew, v), 3); w != "" {
		body += " Grew most this week: " + w + "."
	}
	return title, body
}

// alertFilling tells the phone, once, of each disk that started getting
// full (diskspace.StepFilling). Run while the engine is up, so ntfy is
// there to take it: a run without is not counted as said.
func (h *homelab) alertFilling(ctx context.Context, vols []diskspace.Volume, env map[string]string) {
	pct := diskspace.WarnPercent(env)
	started, err := diskspace.StepFilling(diskspace.FillingPath(h.root), vols, pct)
	if err != nil {
		h.ui.Warn("could not note which disks are getting full: %v", err)
	}
	grew := diskspace.Grown(diskspace.LoadGrowth(diskspace.GrowthPath(h.root)))
	for _, v := range started {
		title, body := fillingWords(v, h.host.Machine, grew)
		h.ui.Warn("%s: %s", title, body)
		h.alert(ctx, "tunnel-watchdog", notify.Message{
			Title: "Homelab: " + title,
			Body:  body + fmt.Sprintf(" Said once, at %d%% free; Settings › Storage changes when.", pct),
			Tags:  []string{"floppy_disk"},
		})
	}
}
