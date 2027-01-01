package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docs"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

// mirrorMethods are the desktop app's methods the web page didn't need and the mirror does
// (Homelab Wizard on another computer: companion.OnTheMirror), each as the computer's own.
func (h *Cmd) mirrorMethods() map[string]companion.Method {
	root := h.Root
	read := func(fn func(ctx context.Context, args []json.RawMessage) (any, error)) companion.Method {
		return companion.Method{Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			v, err := fn(ctx, args)
			return v, nil, err
		}}
	}
	return map[string]companion.Method{
		// An app's note before it's installed (Home › Add an app), as App.AppGuide.
		"AppGuide": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			c, err := core.Catalog(root)
			if err != nil {
				return docs.Guide{}, err
			}
			return docs.ReadGuide(root, c, id)
		}),
		// The DNS each device uses, as App.HomeDNS: it names the household's devices and their
		// addresses, so over https only and never to a wall screen.
		"HomeDNS": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			v, err := core.HomeDNS(ctx, root)
			return v, nil, err
		}},
		// Whether AdGuard Home blocks ads now, and a pause that ends by itself, as App.AdBlocking and
		// App.PauseAdBlocking: for the whole house, so from a device that may make changes, over https, and never
		// from a household member's or a wall screen.
		"AdBlocking": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return core.AdBlocking(ctx, root), nil, nil
		}},
		"PauseAdBlocking": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var minutes *int
			if len(args) < 1 || json.Unmarshal(args[0], &minutes) != nil || minutes == nil {
				return nil, nil, errors.New("PauseAdBlocking takes how many minutes, or 0 to turn it on")
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			b, err := core.PauseAdBlocking(ctx, root, *minutes)
			if err != nil {
				return nil, nil, err
			}
			h.Record("settings", cli.AdguardID, cli.WhoAsked(ctx), core.AdBlockingWords(*minutes))
			return b, nil, nil
		}},
		// How many play something from an app now, as App.Playing: a count, never who or what.
		"Playing": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &id)
			}
			return core.Playing(ctx, root, id), nil, nil
		}},
		// The Obsidian vaults on Syncthing's and CouchDB's pages, as App.Notes: to read only.
		// They name the household's devices and notes, so over https only.
		"Notes": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			v, err := companion.ReadNotes(ctx, root)
			return v, nil, err
		}},
		// This week's summary, as App.Weekly; its money only to a device that may see Finances,
		// over https (as Finances themselves).
		"Weekly": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			d, _ := companion.Caller(ctx)
			title, body, problems := h.Weekly(ctx, companion.FinancesAllow(d.Finances, companion.FinancesView))
			if title == "" && body == "" {
				return nil, nil, errors.New("the weekly summary was empty")
			}
			return phoneWeekly{Title: title, Body: body, Problems: problems}, nil, nil
		}},
		// A manual Setup step ticked done (or not), and the checklist checked again, as App.MarkSetupDone.
		"MarkSetupDone": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			var done bool
			if len(args) < 2 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], &done) != nil {
				return nil, nil, errors.New("which step, and whether it's done")
			}
			if err := setup.MarkDone(root, id, done); err != nil {
				return nil, nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return PhoneSetup(core.Setup(ctx, root)), nil, nil
		}},
		// An optional Setup step marked not needed (or needed again), and the checklist checked again, as App.SkipSetupStep.
		"SkipSetupStep": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			var skip bool
			if len(args) < 2 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], &skip) != nil {
				return nil, nil, errors.New("which step, and whether it's needed")
			}
			if err := setup.Skip(root, id, skip); err != nil {
				return nil, nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return PhoneSetup(core.Setup(ctx, root)), nil, nil
		}},
		// The background agent started again (homelab resume), as App.StartAgent; it waits its turn.
		"StartAgent": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			lines, err := h.runSelfFor(ctx, 2*time.Minute, "resume")
			return nil, lines, err
		}},
	}
}

// phoneWeekly is App.Weekly's answer (app/actions.go's Weekly).
type phoneWeekly struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Problems int    `json:"problems"`
}
