// Package requests is Library's Requests page on the Mac's side: what was asked for, from any device, and where each
// stands. An ask is written to disk before it is answered, so a page opened a moment later, on any device, has it; only
// then is it handed on (carry.go), now and by the agent every minute until it is taken.
package requests

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// The kinds, by Library's own names.
const (
	Film = "movies"
	Show = "tv"
)

// Where one stands (a contract: the page, a phone and the iPhone app read them).
const (
	Sending  = "sending"  // kept here, not handed on yet
	Approval = "approval" // waits for someone to approve it in Seerr
	Again    = "again"    // Seerr couldn't hand it over: tried again by itself
	Coming   = "coming"   // a copy is on its way
	Looking  = "looking"  // none found yet: looked for again
	Soon     = "soon"     // nobody can have it yet
	Arrived  = "arrived"
	Refused  = "refused" // Seerr won't take it
	Nothing  = "nothing" // a show with nothing left to ask for
)

// What Seerr is, when it can't take a request.
const (
	SeerrMissing = "missing" // not installed
	SeerrStopped = "stopped"
	SeerrSetup   = "setup"  // not signed in to yet
	SeerrSilent  = "silent" // runs, and doesn't answer
)

// Title is a film or a show, by its number at TMDB.
type Title struct {
	Kind   string `json:"kind"`
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Year   int    `json:"year,omitempty"`
	Poster string `json:"poster,omitempty"` // for Poster
}

func (t Title) key() string { return t.Kind + "-" + strconv.Itoa(t.ID) }

func (t Title) valid() error {
	if t.Kind != Film && t.Kind != Show || t.ID <= 0 {
		return errors.New("That isn't a film or a show")
	}
	return nil
}

// Row is one thing asked for.
type Row struct {
	Title
	State string `json:"state"`
	// Why nothing was found yet, as the best versions say it (wiring.Why…).
	Why string `json:"why,omitempty"`
	// Next is the next look; Out when it comes out; Done when it arrived.
	Next time.Time `json:"next,omitzero"`
	Out  time.Time `json:"out,omitzero"`
	Done time.Time `json:"done,omitzero"`
	// Asked is when, and By on which device when it was asked for here.
	Asked time.Time `json:"asked,omitzero"`
	By    string    `json:"by,omitempty"`
	// Percent of it that is here, while it comes; 0 when unknown.
	Percent int `json:"percent,omitempty"`
	// Look: Look now was pressed, and hasn't been done yet.
	Look bool `json:"look,omitempty"`
	// Unknown: Seerr has no name for it. With an empty title and without this, it is still being looked up.
	Unknown bool `json:"unknown,omitempty"`
}

// List is the page. With Same, nothing changed since the version asked about, and the rest is empty.
type List struct {
	Version string `json:"version"`
	Same    bool   `json:"same,omitempty"`
	Rows    []Row  `json:"rows"`
	// Lists are those being asked for, the one that goes on first.
	Lists []Batch `json:"lists,omitempty"`
	// Missing is the shows with episodes that aren't here, and aren't in Rows.
	Missing []Missing `json:"missing,omitempty"`
	// Upcoming is the next two weeks' episodes and films, by day, whoever asked for them.
	Upcoming []Upcoming `json:"upcoming,omitempty"`
	// Trouble is why Seerr can't take a request now (Seerr…); empty when it can.
	Trouble string `json:"trouble,omitempty"`
}

// arrivedFor is how long one that arrived is shown.
const arrivedFor = 14 * 24 * time.Hour

// stillComes is how long after its copy was sent for a removed one is still shown as on its way.
const stillComes = 24 * time.Hour

// item is one asked for, or removed, on this page.
type item struct {
	Title
	At   time.Time `json:"at"`
	By   string    `json:"by,omitempty"`
	List bool      `json:"list,omitempty"` // from Add a list
	Sent time.Time `json:"sent,omitzero"`  // Seerr has it
	Err  string    `json:"err,omitempty"`  // Refused or Nothing
	// Tries and Next: handing it on failed, and is tried again.
	Tries int       `json:"tries,omitempty"`
	Next  time.Time `json:"next,omitzero"`

	Look time.Time `json:"look,omitzero"` // Look now, until it's done
	// Gone: removed. Dropped, Seerr has let go of it; Quiet, Radarr or Sonarr has stopped looking.
	Gone    time.Time `json:"gone,omitzero"`
	Dropped bool      `json:"dropped,omitempty"`
	Quiet   bool      `json:"quiet,omitempty"`
	Arr     int       `json:"arr,omitempty"` // its number at Radarr or Sonarr, kept for Quiet
	Seasons []int     `json:"seasons,omitempty"`
}

