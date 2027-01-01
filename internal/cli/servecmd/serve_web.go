package servecmd

// The web page's parity with the computer (the owner, Nov 26: "the web page
// portion fully feature parity between the computer and the web app"): the
// desktop app's methods that Status, an app's page, and Backups call, served
// to the web page as the computer answers them. Each change needs a device
// allowed to make changes; passwords and keys only over https (Private), to
// the owner's devices, kept in history as Sign-in details' copies are.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kept"
	"github.com/Snooper42/homelab-wizard/internal/netspeed"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/settings"
	"github.com/Snooper42/homelab-wizard/internal/storage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// webSendTarget is a paired device a page can be sent to (Send to my
// phone), as the computer's SendTargets lists it: never a wall screen.
type webSendTarget struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Finances bool     `json:"finances,omitempty"`
	Member   bool     `json:"member,omitempty"`
	Apps     []string `json:"apps,omitempty"`
}

// strArgs reads n string arguments.
func strArgs(args []json.RawMessage, n int) ([]string, error) {
	if len(args) < n {
		return nil, fmt.Errorf("takes %d arguments", n)
	}
	out := make([]string, n)
	for i := range out {
		if json.Unmarshal(args[i], &out[i]) != nil {
			return nil, fmt.Errorf("argument %d is not text", i+1)
		}
	}
	return out, nil
}

// webMethods are the computer's methods the web page calls beyond the
// phone's (PhoneMethods), with the same answers.
func (h *Cmd) webMethods() map[string]companion.Method {
	out := map[string]companion.Method{}
	for _, part := range []map[string]companion.Method{h.webStatusMethods(), h.webSecretMethods(), h.webSendMethods()} {
		maps.Copy(out, part)
	}
	return out
}

// webRead is a method that changes nothing, given 30 seconds.
func webRead(fn func(ctx context.Context, args []json.RawMessage) (any, error)) companion.Method {
	return companion.Method{Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		v, err := fn(ctx, args)
		return v, nil, err
	}}
}

// AskRuntime starts the container runtime; tests replace it.
var AskRuntime = host.AskRuntime

