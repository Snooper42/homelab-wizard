package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/dropin"
)

// addPlaces is where a phone's files can go, one for each asked about, and
// whether Immich still needs its key.
type addPlaces struct {
	Files    []addPlace `json:"files"`
	NeedsKey bool       `json:"needsKey"`
}

type addPlace struct {
	To []string `json:"to"`
	// Wants is what would keep it, when no app here does: an app's name, or
	// Library, whose files are added at the computer.
	Wants string `json:"wants"`
}

// addApps are the addresses of the apps here that take a phone's files.
func (h *Cmd) addApps(ctx context.Context) (map[string]string, error) {
	st, err := core.StatusNow(ctx, h.Root)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, s := range st.Apps {
		if s.State != "missing" && (s.ID == dropin.Paperless || s.ID == dropin.Immich) {
			out[s.ID] = s.URL
		}
	}
	return out, nil
}

func here(apps map[string]string, id string) bool { _, ok := apps[id]; return ok }

func placesHere(names []string, apps map[string]string, needsKey bool) addPlaces {
	out := addPlaces{Files: []addPlace{}}
	out.NeedsKey = here(apps, dropin.Immich) && needsKey
	for _, name := range names {
		to, library := dropin.PlacesFor(name)
		p := addPlace{To: []string{}}
		for _, id := range to {
			if here(apps, id) {
				p.To = append(p.To, id)
			}
		}
		switch {
		case len(p.To) > 0:
		case len(to) > 0:
			p.Wants = dropin.Names[to[0]]
		case library:
			p.Wants = dropin.Names[dropin.Library]
		}
		out.Files = append(out.Files, p)
	}
	return out
}

// webAddMethods are Add files on the web page: a photo or a paper picked on
// a phone, sent here in parts (dropin.Uploads) and handed on as a file
// dropped on the computer is (app/drop.go). Only from a device that may make
// changes, over https. It adds to Immich and Paperless-ngx alone: nothing
// already here is moved, changed or deleted, and Library's own files are
// added at the computer.
func (h *Cmd) webAddMethods() map[string]companion.Method {
	up := dropin.UploadsIn(h.Root)
	change := func(within time.Duration, fn func(ctx context.Context, args []json.RawMessage) (any, error)) companion.Method {
		return companion.Method{Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, within)
			defer cancel()
			v, err := fn(ctx, args)
			return v, nil, err
		}}
	}
	text := func(args []json.RawMessage, n int) (string, error) {
		var s string
		if len(args) <= n || json.Unmarshal(args[n], &s) != nil {
			return "", errors.New("something of the file is missing: add it again")
		}
		return s, nil
	}
	return map[string]companion.Method{
		"AddPlaces": change(30*time.Second, func(ctx context.Context, args []json.RawMessage) (any, error) {
			var names []string
			if len(args) < 1 || json.Unmarshal(args[0], &names) != nil || len(names) > 200 {
				return nil, errors.New("AddPlaces takes the files' names, at most 200")
			}
			apps, err := h.addApps(ctx)
			if err != nil {
				return nil, err
			}
			return placesHere(names, apps, dropin.NeedsKey(h.Root)), nil
		}),
		"AddPart": change(time.Minute, func(_ context.Context, args []json.RawMessage) (any, error) {
			var p dropin.Part
			if len(args) < 1 || json.Unmarshal(args[0], &p) != nil {
				return nil, errors.New("AddPart takes a part of a file")
			}
			return up.Take(p)
		}),
		// The answer is what became of it, as DropSend's; a big video takes its time.
		"AddSend": change(30*time.Minute, func(ctx context.Context, args []json.RawMessage) (any, error) {
			id, err := text(args, 0)
			if err != nil {
				return nil, err
			}
			to, err := text(args, 1)
			if err != nil {
				return nil, err
			}
			path, err := up.Path(id)
			if err != nil {
				return nil, err
			}
			apps, err := h.addApps(ctx)
			if err != nil {
				return nil, err
			}
			if places, _ := dropin.PlacesFor(filepath.Base(path)); !slices.Contains(places, to) || !here(apps, to) {
				return nil, errors.New("it can't go there")
			}
			s, err := dropin.ForHomelab(h.Root, apps[dropin.Immich])
			if err != nil {
				return nil, err
			}
			sent, err := s.Send(ctx, path, to)
			if err != nil {
				return nil, err // still here: Try again, or a new key, needs no second upload
			}
			up.Off(id)
			if sent.Added > 0 {
				h.Record("add", to, cli.WhoAsked(ctx), fmt.Sprintf("A file added to %s from %s", dropin.Names[to], cli.WhoAsked(ctx)))
			}
			return sent, nil
		}),
		"AddOff": change(30*time.Second, func(_ context.Context, args []json.RawMessage) (any, error) {
			id, err := text(args, 0)
			if err != nil {
				return nil, err
			}
			up.Off(id)
			return nil, nil
		}),
		"AddKey": change(time.Minute, func(ctx context.Context, args []json.RawMessage) (any, error) {
			pasted, err := text(args, 0)
			if err != nil {
				return nil, err
			}
			apps, err := h.addApps(ctx)
			if err != nil {
				return nil, err
			}
			return nil, dropin.KeepKey(ctx, h.Root, apps[dropin.Immich], pasted)
		}),
	}
}
