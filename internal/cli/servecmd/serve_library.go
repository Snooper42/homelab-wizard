package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/requests"
	"github.com/Snooper42/homelab-wizard/internal/settings"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// libraryJob is the one Library job homelab serve runs for another computer, for its Stop.
var libraryJob library.Job

// inboxFrom refuses a folder the inbox doesn't already watch: what it finds there is filed away by itself.
func inboxFrom(root string, folders []string) error {
	home, _ := os.UserHomeDir()
	now := media.InboxFolders(core.Env(root), home)
	for _, f := range folders {
		if f = strings.TrimSpace(f); f != "" && !slices.Contains(now, f) {
			return errors.New("add a folder on the computer, not from a phone")
		}
	}
	return nil
}

// libraryMethods are Library's (Tidy Up's) methods for Homelab Wizard on another computer (the
// mirror), answered from internal/library as the desktop app answers them on the host. What
// removes media, every Undo, and what needs the host's own window (its pickers, Show in Finder,
// a drop) stay on the host: companion.OnlyOnHost and companion.OnlyOnHostJobs.
func (h *Cmd) libraryMethods() map[string]companion.Method {
	root := h.Root
	// Library's settings, kept in .env, in the record of what was done with who asked.
	save := func(ctx context.Context) library.Save {
		return func(values map[string]string) error {
			if err := settings.Save(root, values); err != nil {
				return err
			}
			h.Record("settings", "", cli.WhoAsked(ctx), history.SettingsChanged(values))
			return nil
		}
	}
	read := func(fn func(ctx context.Context, args []json.RawMessage) (any, error)) companion.Method {
		return companion.Method{Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			v, err := fn(ctx, args)
			return v, nil, err
		}}
	}
	change := func(fn func(ctx context.Context, args []json.RawMessage) (any, error)) companion.Method {
		m := read(fn)
		m.Change = true
		return m
	}
	// An argument of the page's, read into v; a missing or mistyped one is said.
	arg := func(args []json.RawMessage, i int, v any) error {
		if i >= len(args) || json.Unmarshal(args[i], v) != nil {
			return errors.New("Library didn't get what it needs for that")
		}
		return nil
	}
	return map[string]companion.Method{
		"TidyUp":   read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return library.Read(ctx, root) }),
		"TidyLock": read(func(context.Context, []json.RawMessage) (any, error) { return library.Lock(root), nil }),
		"TidyFixRows": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var part string
			if err := arg(args, 0, &part); err != nil {
				return nil, err
			}
			return library.FixRows(root, part), nil
		}),
		"TidyReview": read(func(context.Context, []json.RawMessage) (any, error) { return library.Review(root) }),
		"TidyCover": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var id int
			var which string
			if arg(args, 0, &id) != nil || arg(args, 1, &which) != nil {
				return "", nil
			}
			return library.Cover(root, id, which), nil
		}),
		"TidyArtwork": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var kind string
			if arg(args, 0, &kind) != nil {
				return []string{}, nil
			}
			return library.Artwork(root, kind), nil
		}),
		"TidyCarryOn": read(func(context.Context, []json.RawMessage) (any, error) { return library.CarryOn(root), nil }),
		"TidySets":    read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return library.Sets(ctx, root) }),
		"TidyGaps":    read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return library.Gaps(ctx, root) }),
		// Asks Seerr for one film; nothing in the library changes.
		"TidyRequest": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var id int
			if arg(args, 0, &id) != nil {
				return nil, errors.New("Library didn't get which film")
			}
			return nil, library.Request(ctx, root, id)
		}),
		// Requests: asking and taking back change nothing in the library, so any device that may change things may.
		"Requests": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var since string
			if len(args) > 0 && arg(args, 0, &since) != nil {
				since = ""
			}
			return requests.Read(ctx, root, since), nil
		}),
		"RequestsFind": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var query string
			if err := arg(args, 0, &query); err != nil {
				return nil, err
			}
			return requests.Find(ctx, root, query)
		}),
		"RequestsPoster": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var name string
			if arg(args, 0, &name) != nil {
				return "", nil
			}
			return requests.Poster(ctx, root, name), nil
		}),
		"RequestsAsk": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var t requests.Title
			if err := arg(args, 0, &t); err != nil {
				return nil, err
			}
			if err := requests.Ask(root, t, cli.WhoAsked(ctx), time.Now()); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"RequestsRemove": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var kind string
			var id int
			if arg(args, 0, &kind) != nil || arg(args, 1, &id) != nil {
				return nil, errors.New("Library didn't get which one")
			}
			if err := requests.Remove(root, kind, id, time.Now()); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"RequestsLook": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var kind string
			var id int
			if arg(args, 0, &kind) != nil || arg(args, 1, &id) != nil {
				return nil, errors.New("Library didn't get which one")
			}
			if err := requests.Look(root, kind, id, time.Now()); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"RequestsTop": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var p requests.Picks
			if err := arg(args, 0, &p); err != nil {
				return nil, err
			}
			return requests.Top(ctx, root, p)
		}),
		"RequestsAddList": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var name string
			var titles []requests.Title
			if arg(args, 0, &name) != nil || arg(args, 1, &titles) != nil {
				return nil, errors.New("Library didn't get the list")
			}
			if err := requests.AddList(root, name, titles, cli.WhoAsked(ctx), time.Now()); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"RequestsListDo": change(func(_ context.Context, args []json.RawMessage) (any, error) {
			var id, what string
			if arg(args, 0, &id) != nil || arg(args, 1, &what) != nil {
				return nil, errors.New("Library didn't get which list")
			}
			if err := requests.ListDo(root, id, what); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"RequestsLookMissing": change(func(_ context.Context, args []json.RawMessage) (any, error) {
			var show int
			if arg(args, 0, &show) != nil {
				return nil, errors.New("Library didn't get which show")
			}
			if err := requests.LookMissing(root, show); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"RequestsLookForAll": change(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			if err := requests.LookForAll(root, cli.WhoAsked(ctx), time.Now()); err != nil {
				return nil, err
			}
			return requests.Kept(root), nil
		}),
		"TidyLetGo": read(func(context.Context, []json.RawMessage) (any, error) { return library.LetGo(root), nil }),
		// Only a mark: what is let go moves on the host alone (companion.OnlyOnHostJobs).
		"TidyDecide": change(func(_ context.Context, args []json.RawMessage) (any, error) {
			var kind, id, choice string
			if arg(args, 0, &kind) != nil || arg(args, 1, &id) != nil || arg(args, 2, &choice) != nil {
				return nil, errors.New("Library didn't get what it needs for that")
			}
			return nil, library.Decide(root, kind, id, choice)
		}),
		"TidyNewest": read(func(context.Context, []json.RawMessage) (any, error) { return library.Newest(root), nil }),
		"TidyTonight": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var minutes int
			var mood string
			var shown []string
			if arg(args, 0, &minutes) != nil || arg(args, 1, &mood) != nil || arg(args, 2, &shown) != nil {
				return nil, errors.New("TidyTonight takes minutes, a mood and what was shown")
			}
			return library.Tonight(root, minutes, mood, shown), nil
		}),
		"TidyItems": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var kind, query, sortBy, only string
			var offset, limit int
			if arg(args, 0, &kind) != nil || arg(args, 1, &query) != nil || arg(args, 2, &sortBy) != nil || arg(args, 3, &offset) != nil || arg(args, 4, &limit) != nil {
				return nil, errors.New("Library didn't get what it needs for that")
			}
			// What narrows it (a genre, Could shrink, Missing): a window from before it sends none.
			if len(args) > 5 && arg(args, 5, &only) != nil {
				return nil, errors.New("Library didn't get what it needs for that")
			}
			return library.Items(root, kind, query, sortBy, only, offset, limit)
		}),
		"TidyItem": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var kind, id string
			if arg(args, 0, &kind) != nil || arg(args, 1, &id) != nil {
				return nil, errors.New("Library didn't get what it needs for that")
			}
			return library.Item(root, kind, id)
		}),
		"TidyItemCovers": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var kind string
			var ids []string
			if arg(args, 0, &kind) != nil || arg(args, 1, &ids) != nil {
				return nil, errors.New("Library didn't get what it needs for that")
			}
			return library.ItemCovers(root, kind, ids), nil
		}),
		// Send a book (Library › Books): who it can go to, its pieces, and where it is. Nothing is replaced or removed.
		"TidyReaders": read(func(context.Context, []json.RawMessage) (any, error) { return library.Readers(root) }),
		"TidySendBook": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var id, name, to, piece string
			var at, size int64
			if arg(args, 0, &id) != nil || arg(args, 1, &name) != nil || arg(args, 2, &to) != nil || arg(args, 3, &at) != nil || arg(args, 4, &size) != nil || arg(args, 5, &piece) != nil {
				return nil, errors.New("choose a book first")
			}
			b, err := library.BookPiece(root, id, name, to, at, size, piece)
			if err == nil && b.State == "waiting" {
				h.Record("books", "", cli.WhoAsked(ctx), library.SentWords(b, to))
			}
			return b, err
		}),
		"TidyBookState": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var file string
			var since int64
			if arg(args, 0, &file) != nil || arg(args, 1, &since) != nil {
				return nil, errors.New("no such book")
			}
			return library.BookState(root, file, since)
		}),
		// Decypharr's page's Links card (homelab links): counts only.
		"Links": read(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			out, err := h.linksJSON(ctx)
			if err != nil {
				return nil, fmt.Errorf("the links: %w", err)
			}
			return links.ReadView(out)
		}),
		"PlayerFilms": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var words string
			if err := arg(args, 0, &words); err != nil {
				return nil, err
			}
			out, err := h.linksJSON(ctx, "stream", "--find="+words)
			if err != nil {
				return nil, fmt.Errorf("the links: %w", err)
			}
			return links.ReadFilms(out)
		}),
		// Best versions (homelab links best), as the desktop app runs it.
		"BestVersions": read(func(ctx context.Context, _ []json.RawMessage) (any, error) { return h.bestVersions(ctx, "--status") }),
		"LookAgain":    change(func(ctx context.Context, _ []json.RawMessage) (any, error) { return h.bestVersions(ctx, "--again") }),
		"SetBestVersions": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var on bool
			if err := arg(args, 0, &on); err != nil {
				return nil, err
			}
			return h.bestVersions(ctx, map[bool]string{true: "--on", false: "--off"}[on])
		}),
		"TidyDrives": read(func(context.Context, []json.RawMessage) (any, error) { return library.Drives(root), nil }),
		"TidyPlace": read(func(_ context.Context, args []json.RawMessage) (any, error) {
			var at string
			if err := arg(args, 0, &at); err != nil {
				return nil, err
			}
			return library.Place(root, at)
		}),
		"TidyFindAlbums": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var artist, album string
			if arg(args, 0, &artist) != nil || arg(args, 1, &album) != nil {
				return nil, errors.New("say the album's name")
			}
			return library.FindAlbums(ctx, artist, album)
		}),
		"TidyFindTitles": read(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var kind, term string
			if arg(args, 0, &kind) != nil || arg(args, 1, &term) != nil {
				return nil, errors.New("type the name first")
			}
			titles, err := library.FindTitles(ctx, root, kind, term)
			if titles == nil && err == nil {
				titles = []media.Title{}
			}
			return titles, err
		}),
		"TidySetInbox": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var folders []string
			var when string
			if err := arg(args, 0, &folders); err != nil {
				return nil, err
			}
			if err := arg(args, 1, &when); err != nil {
				return nil, err
			}
			// When, and which of today's folders: a new one is chosen on the computer, as in Settings.
			if err := inboxFrom(root, folders); err != nil {
				return nil, err
			}
			if err := library.SetInbox(folders, when, save(ctx)); err != nil {
				return nil, err
			}
			return library.Read(ctx, root)
		}),
		"TidySetPace": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var pace string
			if err := arg(args, 0, &pace); err != nil {
				return nil, err
			}
			if err := library.SetPace(pace, save(ctx)); err != nil {
				return nil, err
			}
			return library.Read(ctx, root)
		}),
		// A Comic Vine key pasted on the Comics page: kept once Comic Vine has taken it, and never sent back.
		"TidyComicKey": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var pasted string
			if err := arg(args, 0, &pasted); err != nil {
				return nil, err
			}
			if err := library.KeepComicKey(ctx, pasted, save(ctx)); err != nil {
				return nil, err
			}
			return library.Read(ctx, root)
		}),
		// Hide and Show only change what Library lists, never a file in a library.
		"TidySetHidden": change(func(ctx context.Context, args []json.RawMessage) (any, error) {
			var sections []string
			if err := arg(args, 0, &sections); err != nil {
				return nil, err
			}
			d, err := library.Read(ctx, root)
			if err != nil {
				return nil, err
			}
			if err := library.SetHidden(d, sections, save(ctx)); err != nil {
				return nil, err
			}
			return library.Read(ctx, root)
		}),
		"TidyStop": change(func(context.Context, []json.RawMessage) (any, error) {
			libraryJob.Stop()
			return nil, nil
		}),
		"TidyStopFix": change(func(context.Context, []json.RawMessage) (any, error) { return nil, library.StopFix(root) }),
		"TidyStopElsewhere": change(func(_ context.Context, args []json.RawMessage) (any, error) {
			var pid int
			var start string
			if arg(args, 0, &pid) != nil || arg(args, 1, &start) != nil {
				return nil, errors.New("that isn't a job Library showed")
			}
			return nil, library.StopElsewhere(root, pid, start)
		}),
		// A job: the engine runs here, each of its events sent on as it comes. Once started it runs
		// to its end here, as on the host, even if the other computer closes or loses the link;
		// Stop stops it where it's safe.
		"TidyRun": {Change: true, Private: true,
			HostOnlyFor: func(args []json.RawMessage) bool {
				var kind, action string
				var rest []string
				_ = arg(args, 0, &kind)
				_ = arg(args, 1, &action)
				_ = arg(args, 2, &rest)
				return companion.IsHostOnlyJob(kind, action, rest...)
			},
			Stream: func(ctx context.Context, args []json.RawMessage, result func(any, error), event func(string, any)) {
				var kind, action string
				var rest []string
				var yes bool
				if arg(args, 0, &kind) != nil || arg(args, 1, &action) != nil || arg(args, 2, &rest) != nil || arg(args, 3, &yes) != nil {
					result(nil, errors.New("Library doesn't run that"))
					return
				}
				result(nil, h.runLibraryJob(context.WithoutCancel(ctx), kind, action, rest, yes, func(ev map[string]any) { event("media:event", ev) }))
			}},
	}
}

