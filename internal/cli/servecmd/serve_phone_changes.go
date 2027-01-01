package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/statusfolds"
)

// wayIn is what a phone may reach the homelab through: its proxy, its names,
// and the tailnet. Stopped from a phone away from home, one of them locked
// the owner out (Jan 1), with nothing to start it again from.
var wayIn = []string{"nginx-proxy-manager", "adguard-home", "tailscale"}

// phoneChanges are the phone methods for changing the homelab, for a phone allowed to.
func (h *Cmd) phoneChanges() map[string]companion.Method {
	root, read, run := h.Root, phoneRead, h.phoneRun
	return map[string]companion.Method{
		// The Settings form (.env), for the native app's Settings screen:
		// read by any paired phone but a wall screen, over the https link
		// only; everyday settings changed by one allowed to make changes.
		// Secrets, and the settings a phone connects through, stay on the
		// computer (PhoneMayChange).
		"Settings": {Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			v, err := listPhoneSettings(root)
			return v, nil, err
		}},
		"SaveSettings": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var values map[string]string
			if len(args) < 1 || json.Unmarshal(args[0], &values) != nil {
				return nil, nil, errors.New("SaveSettings takes the settings to change")
			}
			v, err := savePhoneSettings(root, values)
			if err != nil {
				return nil, nil, err
			}
			if len(values) > 0 {
				h.Record("settings", "", cli.WhoAsked(ctx), history.SettingsChanged(values))
			}
			return v, nil, nil
		}},
		"SetUpdatesPaused": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var paused bool
			if len(args) < 1 || json.Unmarshal(args[0], &paused) != nil {
				return nil, nil, errors.New("SetUpdatesPaused takes true or false")
			}
			st, err := core.SetUpdatesPaused(ctx, root, paused)
			return st, nil, err
		}},
		"AppAction": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id, action string
			if len(args) < 2 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], &action) != nil {
				return nil, nil, errors.New("AppAction takes an app and an action")
			}
			cmd := []string{action, id}
			switch action {
			case "start", "stop", "restart", "update":
			case "wake": // one asleep, about to be opened
				cmd = []string{"start", "--ready", id}
			case "rollback":
				cmd = append(cmd, "--apply")
			default:
				return nil, nil, fmt.Errorf("unknown action %q", action)
			}
			if err := h.containerApp(id); err != nil {
				return nil, nil, err
			}
			if a, _ := h.Catalog.Get(id); action == "stop" && slices.Contains(wayIn, id) {
				return nil, nil, fmt.Errorf("%s is how this device reaches the homelab, so stopping it from here could lock you out. Restart it, or stop it for a while and it starts again by itself. To stop it for good, use the computer", a.Name())
			}
			log, err := run(ctx, cmd...)
			return nil, log, err
		}},
		// Stop for a while, as the computer's StopUntil.
		"StopUntil": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id, until string
			if len(args) < 2 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], &until) != nil || until == "" {
				return nil, nil, errors.New("StopUntil takes an app and when it starts again")
			}
			if err := h.containerApp(id); err != nil {
				return nil, nil, err
			}
			log, err := run(ctx, "stop", id, "--until", until)
			return nil, log, err
		}},
		// The groups folded on Status, kept by the computer so every device shows the same (internal/statusfolds).
		// Reading is the owner's phones'; saving is a change, so a phone that only looks keeps its own.
		"StatusFolds": read(func(context.Context, []json.RawMessage) (any, error) { return statusfolds.Load(root), nil }),
		"SetStatusFolds": {Change: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			var open map[string]bool
			if len(args) < 1 || json.Unmarshal(args[0], &open) != nil || open == nil {
				return nil, nil, errors.New("SetStatusFolds takes each group's name and whether it is open")
			}
			return nil, nil, statusfolds.Save(root, open)
		}},
		// Snooze… on a failing check, from a phone allowed to change things (as the computer's SnoozeCheck): no
		// alerts about it for so many hours, up to a week; 0 alerts again now.
		// Open on the computer (the owner, Nov 12): the computer's window goes
		// to the page the phone is on. A change, so only a phone allowed to
		// make them (no Face ID asked on the iPhone: it changes no data); a
		// page it may not see itself, and anything but the app's own pages,
		// are refused. The desktop app takes it within a second.
		"OpenOnComputer": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var link string
			if len(args) < 1 || json.Unmarshal(args[0], &link) != nil {
				return nil, nil, errors.New("OpenOnComputer takes a link")
			}
			if d, _ := companion.Caller(ctx); !companion.MayOpen(d, link, nil) {
				return nil, nil, errors.New("this phone can't open that page on the computer")
			}
			return nil, nil, companion.Ask(root, companion.Asked{Link: link, From: cli.WhoAsked(ctx)})
		}},
		// Sign-in details: the rows, labels only, for any
		// of the owner's phones over https; one value, for a phone allowed
		// to change things (Face ID first, on the phone), kept in history.
		"SignInDetails": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var app string
			if len(args) > 0 && json.Unmarshal(args[0], &app) != nil {
				return nil, nil, errors.New("SignInDetails takes an app, or none for every app")
			}
			rows, err := h.signInRows(ctx, app)
			return rows, nil, err
		}},
		"CopySignIn": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := signInArgs(args, 2)
			if err != nil {
				return nil, nil, fmt.Errorf("CopySignIn %w: an app and one of its Sign-in details", err)
			}
			if err := h.mayCopy(ctx, a[0]); err != nil {
				return nil, nil, err
			}
			v, err := h.copySignIn(ctx, a[0], a[1])
			if err != nil {
				return nil, nil, err
			}
			return v, nil, nil
		}},
		"MarkSignInSaved": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := signInArgs(args, 2)
			var saved bool
			if err != nil || len(args) < 3 || json.Unmarshal(args[2], &saved) != nil {
				return nil, nil, errors.New("MarkSignInSaved takes an app, one of its Sign-in details, and true or false")
			}
			return nil, nil, h.markSignIn(ctx, a[0], a[1], saved)
		}},
		"SnoozeCheck": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var check string
			var hours int
			if len(args) < 2 || json.Unmarshal(args[0], &check) != nil || json.Unmarshal(args[1], &hours) != nil {
				return nil, nil, errors.New("SnoozeCheck takes a check and how many hours")
			}
			if !watchdogHas(root, check) {
				return nil, nil, fmt.Errorf("%q isn't failing: a phone snoozes a check the watchdog has found down", check)
			}
			return nil, nil, notify.SnoozeHoursBy(root, check, hours, cli.WhoAsked(ctx))
		}},
		// An app's own settings, from its page: its nightly update, the
		// watchdog's alerts about it, whether it is pinned to the top, and
		// whether a public one is reached away from home (as the
		// computer's SetAppSetting).
		"SetAppSetting": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id, setting string
			var on bool
			if len(args) < 3 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], &setting) != nil || json.Unmarshal(args[2], &on) != nil {
				return nil, nil, errors.New("SetAppSetting takes an app, a setting, and true or false")
			}
			if _, ok := h.Catalog.Get(id); !ok {
				return nil, nil, fmt.Errorf("unknown app %q", id)
			}
			var cmd []string
			switch setting {
			case "updates":
				if err := h.containerApp(id); err != nil {
					return nil, nil, err
				}
				cmd = []string{"updates", map[bool]string{true: "release", false: "hold"}[on], id}
			case "sundays":
				if err := h.containerApp(id); err != nil {
					return nil, nil, err
				}
				cmd = []string{"updates", "days", id, map[bool]string{true: "sun", false: "every"}[on]}
			case "alerts":
				cmd = []string{"notify", map[bool]string{true: "on", false: "off"}[on], id}
			case "pinned":
				cmd = []string{map[bool]string{true: "pin", false: "unpin"}[on], id}
			case "sleep":
				cmd = []string{"sleep", map[bool]string{true: "on", false: "off"}[on], id}
			case "away":
				cmd = []string{"away", map[bool]string{true: "on", false: "off"}[on], id}
			default:
				return nil, nil, fmt.Errorf("unknown setting %q", setting)
			}
			log, err := run(ctx, cmd...)
			return nil, log, err
		}},
		"Homelab": {Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var action, target string
			var apply bool
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &action)
			}
			if len(args) > 1 {
				_ = json.Unmarshal(args[1], &target)
			}
			if len(args) > 2 {
				_ = json.Unmarshal(args[2], &apply)
			}
			var cmd []string
			switch action {
			case "backup":
				cmd = []string{"backup", "--apply"}
			case "restore-test":
				cmd = []string{"restore-test", "--auto"}
			case "fix":
				cmd = []string{"fix"}
				if apply {
					cmd = append(cmd, "--apply")
				}
			case "movein":
				// Move apps in: a rented server has only this page. Nothing is deleted, and one that doesn't start is put
				// back (homelab adopt --all).
				ids, err := api.MoveInIDs(h.Catalog, target)
				if err != nil {
					return nil, nil, err
				}
				cmd = append([]string{"adopt", "--all"}, ids...)
				if apply {
					cmd = append(cmd, "--apply")
				}
			case "sso":
				// Settings › People › One sign-in: each app is backed up, then signs in with Pocket ID (homelab sso setup).
				ids, err := api.MoveInIDs(h.Catalog, target)
				if err != nil {
					return nil, nil, err
				}
				cmd = append([]string{"sso", "setup"}, ids...)
				if apply {
					cmd = append(cmd, "--apply")
				}
			case "cleanup":
				// Remove old containers, the stopped containers only: their volumes are an app's data, and deleting
				// data stays on the computer.
				if target != "" {
					return nil, nil, errors.New("removing old containers' volumes deletes their data, so it is done on the computer: Homelab Wizard there, or homelab cleanup --volumes")
				}
				cmd = []string{"cleanup"}
				if apply {
					cmd = append(cmd, "--apply")
				}
			case "update-all":
				// Update all apps (the owner's yes, Nov 20, on the canvas's *Idea:
				// Update all*): the list first, as the computer's; with apply, every
				// app the nightly update would take, one at a time. Once started it
				// runs to the end on the computer, even if the phone closes or loses
				// the link, so no app is left half updated.
				if !apply {
					cmd = []string{"update", "--all"}
					break
				}
				log, err := h.phoneRunFor(context.WithoutCancel(ctx), updateAllFor, "update", "--all", "--apply")
				return nil, log, err
			default:
				return nil, nil, fmt.Errorf("%s is not on the phone: use Homelab Wizard on the computer", action)
			}
			log, err := run(ctx, cmd...)
			return nil, log, err
		}},
	}
}