// seen is a request as Seerr last said it, one for each title.
type seen struct {
	Kind    string    `json:"kind"`
	ID      int       `json:"id"`
	Numbers []int     `json:"numbers"` // Seerr's own, of its requests
	Status  int       `json:"status"`  // of the last one
	Media   int       `json:"media"`
	Arr     int       `json:"arr,omitempty"`
	Seasons []int     `json:"seasons,omitempty"`
	Asked   time.Time `json:"asked"`
	Done    time.Time `json:"done,omitzero"`
	Coming  bool      `json:"coming,omitempty"`
	Percent int       `json:"percent,omitempty"`
}

func (s seen) key() string { return Title{Kind: s.Kind, ID: s.ID}.key() }

// kept is data/asked.json.
type kept struct {
	Items  map[string]item  `json:"items,omitempty"`
	Seen   []seen           `json:"seen,omitempty"`   // so the page stands while Seerr doesn't answer
	SeenAt time.Time        `json:"seen_at,omitzero"` // when that changed
	Titles map[string]Title `json:"titles,omitempty"` // names of those asked for in Seerr itself
	// Part is those whose picture Seerr is still to be asked for; Nameless those it had no name for.
	Part     map[string]bool     `json:"part,omitempty"`
	Nameless map[string]nameless `json:"nameless,omitempty"`

	Lists []batch `json:"lists,omitempty"`
	// Fed is when a list last had one asked for, FedKind which; Held is why none goes on now, until HeldUntil.
	Fed       time.Time `json:"fed,omitzero"`
	FedKind   string    `json:"fed_kind,omitempty"`
	Held      string    `json:"held,omitempty"`
	HeldUntil time.Time `json:"held_until,omitzero"`
}

func path(root string) string { return filepath.Join(root, "data", "asked.json") }

func parse(b []byte) kept {
	var k kept
	_ = json.Unmarshal(b, &k)
	if k.Items == nil {
		k.Items = map[string]item{}
	}
	if k.Titles == nil {
		k.Titles = map[string]Title{}
	}
	if k.Part == nil {
		k.Part = map[string]bool{}
	}
	if k.Nameless == nil {
		k.Nameless = map[string]nameless{}
	}
	return k
}

func load(root string) kept {
	b, _ := lockedfile.Read(path(root))
	return parse(b)
}

// update changes it under its lock: this app, homelab serve and the agent all write it.
func update(root string, change func(*kept)) error {
	return lockedfile.Update(path(root), 0o600, func(old []byte) ([]byte, bool) {
		k := parse(old)
		before, _ := json.Marshal(k)
		change(&k)
		after, err := json.Marshal(k)
		return append(after, '\n'), err == nil && string(after) != string(before)
	})
}

// clean is a title as it is kept, or why it can't be.
func clean(t Title) (Title, error) {
	if err := t.valid(); err != nil {
		return t, err
	}
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" || len(t.Title) > 300 {
		return t, errors.New("That title has no name")
	}
	if !posterName.MatchString(t.Poster) {
		t.Poster = ""
	}
	return t, nil
}

// want adds one to what is asked for; asked for already, once is enough.
func (k *kept) want(t Title, by string, now time.Time) {
	it, ok := k.Items[t.key()]
	if ok && it.Gone.IsZero() && it.Err == "" {
		return
	}
	n := item{Title: t, At: now.UTC(), By: by}
	if ok && !it.Gone.IsZero() && !it.Dropped && !it.Sent.IsZero() && !it.Quiet {
		n.Sent = it.Sent // Seerr never let go of it
	}
	k.Items[t.key()] = n
}

// Ask keeps that it is wanted, and only then answers; handing it on follows by itself.
func Ask(root string, t Title, by string, now time.Time) error {
	t, err := clean(t)
	if err != nil {
		return err
	}
	if err := update(root, func(k *kept) { k.want(t, by, now) }); err != nil {
		return err
	}
	handing.Go(func() { carrySoon(root) })
	return nil
}