// bestVersions is homelab links best with one of its flags.
func (h *Cmd) bestVersions(ctx context.Context, flag string) (wiring.BestData, error) {
	return wiring.ReadBest(h.linksJSON(ctx, "best", flag))
}

// linksJSON is what homelab links … --json answers, run here for another device.
func (h *Cmd) linksJSON(ctx context.Context, args ...string) ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	c := procattr.Hide(exec.CommandContext(ctx, exe, append([]string{"--root", h.Root, "--no-color", "--json", "links"}, args...)...))
	c.Dir = h.Root
	c.Env = append(os.Environ(), cli.ActorEnv+"="+cli.WhoAsked(ctx))
	return c.Output()
}

// runLibraryJob runs one of Library's jobs here for another computer: homelab media …, as the
// desktop app runs it, with who asked in the record of what was done.
func (h *Cmd) runLibraryJob(ctx context.Context, kind, action string, args []string, yes bool, emit func(map[string]any)) error {
	if companion.IsHostOnlyJob(kind, action, args...) {
		return errors.New(companion.HostOnly(runtime.GOOS))
	}
	ctx, done, err := libraryJob.Start(ctx)
	if err != nil {
		return err
	}
	defer done()
	// What waits to be organized is the host window's own: nothing waits here.
	none := func([]string) ([]string, error) { return nil, errors.New(companion.HostOnly(runtime.GOOS)) }
	cliArgs, err := library.Prepare(h.Root, kind, action, args, yes, none)
	if err != nil {
		return err
	}
	exe, err := cli.Program()
	if err != nil {
		return err
	}
	c := procattr.Hide(exec.CommandContext(ctx, exe, append([]string{"--root", h.Root, "--no-color"}, cliArgs...)...))
	c.Dir = h.Root
	c.Env = append(os.Environ(), cli.ActorEnv+"="+cli.WhoAsked(ctx))
	err = library.Run(c, emit)
	if ctx.Err() != nil {
		return library.ErrStopped
	}
	return err
}
