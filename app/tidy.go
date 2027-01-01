package main

import (
	"context"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/requests"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net/http"
	"strings"
	"time"
)

// Tidy Up (Library): the screen's data and its jobs, from internal/library, which homelab serve
// answers the mirror from too. What is this window's own stays here: its folder pickers, the
// file manager, what was dropped on it (tidydrop.go), and the engines' events as "media:event".

// save is SaveSettings for Library's settings.
func (a *App) save(values map[string]string) error {
	_, err := a.SaveSettings(values)
	return err
}

// TidySetInbox keeps the folders Tidy Up watches and when it files what's
// in them (the Inbox card's Add, Remove, and when), in .env.
func (a *App) TidySetInbox(folders []string, when string) (library.TidyUp, error) {
	if err := library.SetInbox(folders, when, a.save); err != nil {
		return library.TidyUp{}, err
	}
	return a.TidyUp()
}

// TidySetPace keeps how fast Tdarr shrinks films and episodes (the Shrinking card's Gentle or Fast).
func (a *App) TidySetPace(pace string) (library.TidyUp, error) {
	if err := library.SetPace(pace, a.save); err != nil {
		return library.TidyUp{}, err
	}
	return a.TidyUp()
}

// TidyComicKey keeps the Comic Vine key found in what was pasted, once Comic Vine has taken it.
func (a *App) TidyComicKey(pasted string) (library.TidyUp, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	if err := library.KeepComicKey(ctx, pasted, a.save); err != nil {
		return library.TidyUp{}, err
	}
	return a.TidyUp()
}

// TidySetHidden keeps which sections Library leaves out (a library's Hide and Show): never one
// with work under way.
func (a *App) TidySetHidden(sections []string) (library.TidyUp, error) {
	d, err := a.TidyUp()
	if err != nil {
		return library.TidyUp{}, err
	}
	if err := library.SetHidden(d, sections, a.save); err != nil {
		return library.TidyUp{}, err
	}
	return a.TidyUp()
}

// TidyPickFolder opens the system's folder picker for a folder to watch;
// "" when cancelled.
func (a *App) TidyPickFolder() (string, error) {
	return directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder for Library to watch", CanCreateDirectories: true})
}

// TidyFindAlbums is Choose album' Look it up: the albums MusicBrainz has by that name and artist.
func (a *App) TidyFindAlbums(artist, album string) ([]media.Album, error) {
	return library.FindAlbums(a.ctx, artist, album)
}

// TidyFindTitles is It's a film…'s and It's an episode…'s Look it up.
func (a *App) TidyFindTitles(kind, term string) ([]media.Title, error) {
	return library.FindTitles(a.ctx, a.root, kind, term)
}

// TidyUp reads Tidy Up's record, the lock, and what this machine has.
func (a *App) TidyUp() (library.TidyUp, error) {
	return library.Read(a.ctx, a.root)
}

// tidy is the one Library job the window runs, for Stop.
var tidy library.Job

// TidyRun runs homelab media for kind and action, sending each of the
// engine's events as "media:event". yes answers the step's question: the
// screen asked first. kind "inbox", "scrubber", "tdarr", and "arr" are the
// inbox, the scrubber, Tdarr's setup, and the *arr hand-over.
func (a *App) TidyRun(kind, action string, args []string, yes bool) error {
	ctx, done, err := tidy.Start(a.ctx)
	if err != nil {
		return err
	}
	defer done()
	cli, err := library.Prepare(a.root, kind, action, args, yes, stagedPaths)
	if err != nil {
		return err
	}
	err = library.Run(core.CLIContext(ctx, a.root, cli...), func(ev map[string]any) { emitEvent(a.ctx, "media:event", ev) })
	if ctx.Err() != nil && a.ctx.Err() == nil {
		return library.ErrStopped
	}
	// What Organize filed no longer waits; what it couldn't stays, to try again or take off.
	if kind == "inbox" && action == "organize" && err == nil {
		for _, id := range args[1:] {
			a.TidyUnstage(id)
		}
		emitEvent(a.ctx, "tidy:staged", a.TidyStaged())
	}
	return err
}

// tidyArgs is the homelab command line for one of the screen's jobs, with what waits here by ID.
func tidyArgs(kind, action string, args []string, yes bool) ([]string, error) {
	return library.Args(kind, action, args, yes, stagedPaths)
}

// TidyLock is the job holding Tidy Up's lock now, if any, with its step and bar.
func (a *App) TidyLock() library.TidyRunning {
	return library.Lock(a.root)
}