// Remove takes a request back. Nothing in the library is touched; one on its way can't be.
func Remove(root, kind string, id int, now time.Time) error {
	t := Title{Kind: kind, ID: id}
	if err := t.valid(); err != nil {
		return err
	}
	best := wiring.LoadBest(wiring.BestPath(root))
	coming := false
	err := update(root, func(k *kept) {
		it, ok := k.Items[t.key()]
		if ok && !it.Gone.IsZero() {
			return
		}
		// Taken off the page, one on its way would turn up unexplained: it stays until it is here.
		coming = slices.ContainsFunc(rows(*k, best, now), func(r Row) bool { return r.key() == t.key() && r.State == Coming })
		if coming {
			return
		}
		i := slices.IndexFunc(k.Seen, func(s seen) bool { return s.key() == t.key() })
		if !ok {
			if i < 0 {
				return
			}
			it.Title, it.At, it.Sent = t, k.Seen[i].Asked, k.Seen[i].Asked
			if n, ok := k.Titles[t.key()]; ok {
				it.Title = n
			}
		}
		if i >= 0 {
			it.Arr, it.Seasons = k.Seen[i].Arr, k.Seen[i].Seasons
		}
		it.Gone, it.Look, it.Next, it.Tries, it.Err = now.UTC(), time.Time{}, time.Time{}, 0, ""
		k.Items[t.key()] = it
	})
	if err != nil {
		return err
	}
	if coming {
		return errors.New("It's already on its way")
	}
	handing.Go(func() { carrySoon(root) })
	return nil
}

// Look has it looked for within a minute, once.
func Look(root, kind string, id int, now time.Time) error {
	t := Title{Kind: kind, ID: id}
	if err := t.valid(); err != nil {
		return err
	}
	found := false
	err := update(root, func(k *kept) {
		it, ok := k.Items[t.key()]
		if !ok {
			i := slices.IndexFunc(k.Seen, func(s seen) bool { return s.key() == t.key() })
			if i < 0 {
				return
			}
			it.Title, it.At, it.Sent = t, k.Seen[i].Asked, k.Seen[i].Asked
			if n, ok := k.Titles[t.key()]; ok {
				it.Title = n
			}
		}
		if !it.Gone.IsZero() {
			return
		}
		found = true
		it.Look = now.UTC()
		k.Items[t.key()] = it
	})
	if err == nil && !found {
		return errors.New("That isn't requested any more")
	}
	return err
}

// Read is the page as it stands; since is the version the asker has.
func Read(ctx context.Context, root, since string) List {
	k := load(root)
	noName := slices.ContainsFunc(unnamed(k, wiring.LoadBest(wiring.BestPath(root)), time.Now()), func(t Title) bool { return k.Titles[t.key()].Title == "" })
	trouble := refresh(ctx, root, len(k.Seen)+len(k.Items) == 0, noName)
	followUpcoming(root, time.Now())
	l := list(root, trouble)
	if since == l.Version {
		return List{Version: l.Version, Same: true, Rows: []Row{}}
	}
	return l
}

// Kept is the page from what is kept alone: the answer to a change, which waits for no app.
func Kept(root string) List { return list(root, troubleOf(root)) }

func list(root, trouble string) List {
	k := load(root)
	path := wiring.BestPath(root)
	best := wiring.LoadBest(path)
	l := List{Rows: rows(k, best, time.Now()), Lists: batches(k), Trouble: trouble}
	l.Missing = missing(k, best, wiring.AskedFor(path), l.Rows)
	if c := loadCalendars(root); len(c["sonarr"].Rows)+len(c["radarr"].Rows) > 0 {
		l.Upcoming = upcoming(c, k, l.Rows, time.Now(), clock(root))
	}
	b, _ := json.Marshal(l)
	sum := sha256.Sum256(b)
	l.Version = hex.EncodeToString(sum[:8])
	return l
}

// rows is it all from what is kept: nothing is asked of any app.
func rows(k kept, best wiring.Best, now time.Time) []Row {
	out := []Row{}
	done := map[string]bool{}
	for _, s := range k.Seen {
		it, mine := k.Items[s.key()]
		if mine && (!it.Gone.IsZero() || it.Err != "") {
			continue
		}
		t, ok := k.Titles[s.key()]
		if mine {
			t = it.Title
		} else if !ok {
			t = Title{Kind: s.Kind, ID: s.ID}
		}
		done[s.key()] = true
		r := Row{Title: t, Asked: s.Asked, By: it.By, Look: !it.Look.IsZero(), Unknown: t.Title == "" && k.Nameless[s.key()].unknown()}
		if stand(&r, s, best) && (r.State != Arrived || now.Sub(r.Done) < arrivedFor) {
			out = append(out, r)
		}
	}
	for key, it := range k.Items {
		if done[key] {
			continue
		}
		if !it.Gone.IsZero() {
			if sentFor(best, it, now) { // a copy was sent for in the minute it was removed: it still comes
				out = append(out, Row{Title: it.Title, State: Coming, Asked: it.At, By: it.By})
			}
			continue
		}
		out = append(out, Row{Title: it.Title, State: cmp.Or(it.Err, Sending), Asked: it.At, By: it.By, Look: !it.Look.IsZero()})
	}
	slices.SortFunc(out, func(a, b Row) int {
		return cmp.Or(b.when().Compare(a.when()), cmp.Compare(a.key(), b.key()))
	})
	return out
}