// webStatusMethods: what Status and the apps' pages read.
func (h *Cmd) webStatusMethods() map[string]companion.Method {
	root := h.Root
	return map[string]companion.Method{
		// Home's Start, with OrbStack not running: beside Restart OrbStack, which a device allowed to make changes has too.
		// Only where it needs no one's password (AskRuntime): never a prompt on a screen nobody is at.
		"StartRuntime": {Change: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			asked, err := AskRuntime(h.Host)
			if err != nil {
				return nil, nil, fmt.Errorf("%s didn't open: is someone signed in on the computer?", h.Host.Runtime)
			}
			if !asked {
				return nil, nil, errors.New("Start it on the computer")
			}
			return nil, nil, nil
		}},
		// The proxy's page's Clear (What CrowdSec stopped today): the list starts again from now, on every screen.
		// Only a device that may make changes; it bans or lifts nothing.
		"ClearStopped": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			p, err := core.ClearStopped(ctx, root)
			return p, nil, err
		}},
		// Settings › Storage's Measure now, as the computer's: it reads the drives and keeps what each folder takes, one
		// walk at a time however many ask, then the disks as Disks gives them.
		"MeasureStorage": {Change: true, Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			if err := core.MeasureStorage(root); err != nil {
				return nil, nil, err
			}
			home, _ := os.UserHomeDir()
			return diskspace.Disks(root, home, core.Env(root), nil), nil, nil
		}},
		// Whether Homelab Wizard itself has an update, as the app last found it, and putting it in place: the app does
		// it, on the computer, as its own Update does; a device only says go (companion.AskUpdate).
		"WizardUpdate": webRead(func(context.Context, []json.RawMessage) (any, error) {
			return struct {
				selfupdate.Found
				Last *selfupdate.Last `json:"last,omitempty"` // the last one that went in, for What's new
			}{selfupdate.LoadFound(), selfupdate.LoadLast()}, nil
		}),
		"UpdateWizard": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			switch f := selfupdate.LoadFound(); {
			case !f.Ready:
				return nil, nil, errors.New("no update is waiting")
			case f.Asks:
				return nil, nil, errors.New("this update asks for a password on the computer: update it there")
			case f.Step != "":
				return nil, nil, nil // under way, pressed on the computer or another device: the page follows it
			}
			if err := companion.AskUpdate(ctx, root, cli.WhoAsked(ctx), 6*time.Second); err != nil {
				return nil, nil, err
			}
			h.Record("update", "", cli.WhoAsked(ctx), "Updated Homelab Wizard")
			return nil, nil, nil
		}},
		// Status: why each running app's page doesn't answer ("" when it does).
		"Answers": webRead(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			st, err := core.StatusNow(ctx, root)
			if err != nil {
				return nil, err
			}
			api.Probe(ctx, st.Apps)
			out := map[string]string{}
			now := time.Now()
			for _, s := range st.Apps {
				if api.Askable(s, now) {
					out[s.ID] = s.NotAnswering
				}
			}
			return out, nil
		}),
		"Usage":   webRead(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.Usage(ctx) }),
		"Storage": webRead(func(context.Context, []json.RawMessage) (any, error) { return storage.Load(storage.Path(root)), nil }),
		"Month": webRead(func(_ context.Context, args []json.RawMessage) (any, error) {
			var month string
			if len(args) > 0 {
				_ = json.Unmarshal(args[0], &month)
			}
			return core.Month(root, month, time.Now()), nil
		}),
		"NetSpeed": webRead(func(context.Context, []json.RawMessage) (any, error) {
			return netspeed.Read(netspeed.Path(root), time.Now())
		}),
		"SecondCopy":       webRead(func(context.Context, []json.RawMessage) (any, error) { return core.SecondCopy(root), nil }),
		"BackupGaps":       webRead(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.BackupGaps(ctx, root) }),
		"DownloadsPrivate": webRead(func(ctx context.Context, _ []json.RawMessage) (any, error) { return core.DownloadsPrivate(ctx, root) }),
		"Explainer": webRead(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			model, _ := explain.Model(ctx, core.Env(root)["OLLAMA_MODEL"])
			return model, nil
		}),
		"QR": webRead(func(_ context.Context, args []json.RawMessage) (any, error) {
			a, err := strArgs(args, 1)
			if err != nil || !(strings.HasPrefix(a[0], "https://") || strings.HasPrefix(a[0], "http://")) {
				return nil, errors.New("QR takes a web address")
			}
			return companion.QRDataURL(a[0])
		}),
		"People": {Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			list, err := people.Load(people.Path(root))
			if list == nil {
				list = []people.Person{}
			}
			return list, nil, err
		}},
		"CrashSeen": {Change: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return nil, nil, core.CrashSeen(root)
		}},
	}
}