// Lately is Home's second column: what runs now, and what was done in the last day.
func (a *App) Lately() (library.Lately, error) {
	return library.ReadLately(a.root, time.Now())
}

// TidyStop stops the job the window runs; the engine saves where it got to.
func (a *App) TidyStop() {
	tidy.Stop()
}

// TidyStopElsewhere asks a job this window didn't start (the agent's Collect, a terminal's run)
// to stop at its next safe point: only the job the screen showed.
func (a *App) TidyStopElsewhere(pid int, start string) error {
	return library.StopElsewhere(a.root, pid, start)
}

// TidyReveal shows a Tidy Up folder or report in the file manager: one of
// the libraries, the reports, or a file in them.
func (a *App) TidyReveal(path string) error {
	clean, err := library.Revealable(a.root, path)
	if err != nil {
		return err
	}
	return core.Reveal(clean)
}

// TidyFixRows are what a part of Fix all would change, each old to new, from what its last look found.
func (a *App) TidyFixRows(part string) []library.FixRow { return library.FixRows(a.root, part) }

// TidyStopFix stops the Fix all another window or device started.
func (a *App) TidyStopFix() error { return library.StopFix(a.root) }

// TidyReview is the last books review, read from its reports.
func (a *App) TidyReview() ([]library.TidyBook, error) {
	return library.Review(a.root)
}

// TidyArtwork is up to three small covers from a library (data: URLs), for Overview's artwork
// stacks: read, never written.
func (a *App) TidyArtwork(kind string) []string {
	return library.Artwork(a.root, kind)
}

// TidyTonight is a few unwatched films and shows, by how long there is and by mood, none of them already shown.
func (a *App) TidyTonight(minutes int, mood string, shown []string) library.TidyTonight {
	return library.Tonight(a.root, minutes, mood, shown)
}

// TidySets are the film series with some films here and some missing.
func (a *App) TidySets() (library.TidySets, error) {
	return library.Sets(context.Background(), a.root)
}

// TidyGaps are the audiobook series with a number missing.
func (a *App) TidyGaps() (library.TidyGaps, error) {
	return library.Gaps(context.Background(), a.root)
}

// TidyRequest asks Seerr for one of those missing films, by its number at TMDB.
func (a *App) TidyRequest(id int) error { return library.Request(context.Background(), a.root, id) }

// Requests is what was asked for and where each stands; since is the version the page has (Same when nothing changed).
func (a *App) Requests(since string) requests.List {
	return requests.Read(context.Background(), a.root, since)
}

// RequestsFind looks a film or a show up by name.
func (a *App) RequestsFind(query string) (requests.Found, error) {
	return requests.Find(context.Background(), a.root, query)
}

// RequestsPoster is a small picture (a data: URL) of one of them, by the name it came with.
func (a *App) RequestsPoster(name string) string {
	return requests.Poster(context.Background(), a.root, name)
}

// RequestsAsk asks for a film or a show: kept on disk before it answers, and handed on after.
func (a *App) RequestsAsk(t requests.Title) (requests.List, error) {
	return a.requested(requests.Ask(a.root, t, history.ThisComputer, time.Now()))
}

// RequestsRemove takes one back. Nothing in the library is touched.
func (a *App) RequestsRemove(kind string, id int) (requests.List, error) {
	return a.requested(requests.Remove(a.root, kind, id, time.Now()))
}

// RequestsLook has one looked for within a minute.
func (a *App) RequestsLook(kind string, id int) (requests.List, error) {
	return a.requested(requests.Look(a.root, kind, id, time.Now()))
}

// RequestsTop is the highest rated films or shows, to make a list of.
func (a *App) RequestsTop(p requests.Picks) (requests.Found, error) {
	return requests.Top(context.Background(), a.root, p)
}

// RequestsAddList asks for many, one after another: kept on disk before it answers.
func (a *App) RequestsAddList(name string, titles []requests.Title) (requests.List, error) {
	return a.requested(requests.AddList(a.root, name, titles, history.ThisComputer, time.Now()))
}

// RequestsListDo pauses a list, has it go on, or stops it.
func (a *App) RequestsListDo(id, what string) (requests.List, error) {
	return a.requested(requests.ListDo(a.root, id, what))
}

// RequestsLookMissing has a show's missing episodes looked for now.
func (a *App) RequestsLookMissing(show int) (requests.List, error) {
	return a.requested(requests.LookMissing(a.root, show))
}