// sentFor is whether the best versions sent for a copy of it that isn't filed yet.
func sentFor(best wiring.Best, it item, now time.Time) bool {
	app := map[string]string{Film: "radarr", Show: "sonarr"}[it.Kind]
	for _, s := range best.Swaps {
		if s.App == app && s.ID == it.Arr && it.Arr != 0 && !s.Said && !s.Better && now.Sub(s.At) < stillComes {
			return true
		}
	}
	return false
}

func (r Row) when() time.Time {
	if r.State == Arrived {
		return r.Done
	}
	return r.Asked
}

// Seerr's numbers (server/constants/media.ts).
const (
	reqPending, reqApproved, reqDeclined, reqFailed, reqDone = 1, 2, 3, 4, 5
	mediaPart, mediaHere, mediaGone                          = 4, 5, 7
)

// stand says where a request Seerr has stands; false for one not to show (declined, or deleted since).
func stand(r *Row, s seen, best wiring.Best) bool {
	app := map[string]string{Film: "radarr", Show: "sonarr"}[s.Kind]
	try, waiting := tried(best, s)
	arrived := func(at time.Time) bool { r.State, r.Done = Arrived, at; return true }
	switch {
	case s.Status == reqDeclined || s.Media == mediaGone:
		return false
	case s.Media == mediaHere:
		return arrived(s.Done)
	case s.Coming || len(try.Sent) > 0:
		r.State, r.Percent = Coming, s.Percent
		return true
	}
	if !waiting && s.Arr != 0 {
		for _, d := range best.Done { // filed, and Seerr hasn't seen it in Jellyfin yet
			if d.App == app && d.ID == s.Arr && d.At.After(s.Asked) {
				return arrived(d.At)
			}
		}
		for _, u := range best.Unreleased {
			if u.App == app && u.ID == s.Arr {
				r.State, r.Out = Soon, u.Out
				return true
			}
		}
	}
	switch {
	case s.Status == reqPending:
		r.State = Approval
	case s.Status == reqFailed:
		r.State = Again
	case s.Status == reqDone:
		return arrived(s.Done)
	default:
		r.State, r.Why, r.Next = Looking, try.Why, try.Next
	}
	return true
}

// tried is what the best versions know of it: a film's look, or the soonest of a show's asked-for seasons.
func tried(best wiring.Best, s seen) (out wiring.BestTry, ok bool) {
	if s.Arr == 0 {
		return
	}
	if s.Kind == Film {
		out, ok = best.Titles["film-"+strconv.Itoa(s.Arr)]
		return
	}
	for _, n := range s.Seasons {
		t, has := best.Titles["season-"+strconv.Itoa(s.Arr)+"-"+strconv.Itoa(n)]
		if has && (!ok || len(t.Sent) > 0 && len(out.Sent) == 0 || len(out.Sent) == 0 && t.Next.Before(out.Next)) {
			out, ok = t, true
		}
	}
	return
}

// Waiting is whether anything here is still to be handed on, for the agent.
func Waiting(root string) bool {
	if _, err := os.Stat(path(root)); err != nil {
		return false
	}
	return len(todo(load(root), time.Now())) > 0
}

// LooksWait is whether Look now was pressed for something Seerr has, and hasn't been done: the resting apps are started for it.
func LooksWait(root string) bool {
	for _, it := range load(root).Items {
		if it.Gone.IsZero() && !it.Look.IsZero() && !it.Sent.IsZero() {
			return true
		}
	}
	return false
}

// handing is what Ask, Remove and a reading of Seerr left to go on by itself.
var handing sync.WaitGroup

// Wait is until all of that has ended, for a test whose folder goes.
func Wait() { handing.Wait() }

// carrying: one handing on at a time in this app.
var carrying sync.Mutex