// webSecretMethods: passwords and keys, and the recovery kit.
func (h *Cmd) webSecretMethods() map[string]companion.Method {
	root := h.Root
	run := func(ctx context.Context, args ...string) ([]string, error) {
		lines, err := h.runSelf(ctx, args...)
		return append([]string{"$ homelab " + strings.Join(args, " ")}, lines...), err
	}
	return map[string]companion.Method{
		// Passwords and keys: which are ticked Saved, the count not yet per app, and the tick.
		"Kept": {Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return kept.Load(root), nil, nil
		}},
		"Unkept": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			st, err := core.StatusNow(ctx, root)
			if err != nil {
				return nil, nil, err
			}
			c, err := core.Catalog(root)
			if err != nil {
				return nil, nil, err
			}
			return kept.ByApp(kept.Unsaved(core.Secrets(root, c, &st), kept.Load(root))), nil, nil
		}},
		"MarkKept": {Change: true, Private: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			var key string
			var saved bool
			if len(args) < 2 || json.Unmarshal(args[0], &key) != nil || json.Unmarshal(args[1], &saved) != nil {
				return nil, nil, errors.New("MarkKept takes a setting and true or false")
			}
			return nil, nil, kept.Mark(root, key, saved)
		}},
		// Copy a saved password or an app's own key: the computer puts it on its clipboard; the web page gets the
		// value and puts it on this device's (companion.js), so only a device allowed to change things, over https.
		"CopySetting": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("CopySetting takes a setting")
			}
			// The bank's keys read the household's accounts: for a device that may change Finances.
			if d, ok := companion.Caller(ctx); ok && moneyKey(a[0]) && d.Finances != companion.FinancesEdit {
				return nil, nil, errors.New("this device may not change Finances: copy the bank's keys on the computer")
			}
			list, err := settings.List(root)
			if err != nil {
				return nil, nil, err
			}
			for _, s := range list {
				if s.Key != a[0] {
					continue
				}
				v := core.Env(root)[s.Key]
				if !s.Secret || v == "" {
					return nil, nil, fmt.Errorf("%s is not a saved secret", s.Key)
				}
				h.Record("copy", "", cli.WhoAsked(ctx), fmt.Sprintf("%s copied on %s", s.Key, cli.WhoAsked(ctx)))
				return v, nil, nil
			}
			return nil, nil, fmt.Errorf("unknown setting %q", a[0])
		}},
		"CopyAppKey": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("CopyAppKey takes an app")
			}
			c, err := core.Catalog(root)
			if err != nil {
				return nil, nil, err
			}
			if err := h.mayCopy(ctx, a[0]); err != nil {
				return nil, nil, err
			}
			app, ok := c.Get(a[0])
			if !ok || app.Meta.KeyFile == "" {
				return nil, nil, fmt.Errorf("%s keeps no API key of its own", a[0])
			}
			home, _ := os.UserHomeDir()
			dir := wiring.AppsFrom(c, func(x string) bool { return x == a[0] }, core.Env(root), home)[a[0]].ConfigDir
			key, err := wiring.KeptKey(dir, app.Meta.KeyFile)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", app.Name(), err)
			}
			h.Record("copy", a[0], cli.WhoAsked(ctx), fmt.Sprintf("%s's API key copied on %s", app.Name(), cli.WhoAsked(ctx)))
			return key, nil, nil
		}},
		// The printable recovery kit: written as on the computer, its page sent back for this browser to open and print.
		"RecoveryKit": {Change: true, Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			log, err := run(ctx, "recovery-kit")
			if err != nil {
				return nil, log, err
			}
			page, err := os.ReadFile(filepath.Join(root, "recovery-kit.html"))
			if err != nil {
				return nil, log, err
			}
			return string(page), log, nil
		}},
	}
}

// toChange keeps a read to the devices that may use what it is for: allowed to make changes, over https.
func toChange(m companion.Method) companion.Method {
	m.Change, m.Private = true, true
	return m
}

// mayCopy refuses a finance app's sign-in to a device that may not change Finances: it opens the same money.
func (h *Cmd) mayCopy(ctx context.Context, app string) error {
	d, ok := companion.Caller(ctx)
	if a, known := h.Catalog.Get(app); ok && known && a.Category() == "finance" && d.Finances != companion.FinancesEdit {
		return errors.New("this device may not change Finances: copy " + a.Name() + "'s sign-in on the computer")
	}
	return nil
}

// moneyKey is whether a setting opens the household's bank accounts.
func moneyKey(key string) bool {
	return strings.HasPrefix(key, "SIMPLEFIN_") || strings.HasPrefix(key, "PLAID_")
}

// webSendMethods: send to my phone.
func (h *Cmd) webSendMethods() map[string]companion.Method {
	root := h.Root
	return map[string]companion.Method{
		// Send to my phone, from the web page as from the computer.
		"SendTargets": toChange(webRead(func(context.Context, []json.RawMessage) (any, error) {
			out := []webSendTarget{}
			list, _ := people.Load(people.Path(root))
			for _, d := range companion.NewStore(companion.StorePath(root)).Devices() {
				if d.Kiosk {
					continue
				}
				t := webSendTarget{ID: d.ID, Name: d.Name, Finances: companion.MayOpen(d, "homelab://finances", nil)}
				if d.Person != "" {
					t.Member, t.Finances = true, false
					if i, ok := people.Find(list, d.Person); ok {
						t.Apps = list[i].Apps
					}
				}
				out = append(out, t)
			}
			return out, nil
		})),
		"SendToPhone": {Change: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 3)
			if err != nil {
				return nil, nil, errors.New("SendToPhone takes a phone, a link, and its title")
			}
			for _, d := range companion.NewStore(companion.StorePath(root)).Devices() {
				if d.ID != a[0] {
					continue
				}
				uses := func(string) bool { return false }
				if d.Person != "" {
					list, _ := people.Load(people.Path(root))
					if i, ok := people.Find(list, d.Person); ok && list[i].Active() {
						uses = list[i].Uses
					}
				}
				if !companion.MayOpen(d, a[1], uses) {
					return nil, nil, errors.New(d.Name + " can't open that page")
				}
				return nil, nil, companion.Send(root, companion.Sent{Device: d.ID, Link: a[1], Title: a[2]})
			}
			return nil, nil, errors.New("that phone isn't paired any more")
		}},
	}
}

