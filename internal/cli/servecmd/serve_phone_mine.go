package servecmd

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// Mine is a household member's own Homelab, as their phone draws it: who
// they are, how they keep it, and which of their apps they may restart.
type Mine struct {
	Name string      `json:"name"`
	Home people.Home `json:"home"`
	// Restart are their apps that aren't working, which they may restart.
	Restart []string `json:"restart"`
	// LockFirst: their Finances are locked from the start, and aren't yet.
	LockFirst bool `json:"lockFirst,omitempty"`
	// Links are the sites the owner put on everyone's Home.
	Links []MyLink `json:"links,omitempty"`
}

// MyLink is a site on a member's Home: only its name and where it is.
type MyLink struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// MineLibrary is the Library as a member browses it: which kinds there
// are, never a folder, a job, or what the owner still has to do in it.
type MineLibrary struct {
	Kinds []string `json:"kinds"`
}

// mineKinds are the kinds a member can browse, in the order they show.
var mineKinds = []string{"movies", "tv", "music", "audiobooks", "books", "comics", "podcasts", "games"}

// theirs is whether an app is one of p's: one they were given, or, given
// none by name, any the household uses; never the homelab's machinery.
func (h *Cmd) theirs(p people.Person) func(id string) bool {
	return func(id string) bool {
		if !p.Uses(id) {
			return false
		}
		if len(p.Apps) > 0 || h.Homelab == nil || h.Catalog == nil {
			return true
		}
		a, ok := h.Catalog.Get(id)
		return ok && cli.HouseholdApp(a)
	}
}

// Unwell is whether an app isn't working by itself, so that its person may
// restart it: not one stopped on purpose or asleep, waiting for its drive,
// or starting now.
func Unwell(a api.AppStatus) bool {
	if a.State == "running" {
		return a.Health == "unhealthy" || a.Health == "restarting" || a.NotAnswering != ""
	}
	return a.State == "stopped" && !a.Asleep && a.StoppedWhy != "" && a.WaitingFor == ""
}

// phoneMine are the calls of a member's own Homelab. Every one is refused
// to the owner's phones and to a wall screen (Method.Own, or mine below).
func (h *Cmd) phoneMine() map[string]companion.Method {
	read, member := phoneRead, phoneMember
	mine := func(ctx context.Context) (people.Person, error) {
		p, isMember, err := h.member(ctx)
		if err == nil && !isMember {
			err = errNotHers
		}
		return p, err
	}
	status := func(ctx context.Context) (api.Status, error) {
		st, err := core.Status(ctx, h.Root)
		if err != nil {
			return st, err
		}
		return h.ForCaller(ctx, st)
	}
	return map[string]companion.Method{
		"MyHome": member(read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			p, err := mine(ctx)
			if err != nil {
				return nil, err
			}
			out := Mine{Name: p.Name, Home: people.LoadHome(h.Root, p.Username), Restart: []string{}, LockFirst: lockFirst(h.Root, p)}
			// A list that can't be read is the owner's to mend (a failing check there).
			links, _ := outside.Links(h.Root)
			for _, l := range links {
				out.Links = append(out.Links, MyLink{l.Name, l.Address})
			}
			// The rest is worth showing though Docker doesn't answer.
			if st, err := status(ctx); err == nil {
				for _, a := range st.Apps {
					if Unwell(a) && h.containerApp(a.ID) == nil {
						out.Restart = append(out.Restart, a.ID)
					}
				}
			}
			return out, nil
		})),
		"SaveMyHome": {Member: true, Own: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			p, err := mine(ctx)
			if err != nil {
				return nil, nil, err
			}
			var home people.Home
			if len(args) < 1 || json.Unmarshal(args[0], &home) != nil {
				return nil, nil, errors.New("SaveMyHome takes how you keep your Home")
			}
			return nil, nil, people.SaveHome(h.Root, p.Username, home)
		}},
		"RestartMine": {Member: true, Own: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var id string
			if len(args) < 1 || json.Unmarshal(args[0], &id) != nil {
				return nil, nil, errors.New("RestartMine takes an app")
			}
			p, err := mine(ctx)
			if err != nil {
				return nil, nil, err
			}
			st, err := status(ctx)
			if err != nil {
				return nil, nil, err
			}
			cmd, err := h.restartMine(p, st, id)
			if err != nil {
				return nil, nil, err
			}
			// The lines are the homelab's, not theirs to read: only whether it worked.
			if _, err := h.runSelf(ctx, cmd...); err != nil {
				return nil, nil, errors.New("it didn't restart: ask whoever runs the homelab")
			}
			return nil, nil, nil
		}},
		"MyLibrary": member(h.mineLibrary(func(shown []string, _ []json.RawMessage) (any, error) {
			return MineLibrary{Kinds: shown}, nil
		})),
		"MyNewest": member(h.mineLibrary(func(shown []string, _ []json.RawMessage) (any, error) {
			out := []library.TidyNew{}
			for _, n := range library.Newest(h.Root) {
				if slices.Contains(shown, n.Kind) {
					n.Item = plainItem(n.Item)
					out = append(out, n)
				}
			}
			return out, nil
		})),
		// MyItems takes a kind, what to find, the order, and which page of it.
		"MyItems": member(h.mineLibrary(func(shown []string, args []json.RawMessage) (any, error) {
			var kind, find, order string
			var offset, limit int
			if len(args) < 5 || json.Unmarshal(args[0], &kind) != nil || json.Unmarshal(args[1], &find) != nil || json.Unmarshal(args[2], &order) != nil || json.Unmarshal(args[3], &offset) != nil || json.Unmarshal(args[4], &limit) != nil {
				return nil, errors.New("MyItems takes a kind, what to find, the order, and where to start")
			}
			if !slices.Contains(shown, kind) {
				return nil, errNoKind
			}
			got, err := library.Items(h.Root, kind, find, order, "", offset, limit)
			if err != nil {
				return nil, errNoKind // its own words name a folder
			}
			got.Filters, got.Genres = nil, nil
			for i := range got.Items {
				got.Items[i] = plainItem(got.Items[i])
			}
			return got, nil
		})),
		"MyItem": member(h.mineLibrary(func(shown []string, args []json.RawMessage) (any, error) {
			var kind, id string
			if len(args) < 2 || json.Unmarshal(args[0], &kind) != nil || json.Unmarshal(args[1], &id) != nil {
				return nil, errors.New("MyItem takes a kind and which one")
			}
			if !slices.Contains(shown, kind) {
				return nil, errNoKind
			}
			got, err := library.Item(h.Root, kind, id)
			if err != nil {
				return nil, errors.New("it isn't in the Library any more")
			}
			got.TidyItem = plainItem(got.TidyItem)
			got.Folder, got.Missing = "", nil
			return got, nil
		})),
		"MyCovers": member(h.mineLibrary(func(shown []string, args []json.RawMessage) (any, error) {
			var kind string
			var ids []string
			if len(args) < 2 || json.Unmarshal(args[0], &kind) != nil || json.Unmarshal(args[1], &ids) != nil {
				return nil, errors.New("MyCovers takes a kind and which ones")
			}
			if !slices.Contains(shown, kind) {
				return nil, errNoKind
			}
			return library.ItemCovers(h.Root, kind, ids), nil
		})),
	}
}

