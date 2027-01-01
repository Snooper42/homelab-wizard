package carecmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// Updates shows, pauses, or resumes nightly image updates, and shows
// what updating an app brings.
func (h *Cmd) Updates(ctx context.Context, args []string) error {
	fs := cli.NewFlags("updates")
	apply := cli.ApplyFlag(fs)
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	action := "status"
	if len(rest) > 0 {
		action = rest[0]
	}
	u := h.UI
	show := func(s updates.State) {
		switch {
		case u.JSON:
			cli.Emit(u, "updates", s)
		case s.Paused:
			u.Printf("Nightly updates are paused (homelab updates resume).\n")
		default:
			u.Printf("Nightly updates run %s.\n", s.Schedule)
		}
		if held := updates.Held(h.EnvMap()); len(held) > 0 && !u.JSON {
			u.Printf("Held (not updated): %s (homelab updates release <app>).\n", strings.Join(held, ", "))
		}
		if days := updates.LoadDays(updates.DaysPath(h.Root)); len(days) > 0 && !u.JSON {
			var on []string
			for _, a := range h.Catalog.Apps {
				if d, ok := days[a.ID]; ok {
					on = append(on, a.Name()+" on "+updates.DaysText(d))
				}
			}
			u.Printf("On their own days: %s (homelab updates days <app> every).\n", strings.Join(on, ", "))
		}
	}
	switch action {
	case "status":
		show(updates.Get(h.EnvMap()))
		return nil
	case "pause", "resume":
		paused := action == "pause"
		question := "Pause the nightly updates until they are resumed?"
		if !paused {
			question = "Run the nightly updates again?"
		}
		if err := h.GoAhead(*apply, question); err != nil {
			return err
		}
		s, err := updates.SetPaused(h.EnvFile, paused)
		if err != nil {
			return err
		}
		show(s)
		return nil
	case "notes":
		if len(rest) != 2 {
			return fmt.Errorf("usage: homelab updates notes <app>")
		}
		return h.ReleaseNotes(ctx, rest[1])
	case "hold", "release":
		if len(rest) != 2 {
			return fmt.Errorf("usage: homelab updates %s <app>", action)
		}
		a, ok := h.Catalog.Get(rest[1])
		if !ok || a.Native() != nil {
			return fmt.Errorf("unknown container app %q", rest[1])
		}
		if err := h.Backup().HoldUpdates(a.ID, action == "hold"); err != nil {
			return err
		}
		// Who turned them off is told apart from an update that didn't start (BackAfterFailedUp).
		h.Record("settings", a.ID, h.Who(), map[bool]string{true: history.UpdatesOff, false: history.UpdatesOn}[action == "hold"])
		if action == "hold" {
			u.OK("%s is left out of nightly updates (homelab updates release %s)", a.Name(), a.ID)
		} else {
			u.OK("%s is updated nightly again", a.Name())
		}
		return nil
	case "days":
		// homelab updates days immich sun: the nightly update takes Immich
		// on Sundays only; every puts it back to every night.
		if len(rest) < 2 {
			return fmt.Errorf("usage: homelab updates days <app> [sun|sat+sun|weekend|every]")
		}
		a, ok := h.Catalog.Get(rest[1])
		if !ok || a.Native() != nil {
			return fmt.Errorf("unknown container app %q", rest[1])
		}
		if len(rest) == 2 {
			u.Printf("%s is updated %s.\n", a.Name(), onDays(updates.LoadDays(updates.DaysPath(h.Root))[a.ID]))
			return nil
		}
		days, err := updates.ParseDays(strings.Join(rest[2:], " "))
		if err != nil {
			return err
		}
		if err := updates.SaveDays(updates.DaysPath(h.Root), a.ID, days); err != nil {
			return err
		}
		u.OK("%s is updated %s", a.Name(), onDays(days))
		return nil
	}
	return fmt.Errorf("unknown updates command %q (status, pause, resume, notes, hold, release, days)", action)
}

// onDays says when the nightly update takes an app: "every night", or "by
// the nightly update on Sundays only".
func onDays(days []time.Weekday) string {
	if len(days) == 0 {
		return "every night"
	}
	return "by the nightly update on " + updates.DaysText(days) + " only"
}
