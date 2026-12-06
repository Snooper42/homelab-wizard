package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// mediaStatus is Tidy Up at a glance, without Python: the record, the lock,
// and each library's folder.
func (h *homelab) mediaStatus(ctx context.Context, args []string) error {
	env := h.envMap()
	home := homeDir()
	lock, running := media.ReadLock(h.root)
	type lib struct {
		Kind   string `json:"kind"`
		Folder string `json:"folder"`
		Found  bool   `json:"found"`
	}
	var libs []lib
	for _, k := range media.Kinds {
		p := media.Library(env, home, k)
		_, err := os.Stat(p)
		libs = append(libs, lib{k, p, err == nil})
	}
	out := map[string]any{"libraries": libs, "record": media.LoadRecord(h.root), "inbox": media.InboxFolders(env, home),
		"tools": media.ToolsDir(h.root), "reports": media.ReportsDir(h.root)}
	if running {
		out["lock"] = lock
	} else if lock.PID > 0 {
		out["stale"] = lock
	}
	if h.ui.JSON || slices.Contains(args, "--json") {
		data, _ := json.Marshal(out)
		fmt.Fprintln(h.ui.Out, string(data))
		return nil
	}
	u := h.ui
	u.Title("Library")
	for _, l := range libs {
		state := u.Green("found")
		if !l.Found {
			state = u.Yellow("not found (drive unplugged?)")
		}
		u.Printf("  %-11s %s  %s\n", l.Kind, l.Folder, state)
	}
	if running {
		u.Printf("\n  Running: %s %s since %s\n", lock.Kind, lock.Action, lock.Start.Local().Format("15:04"))
	} else if lock.PID > 0 {
		u.Warn("%s %s stopped part-way; run it again to carry on", lock.Kind, lock.Action)
	}
	rec := media.LoadRecord(h.root)
	if n := len(rec.Activity); n > 0 {
		u.Printf("\n  Recent:\n")
		for _, a := range rec.Activity[max(0, n-8):] {
			u.Printf("    %s  %s%s\n", a.At.Local().Format("Jan 2 15:04"), a.Text, u.Dim(prefix(" · ", a.Said())))
		}
	}
	return nil
}

func prefix(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}

// mediaPreflight lists what Tidy Up needs and how this machine stands.
func (h *homelab) mediaPreflight(ctx context.Context, args []string) error {
	p := mediaProbe()
	p.Runtime = func(ctx context.Context) error {
		c, err := h.docker(ctx)
		if err != nil {
			return err
		}
		_, err = c.Info(ctx)
		return err
	}
	checks := media.Preflight(ctx, p, h.envMap(), homeDir())
	if h.ui.JSON || slices.Contains(args, "--json") {
		data, _ := json.Marshal(checks)
		fmt.Fprintln(h.ui.Out, string(data))
		return nil
	}
	h.ui.Title("Library: this machine")
	for _, c := range checks {
		if c.OK {
			h.ui.OK("%s: %s", c.Name, c.Note)
		} else {
			h.ui.Warn("%s: %s. %s", c.Name, c.Note, c.Fix)
		}
	}
	return nil
}
