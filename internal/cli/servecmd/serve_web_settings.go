package servecmd

// The web page's parity with the computer, part 3: Settings. The household
// (People: add someone, a new welcome page or password, their sign-in off;
// their welcome page and fridge sheet opened here; who keeps Finances
// private), each setting's Test, the tailnet's devices, Phones (pairing one,
// and giving one more or less), and taking the homelab off the machine. The
// owner, Nov 26: the same powers as the computer; and Dec 3, anywhere on the
// tailnet, not only at home: a lost device is cut off by removing it in
// Settings › Devices (its token stops working at once) and from Tailscale.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

// personPage reads a person's welcome page or sheet (path from people), for
// this browser to open, print or send: only a username's own file.
func personPage(path, username, suffix, missing string) (string, error) {
	if !people.Valid(username) || filepath.Base(path) != username+suffix {
		return "", fmt.Errorf("unknown person %q", username)
	}
	page, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New(missing)
	}
	return string(page), nil
}

// webSettingsMethods are part 3's methods.
func (h *Cmd) webSettingsMethods() map[string]companion.Method {
	root := h.Root
	return map[string]companion.Method{
		"PersonAction": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var action, name, email string
			var apps []string
			if len(args) < 2 || json.Unmarshal(args[0], &action) != nil || json.Unmarshal(args[1], &name) != nil {
				return nil, nil, errors.New("PersonAction takes what to do and whom")
			}
			if len(args) > 2 {
				_ = json.Unmarshal(args[2], &email)
			}
			if len(args) > 3 {
				_ = json.Unmarshal(args[3], &apps)
			}
			cmd, err := people.Args(action, name, email, apps)
			if err != nil {
				return nil, nil, err
			}
			if action == "share" { // the household's money, with a member
				if err := mayGive(ctx, true, companion.FinancesEdit); err != nil {
					return nil, nil, err
				}
			}
			lines, err := h.runSelf(ctx, cmd...)
			return nil, append([]string{"$ homelab " + strings.Join(cmd, " ")}, lines...), err
		}},
		// Who keeps their Finances private, and when they last saved them: nothing more, as nothing here can read them.
		"PrivateFinances": {Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			list, err := people.Load(people.Path(root))
			out := map[string]string{}
			for _, p := range list {
				if !people.Valid(p.Username) {
					continue
				}
				if at, ok := finance.PrivateSince(people.MemberRoot(root, p.Username)); ok {
					out[p.Username] = at.UTC().Format(time.RFC3339)
				}
			}
			return out, nil, err
		}},
		// A person's welcome page (their sign-in link in it) and their sheet for the fridge: sent to open here.
		"OpenWelcome": {Change: true, Private: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("OpenWelcome takes a person")
			}
			page, err := personPage(people.WelcomePath(root, a[0]), a[0], ".html", "no welcome page yet: make a new one")
			return page, nil, err
		}},
		"OpenSheet": {Private: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("OpenSheet takes a person")
			}
			page, err := personPage(people.SheetPath(root, a[0]), a[0], "-sheet.html", "no sheet yet: make a new welcome page")
			return page, nil, err
		}},
		"SettingTests": {Private: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return setup.TestableKeys(), nil, nil
		}},
		"TestSetting": {Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("TestSetting takes a setting")
			}
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			return setup.Tester{Env: core.Env(root), Root: root}.Test(ctx, a[0]), nil, nil
		}},
		// A new Cloudflare token, from Home's Renew: written once Cloudflare takes it, never read back.
		"SetCloudflareToken": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("SetCloudflareToken takes a token")
			}
			return nil, nil, core.SetCloudflareToken(ctx, root, a[0])
		}},
		"TailnetDevices": {Private: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			v, err := core.TailnetDevices(ctx, root)
			return v, nil, err
		}},
	}
}

// webPairing is a one-time code for a phone, as the computer's PairPhone
// gives it: the links that carry it, and the first link as QR codes.
type webPairing struct {
	Code   string   `json:"code"`
	Links  []string `json:"links"`
	QR     string   `json:"qr"`
	WallQR string   `json:"wallQR"`
	Off    bool     `json:"off"`
}

func pairingFor(root, code string) (webPairing, error) {
	env := core.Env(root)
	lan, _ := domain.LANAddress()
	p := webPairing{Code: code, Links: companion.Links(env, lan, code), Off: strings.EqualFold(env["PHONE_COMPANION"], "false")}
	if len(p.Links) == 0 {
		return p, nil
	}
	var err error
	if p.QR, err = companion.QRDataURL(p.Links[0]); err == nil {
		p.WallQR, err = companion.QRDataURL(p.Links[0] + "&kiosk")
	}
	return p, err
}

