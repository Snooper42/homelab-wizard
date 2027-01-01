package appscmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// wire connects the running apps to each other (internal/wiring).

// WireWait is how long Connect apps waits for an app's API to answer, as
// wiring's own (3 minutes); a test of links to apps that aren't there sets
// it short, so they fail at once rather than at a deadline.
var WireWait = 3 * time.Minute

func (h *Cmd) Wire(ctx context.Context, args []string) error {
	fs := cli.NewFlags("wire")
	apply := cli.ApplyFlag(fs)
	jfUser := fs.String("jellyfin-user", "", "")
	qbitPw := fs.Bool("qbit-password", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	// Only the fix (Connect apps' "Give qBittorrent the password in
	// Settings"): the app connects again on its own afterwards.
	if *qbitPw {
		return h.qbitPassword(ctx)
	}
	// Asked before anything else, so a missing terminal fails at once.
	admin, err := h.JellyfinAdmin(*jfUser)
	if err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	w := wiring.New(h.Catalog, containers, h.EnvMap(), home)
	w.Wait, w.Docker, w.Stopped = WireWait, client, stopped.Path(h.Root)
	w.JellyfinAdmin, w.Log = admin, h.EndOfLog(client)
	u := h.UI
	plan := w.Plan()
	if u.JSON {
		cli.Emit(u, "wiring", plan)
	} else if len(plan) == 0 {
		u.Println("Nothing to connect: none of Prowlarr, Sonarr, Radarr, Lidarr, qBittorrent, Seerr, SeerrNG, or Bazarr is running.")
		return nil
	} else {
		u.Title("Connect apps")
		for _, l := range plan {
			u.Info("%s", l.Text)
		}
	}
	if len(plan) == 0 {
		return nil
	}
	if err := h.GoAhead(*apply, "\nConnect them?"); err != nil {
		return err
	}
	if !u.JSON {
		u.Println()
	}
	failed := 0
	var fixes []string
	show := func(again bool) func(wiring.Link) {
		return func(l wiring.Link) {
			if l.State == "failed" {
				failed++
			}
			if l.Fix != "" && !slices.Contains(fixes, l.Fix) {
				fixes = append(fixes, l.Fix)
			}
			if u.JSON {
				cli.Emit(u, "link", l)
				return
			}
			if again && l.State == "already" {
				return // the second run shows only what it changed
			}
			switch l.State {
			case "done", "already":
				u.OK("%s%s", l.Text, u.Dim(map[string]string{"done": "", "already": " (already)"}[l.State]))
			case "manual":
				u.Warn("%s", l.Text)
			default:
				u.Fail("%s: %s", l.Text, l.Detail)
				return
			}
			if l.Detail != "" {
				u.Printf("    %s\n", u.Dim(l.Detail))
			}
		}
	}
	w.Apply(ctx, show(false))
	if len(fixes) > 0 && !u.JSON {
		again := false
		for _, fix := range fixes {
			ok, admin, err := h.OfferWireFix(fix)
			if err != nil {
				return err
			}
			if admin != nil {
				w.JellyfinAdmin = admin
			}
			again = again || ok
		}
		if again {
			w.Env = h.EnvMap()
			u.Println()
			w.Apply(ctx, show(true))
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d link(s) failed", failed)
	}
	return nil
}

// JellyfinAdmin asks for the Jellyfin password of user, for Seerr's or
// SeerrNG's first sign-in: in a terminal, hidden where it can be, never from a flag or the
// environment (shell history, process lists). Wiring uses it once and keeps
// it nowhere. No user, nothing asked.
func (h *Cmd) JellyfinAdmin(user string) (*wiring.JellyfinAdmin, error) {
	if user == "" {
		return nil, nil
	}
	if !h.UI.Interactive {
		return nil, errors.New("--jellyfin-user asks for the password: run homelab wire in a terminal")
	}
	hidden := backupcmd.Echo(false)
	prompt := "Jellyfin password for " + user + " (used once to set up requests, not kept):"
	if !hidden {
		prompt += " (it shows as you type)"
	}
	p, err := h.UI.Ask(prompt)
	if hidden {
		backupcmd.Echo(true)
		h.UI.Printf("\n")
	}
	if err != nil {
		return nil, err
	}
	return &wiring.JellyfinAdmin{User: user, Password: p}, nil
}

// OfferWireFix offers a link's one-click fix in a terminal (wiring.Link.Fix)
// and makes it on a yes, saying whether to connect again (and, for Seerr's
// sign-in, with which Jellyfin administrator). Without a terminal it says
// where the fix is instead.
func (h *Cmd) OfferWireFix(fix string) (bool, *wiring.JellyfinAdmin, error) {
	u := h.UI
	switch fix {
	case wiring.FixInboxArrive:
		if !u.Interactive {
			u.Printf("\n%s\n", u.Dim("To hand them over, let Library file downloads as they arrive (Library › Folders and when…), then connect again."))
			return false, nil, nil
		}
		u.Println()
		if !u.Confirm("Let Library file downloads as they arrive, and hand them over to it?", true) {
			return false, nil, nil
		}
		if err := h.SetEnv("TIDY_INBOX_WHEN", "arrive"); err != nil {
			return false, nil, err
		}
		u.OK("Library files downloads as they arrive")
		return true, nil, nil
	case wiring.FixQbitPassword:
		if !u.Interactive {
			u.Printf("\n%s\n", u.Dim("To give qBittorrent the password in Settings, run homelab wire --qbit-password, then connect again."))
			return false, nil, nil
		}
		u.Println()
		if !u.Confirm("Give qBittorrent the password in Settings? It stops for a moment.", true) {
			return false, nil, nil
		}
		return true, nil, h.qbitPassword(context.Background())
	case wiring.FixSeerrSignIn:
		if !u.Interactive {
			u.Printf("\n%s\n", u.Dim("To set up requests, run homelab wire --jellyfin-user NAME in a terminal, or use Connect apps in the app."))
			return false, nil, nil
		}
		u.Println()
		if !u.Confirm("Sign the request page in to Jellyfin now?", true) {
			return false, nil, nil
		}
		name, err := u.Ask("A Jellyfin administrator's name:")
		if err != nil || name == "" {
			return false, nil, err
		}
		admin, err := h.JellyfinAdmin(name)
		return admin != nil, admin, err
	}
	return false, nil, nil
}