// ServedMethods are the phone's methods and the web page's, the phone's
// own answer kept where both have one.
func (h *Cmd) ServedMethods() map[string]companion.Method {
	all := h.webMethods()
	for _, more := range []map[string]companion.Method{h.webInstallMethods(), h.webAddMethods(), h.webSettingsMethods(), h.webPhoneMethods(), h.webFinanceMethods(), h.mirrorMethods(), h.libraryMethods()} {
		for k, m := range more {
			all[k] = m
		}
	}
	for k, m := range h.PhoneMethods() {
		all[k] = m
	}
	all["Homelab"] = h.webHomelab(all["Homelab"])
	return all
}

// webHomelab is the phone's Homelab with the computer's other actions the
// web page offers: adopt an app's old container, remove an app (backed up first), renew the domain's certificate, create or
// run the off-site backup jobs, test a restore from Kopia, and close sign-ups. Every other action is the phone's.
func (h *Cmd) webHomelab(phone companion.Method) companion.Method {
	return companion.Method{Change: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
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
		known := func(id string) bool {
			c, err := core.Catalog(h.Root)
			if err != nil {
				return false
			}
			_, ok := c.Get(id)
			return ok
		}
		switch action {
		case "adopt":
			if !known(target) {
				return nil, nil, fmt.Errorf("unknown app %q", target)
			}
			cmd = []string{"adopt", target}
		case "signups-close":
			cmd, apply = []string{"signups", "close"}, false
		case "domain-renew":
			log, err := h.phoneRun(ctx, "domain", "renew", "--apply")
			return nil, log, err
		case "domain-repair":
			log, err := h.phoneRun(ctx, "domain", "repair", "--apply")
			return nil, log, err
		case "links-unstick":
			log, err := h.phoneRun(ctx, "links", "unstick", "--apply")
			return nil, log, err
		case "links-check":
			// Decypharr's links looked at again, and what TorBox dropped fetched again (its page's Links card).
			log, err := h.phoneRun(ctx, "links", "check", "--apply")
			return nil, log, err
		case "player-move", "player-back":
			// One link to the homelab's own player, or back: each is undone by the other. Turning the player on or off isn't here.
			if target == "" {
				return nil, nil, errors.New("choose a film first")
			}
			log, err := h.phoneRun(ctx, "links", "stream", map[string]string{"player-move": "--move=", "player-back": "--back="}[action]+target, "--apply")
			return nil, log, err
		case "drives-reconnect":
			log, err := h.phoneRun(ctx, "drives", "reconnect", "--apply")
			return nil, log, err
		case "duplicati-run":
			// Only a name: Duplicati's own list says which job, and one it doesn't have is refused.
			if target == "" || strings.HasPrefix(target, "-") {
				return nil, nil, errors.New("duplicati-run takes a backup job")
			}
			log, err := h.phoneRunFor(ctx, 4*time.Hour, "duplicati", "run", target)
			return nil, log, err
		case "duplicati-setup":
			cmd, apply = []string{"duplicati", "setup"}, true
		case "restore-test-kopia":
			cmd, apply = []string{"restore-test", "--auto", "--engine", "kopia"}, false
		case "remove":
			if !known(target) {
				return nil, nil, fmt.Errorf("unknown app %q", target)
			}
			cmd = []string{"remove", target}
			if apply {
				// Its data backed up first, as on the computer: no backup, no removal.
				log, err := h.runSelf(ctx, "backup", "--apps", target, "--apply")
				log = append([]string{"$ homelab backup --apps " + target + " --apply"}, log...)
				if err != nil {
					return nil, log, fmt.Errorf("the backup before removing it failed, so it was not removed: %w", err)
				}
				more, err := h.runSelf(ctx, "remove", target, "--apply")
				return nil, append(append(log, "", "$ homelab remove "+target+" --apply"), more...), err
			}
		default:
			return phone.Call(ctx, args)
		}
		if apply {
			cmd = append(cmd, "--apply")
		}
		lines, err := h.runSelf(ctx, cmd...)
		return nil, append([]string{"$ homelab " + strings.Join(cmd, " ")}, lines...), err
	}}
}