// mayGive reports why the device asking may not give another, or itself, what it asks for: never a Finances level above
// its own, and, allowed to make changes only for a time, nothing at all (raise), or its own end would be no end. The
// owner's device with neither limit does what the computer does. Taking away is always allowed.
func mayGive(ctx context.Context, raise bool, finances string) error {
	d, ok := companion.Caller(ctx)
	if !ok {
		return nil // the computer itself
	}
	if raise && !d.Until.IsZero() {
		return errors.New("this device may make changes for a time only: do this on the computer")
	}
	level, err := companion.FinancesLevel(finances)
	if err != nil {
		return err
	}
	if !companion.FinancesAllow(d.Finances, level) {
		return errors.New("this device sees less of Finances than that: do this on the computer")
	}
	return nil
}

// webPhoneMethods are Phones, as on the computer. Taking the homelab off
// the machine is not here, nor anything else that deletes the apps' data or
// the backups (the owner, Nov 27, 2026): a phone left unlocked at home must
// not be able to wipe the household's data, so that needs someone at the
// computer (Homelab Wizard there, or homelab uninstall with its --apply and
// its question). TestNoWipeFromThePhone holds this.
func (h *Cmd) webPhoneMethods() map[string]companion.Method {
	root := h.Root
	store := func() *companion.Store { return companion.NewStore(companion.StorePath(root)) }
	phoneArgs := func(args []json.RawMessage, what string, v any) (string, error) {
		var id string
		if len(args) < 2 || json.Unmarshal(args[0], &id) != nil || json.Unmarshal(args[1], v) != nil {
			return "", errors.New("takes a phone and " + what)
		}
		return id, nil
	}
	return map[string]companion.Method{
		"PairPhone": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var name, finances string
			var canChange bool
			if len(args) < 3 || json.Unmarshal(args[0], &name) != nil || json.Unmarshal(args[1], &canChange) != nil || json.Unmarshal(args[2], &finances) != nil {
				return nil, nil, errors.New("PairPhone takes a name, whether it may change things, and its Finances")
			}
			if err := mayGive(ctx, true, finances); err != nil {
				return nil, nil, err
			}
			code, err := store().NewPairing(name, canChange, finances)
			if err != nil {
				return nil, nil, err
			}
			p, err := pairingFor(root, code)
			return p, nil, err
		}},
		// A household member's phone: hers from the moment she scans it.
		"PairPerson": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("PairPerson takes a person")
			}
			// A member's phone may change Finances: theirs, and what is shared with them.
			if err := mayGive(ctx, true, companion.FinancesEdit); err != nil {
				return nil, nil, err
			}
			who, err := people.Member(root, a[0])
			if err != nil {
				return nil, nil, err
			}
			code, err := store().NewPersonPairing(who.Username, who.Name)
			if err != nil {
				return nil, nil, err
			}
			p, err := pairingFor(root, code)
			return p, nil, err
		}},
		"SetPhonePerson": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var username string
			id, err := phoneArgs(args, "whose it is", &username)
			if err != nil {
				return nil, nil, err
			}
			if err := mayGive(ctx, true, companion.FinancesEdit); err != nil {
				return nil, nil, err
			}
			st := store()
			if username == "" {
				_, err = st.SetPerson(id, "", "")
				return st.Phones(), nil, err
			}
			who, err := people.Member(root, username)
			if err != nil {
				return nil, nil, err
			}
			_, err = st.SetPerson(id, who.Username, who.Name)
			return st.Phones(), nil, err
		}},
		"SetPhoneCanChange": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var on bool
			id, err := phoneArgs(args, "true or false", &on)
			if err != nil {
				return nil, nil, err
			}
			if err := mayGive(ctx, on, ""); err != nil {
				return nil, nil, err
			}
			st := store()
			_, err = st.SetCanChange(id, on)
			return st.Phones(), nil, err
		}},
		"SetPhoneFinances": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var level string
			id, err := phoneArgs(args, "a Finances level", &level)
			if err != nil {
				return nil, nil, err
			}
			if err := mayGive(ctx, level != "", level); err != nil {
				return nil, nil, err
			}
			st := store()
			_, err = st.SetFinances(id, level)
			return st.Phones(), nil, err
		}},
		"SetPhoneUntil": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var hours int
			id, err := phoneArgs(args, "hours", &hours)
			if err != nil {
				return nil, nil, err
			}
			if err := mayGive(ctx, true, ""); err != nil {
				return nil, nil, err
			}
			var until time.Time
			if hours > 0 {
				until = time.Now().Add(time.Duration(hours) * time.Hour)
			}
			st := store()
			_, err = st.SetUntil(id, until)
			return st.Phones(), nil, err
		}},
		"RemovePhone": {Change: true, Private: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			a, err := strArgs(args, 1)
			if err != nil {
				return nil, nil, errors.New("RemovePhone takes a phone")
			}
			st := store()
			_, err = st.Remove(a[0])
			return st.Phones(), nil, err
		}},
	}
}