// RequestsLookForAll has every missing episode looked for, a season at a time.
func (a *App) RequestsLookForAll() (requests.List, error) {
	return a.requested(requests.LookForAll(a.root, history.ThisComputer, time.Now()))
}

func (a *App) requested(err error) (requests.List, error) {
	if err != nil {
		return requests.List{Rows: []requests.Row{}}, err
	}
	return requests.Kept(a.root), nil
}

// TidyLetGo is the unwatched films and shows to go through, and those let go so far.
func (a *App) TidyLetGo() library.TidyLetGo { return library.LetGo(a.root) }

// TidyDecide marks one of them "keep" or "go", or takes the mark back (""). Nothing is moved.
func (a *App) TidyDecide(kind, id, choice string) error {
	return library.Decide(a.root, kind, id, choice)
}

// TidyCarryOn is what the owner is partway through, watching or listening, for Library's front page.
func (a *App) TidyCarryOn() []library.TidyCarry { return library.CarryOn(a.root) }

// TidyNewest is what the libraries were given lately, with covers, for Library's front page.
func (a *App) TidyNewest() []library.TidyNew { return library.Newest(a.root) }

// TidyItems is a page of a library's items (albums, films, books…) matching query, sorted by sortBy.
func (a *App) TidyItems(kind, query, sortBy string, offset, limit int, only string) (library.TidyItems, error) {
	return library.Items(a.root, kind, query, sortBy, only, offset, limit)
}

// TidyItem is one item's page: its files, size and format.
func (a *App) TidyItem(kind, id string) (library.TidyItemDetail, error) {
	return library.Item(a.root, kind, id)
}

// TidyReaders is who a book can be sent to, from Calibre-Web's own people (Library › Books' Send a book).
func (a *App) TidyReaders() ([]library.Reader, error) { return library.Readers(a.root) }

// TidySendBook takes the next piece of a book (base64) for one person, or "" for the library only (library.BookPart).
func (a *App) TidySendBook(id, name, to string, at, size int64, piece string) (library.SentBook, error) {
	b, err := library.BookPiece(a.root, id, name, to, at, size, piece)
	if err == nil && b.State == "waiting" {
		history.Record(a.root, history.Entry{Kind: "books", Who: history.ThisComputer, Text: library.SentWords(b, to)})
	}
	return b, err
}

// TidyBookState is where a book sent is now: waiting, taken by Calibre-Web, or failed.
func (a *App) TidyBookState(file string, since int64) (library.SentBook, error) {
	return library.BookState(a.root, file, since)
}

// TidyItemCovers are items' small covers as data: URLs, by ID: this window asks /covers/ instead; a mirror and a phone ask this.
func (a *App) TidyItemCovers(kind string, ids []string) map[string]string {
	return library.ItemCovers(a.root, kind, ids)
}

// coverFiles serves an item's cover as a small file (/covers/{kind}/{id}), made once into the
// cache folder and read from there, so the window holds only the covers it shows. A mirror (this
// window showing another computer) has none: the host's files aren't here.
func coverFiles(a *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/covers/")
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		kind, id, _ := strings.Cut(rest, "/")
		p := ""
		if a.root != "" && hostMirror.get() == nil {
			p = library.ItemCover(a.root, kind, id)
		}
		if p == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "max-age=86400")
		http.ServeFile(w, r, p)
	})
}

// TidyCover is a book's cover from the review as a data: URL.
func (a *App) TidyCover(id int, which string) string {
	return library.Cover(a.root, id, which)
}

// TidyDrives lists this computer's own disk and every drive plugged in, for Where should your libraries live?
func (a *App) TidyDrives() []library.TidyDriveChoice {
	return library.Drives(a.root)
}

// TidyPlace says where each library would be were the libraries at root.
func (a *App) TidyPlace(root string) (library.TidyPlace, error) {
	return library.Place(a.root, root)
}

// TidySetMediaRoot keeps where the libraries live (MEDIA_ROOT in .env),
// making the folder when its drive is there. The apps that read the
// libraries run on the old folder until they're recreated: the screen
// runs homelab fix next, which lists them and asks first.
func (a *App) TidySetMediaRoot(root string) (library.TidyUp, error) {
	if err := library.SetMediaRoot(a.root, root, a.save); err != nil {
		return library.TidyUp{}, err
	}
	return a.TidyUp()
}

// TidyPickMediaFolder opens the system's folder picker for the libraries'
// folder (Another folder…); "" when cancelled.
func (a *App) TidyPickMediaFolder() (string, error) {
	return directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the folder for your libraries", CanCreateDirectories: true})
}
