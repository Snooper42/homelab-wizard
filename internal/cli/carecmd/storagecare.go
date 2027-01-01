package carecmd

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/storage"
)

// Storage protections (the owner, Dec 2: the Mac and the media drive both
// at 10% free, and nothing said): a heads-up when a disk is getting full,
// with what grew; the homelab's own leftovers cleared every week
// (selfclean.go); and what grew in the Sunday summary. Each has its switch
// in Settings › Storage.

// GrowthMeasures are the sizes the homelab already has: each app's folder,
// as the nightly backup just measured it, then each library (Library's own
// measure, again when older than six days) and the photos, downloads and
// backups folders (diskspace.Folders).
func (h *Cmd) GrowthMeasures(rec storage.Record, env map[string]string, now time.Time) []diskspace.Measure {
	var out []diskspace.Measure
	dir := appdata.Dir(h.Root)
	for _, f := range rec.Apps {
		out = append(out, diskspace.Measure{Name: h.AppName(f.App), Kind: "app", Path: filepath.Join(dir, f.App), Bytes: f.Bytes})
	}
	home, _ := os.UserHomeDir()
	return append(out, diskspace.Folders(env, h.Root, home, now, false)...)
}

// RecordGrowth keeps tonight's sizes, for what grew this week.
func (h *Cmd) RecordGrowth(rec storage.Record, now time.Time) {
	if err := diskspace.RecordGrowth(diskspace.GrowthPath(h.Root), now, h.GrowthMeasures(rec, h.EnvMap(), now)); err != nil {
		h.UI.Warn("recording what each folder takes: %v", err)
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

// AlertFilling tells the phone, once, of each disk that started getting
// full (diskspace.StepFilling). Run while the engine is up, so ntfy is
// there to take it: a run without is not counted as said.
func (h *Cmd) AlertFilling(ctx context.Context, vols []diskspace.Volume, env map[string]string) {
	pct := diskspace.WarnPercent(env)
	started, err := diskspace.StepFilling(diskspace.FillingPath(h.Root), vols, pct)
	if err != nil {
		h.UI.Warn("could not note which disks are getting full: %v", err)
	}
	grew := diskspace.Grown(diskspace.LoadGrowth(diskspace.GrowthPath(h.Root)))
	for _, v := range started {
		title, body := fillingWords(v, h.Host.Machine, grew)
		h.UI.Warn("%s: %s", title, body)
		h.Alert(ctx, "tunnel-watchdog", notify.Message{
			Kind:  notify.KindDrives,
			Title: "Homelab: " + title,
			Body:  body,
			Tags:  []string{"floppy_disk"},
		})
	}
}