// startScreen is the page's own name for the one a member's opens on.
func startScreen(start string) string {
	switch start {
	case "library":
		return "tidy"
	case "finances":
		return "finances"
	}
	return "status"
}

var errNoKind = errors.New("that isn't in the Library")

// mineLibrary is a read of the Library for a member: over https only, with
// the kinds there are to browse, the owner's hidden ones left out.
func (h *Cmd) mineLibrary(fn func(shown []string, args []json.RawMessage) (any, error)) companion.Method {
	m := phoneRead(func(ctx context.Context, args []json.RawMessage) (any, error) {
		if _, isMember, err := h.member(ctx); err != nil || !isMember {
			return nil, cmp.Or(err, errNotHers)
		}
		lib, err := library.Read(ctx, h.Root)
		if err != nil || lib.WaitingFor != "" {
			return nil, errors.New("the Library isn't there right now")
		}
		return fn(shownKinds(lib), args)
	})
	m.Private = true
	return m
}

// shownKinds are the kinds with a folder there now that the owner doesn't
// hide.
func shownKinds(lib library.TidyUp) []string {
	there := map[string]bool{}
	for _, l := range lib.Libraries {
		there[l.Kind] = l.Found && !l.Hidden
	}
	if lib.Games != nil {
		there[library.Games] = lib.Games.Found && !lib.Games.Hidden
	}
	if lib.PodcastsFolder != nil {
		there[library.Podcasts] = lib.PodcastsFolder.Found && !lib.PodcastsFolder.Hidden
	}
	out := []string{}
	for _, k := range mineKinds {
		if there[k] {
			out = append(out, k)
		}
	}
	return out
}

// plainItem is an item without what only its keeper needs: what could
// shrink, and what can't be read.
func plainItem(it library.TidyItem) library.TidyItem {
	it.Shrink, it.Unreadable, it.Size = "", false, 0
	return it
}

// restartMine is the command that brings p's app back, or why not.
func (h *Cmd) restartMine(p people.Person, st api.Status, id string) ([]string, error) {
	i := slices.IndexFunc(st.Apps, func(a api.AppStatus) bool { return a.ID == id })
	if i < 0 || !h.theirs(p)(id) {
		return nil, errors.New("that isn't one of your apps")
	}
	a := st.Apps[i]
	if err := h.containerApp(id); err != nil {
		return nil, err
	}
	// One of theirs asleep: opening it wakes it.
	if a.Asleep {
		return []string{"start", "--ready", id}, nil
	}
	if !Unwell(a) {
		return nil, fmt.Errorf("%s doesn't need a restart now", a.Name)
	}
	if a.State != "running" {
		return []string{"start", id}, nil
	}
	return []string{"restart", id}, nil
}

// lockFirst is whether p's Finances wait for their lock: nothing of theirs
// is kept plain before it.
func lockFirst(root string, p people.Person) bool {
	return p.LockFinances && !finance.HasSealed(MemberRoot(root, p.Username))
}
