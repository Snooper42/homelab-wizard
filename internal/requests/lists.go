package requests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// A list is many films or shows asked for at once ("Top 100 films, 1990s"), handed on one after another by the agent:
// all in one go, Radarr would search for hundreds in an hour, and the search sites and TorBox stop answering.

// Why no list goes on now (a contract, as the states are).
const (
	HeldRoom   = "room"   // too little space on the drive
	HeldDrive  = "drive"  // its space can't be read: it's away
	HeldTorBox = "torbox" // TorBox takes nothing more for a while
	HeldSeerr  = "seerr"  // Seerr doesn't take what was handed on before
)

const (
	listMost  = 250 // titles in one
	listsMost = 10  // waiting at once
	// filmGap and showGap follow one handed on: a show is every season of it.
	filmGap = 2 * time.Minute
	showGap = 10 * time.Minute
	lookGap = 2 * time.Minute // a season's missing episodes
	// stuckMost is how many may wait for Seerr before a list waits too.
	stuckMost = 3
)

// aLook is FedKind after a season was looked for.
const aLook = "look"

func gap(kind string) time.Duration {
	switch kind {
	case Show:
		return showGap
	case aLook:
		return lookGap
	}
	return filmGap
}

// Batch is a list as the page shows it. Those after the first wait for it.
type Batch struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Look   bool   `json:"look,omitempty"` // what is missing is looked for, not asked for
	Done   int    `json:"done"`
	Of     int    `json:"of"`
	Paused bool   `json:"paused,omitempty"`
	// Left is about how many minutes it still takes.
	Left int `json:"left"`
	// Held is why it doesn't go on now (Held…), Until when it does, if that's known.
	Held  string    `json:"held,omitempty"`
	Until time.Time `json:"until,omitzero"`
}

// batch is one as kept: Titles are those still to be asked for, the next one first.
type batch struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	By     string    `json:"by,omitempty"`
	At     time.Time `json:"at"`
	Of     int       `json:"of"`
	Titles []Title   `json:"titles,omitempty"`
	Looks  []string  `json:"looks,omitempty"` // or seasons to look for, by the best versions' keys (LookForAll)
	Paused bool      `json:"paused,omitempty"`
}

func (b batch) over() bool { return len(b.Titles)+len(b.Looks) == 0 }

func batches(k kept) (out []Batch) {
	for _, b := range k.Lists {
		if b.over() {
			continue
		}
		var left time.Duration
		for _, t := range b.Titles {
			left += gap(t.Kind)
		}
		left += time.Duration(len(b.Looks)) * lookGap
		v := Batch{ID: b.ID, Name: b.Name, Kind: Show, Look: len(b.Looks) > 0, Done: b.Of - len(b.Titles) - len(b.Looks), Of: b.Of, Paused: b.Paused, Left: int(left / time.Minute)}
		if !v.Look {
			v.Kind = b.Titles[0].Kind
		}
		if !b.Paused {
			v.Held, v.Until = k.Held, k.HeldUntil
		}
		out = append(out, v)
	}
	return
}

// AddList keeps a list, and only then answers. The agent hands it on.
func AddList(root, name string, titles []Title, by string, now time.Time) error {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name))
	if name == "" || len(name) > 120 {
		return errors.New("That list has no name")
	}
	if len(titles) == 0 {
		return errors.New("Nothing is picked")
	}
	if len(titles) > listMost {
		return fmt.Errorf("A list takes %d at most", listMost)
	}
	b := batch{ID: strconv.FormatInt(now.UnixNano(), 36), Name: name, By: by, At: now.UTC()}
	had := map[string]bool{}
	for _, t := range titles {
		t, err := clean(t)
		if err != nil {
			return err
		}
		if !had[t.key()] {
			had[t.key()] = true
			b.Titles = append(b.Titles, t)
		}
	}
	b.Of = len(b.Titles)
	full := false
	err := update(root, func(k *kept) {
		if full = len(k.Lists) >= listsMost; !full {
			k.Lists = append(k.Lists, b)
		}
	})
	if err == nil && full {
		return errors.New("Enough lists are waiting. Stop one first")
	}
	return err
}

// ListDo pauses a list, has it go on, or stops it. What it asked for already carries on.
func ListDo(root, id, what string) error {
	if !slices.Contains([]string{"pause", "resume", "stop"}, what) {
		return errors.New("Library didn't get what to do")
	}
	return update(root, func(k *kept) {
		i := slices.IndexFunc(k.Lists, func(b batch) bool { return b.ID == id })
		switch {
		case i < 0: // done meanwhile
		case what == "stop":
			k.Lists = slices.Delete(k.Lists, i, i+1)
		default:
			k.Lists[i].Paused = what == "pause"
		}
	})
}

// ListsWait is whether a list has something left to ask for.
func ListsWait(root string) bool {
	return slices.ContainsFunc(load(root).Lists, func(b batch) bool { return !b.Paused })
}

// Feed asks for the next title of the first list, when its turn has come: the agent's every minute. held is why it may
// not (Held…), until is when it may.
func Feed(root, held string, until, now time.Time) error {
	var look string
	err := update(root, func(k *kept) {
		i := slices.IndexFunc(k.Lists, func(b batch) bool { return !b.Paused })
		stuck := 0
		for _, it := range k.Items {
			if it.Gone.IsZero() && it.Err == "" && it.Sent.IsZero() {
				stuck++
			}
		}
		if held == "" && stuck >= stuckMost && i >= 0 && len(k.Lists[i].Titles) > 0 {
			held, until = HeldSeerr, time.Time{}
		}
		k.Held, k.HeldUntil = held, until.UTC()
		if held != "" || i < 0 {
			return
		}
		b := &k.Lists[i]
		if len(b.Looks) > 0 && now.Sub(k.Fed) >= gap(k.FedKind)-10*time.Second {
			look, b.Looks = b.Looks[0], b.Looks[1:]
			k.Fed, k.FedKind = now.UTC(), aLook
		}
		for len(b.Titles) > 0 {
			t := b.Titles[0]
			if !k.knows(t, b.At) {
				if now.Sub(k.Fed) < gap(k.FedKind)-10*time.Second { // the agent's minute isn't exact
					return
				}
				k.want(t, b.By, now)
				it := k.Items[t.key()]
				it.List = true
				k.Items[t.key()] = it
				k.Fed, k.FedKind = now.UTC(), t.Kind
				b.Titles = b.Titles[1:]
				break
			}
			b.Titles = b.Titles[1:]
		}
		if b.over() {
			k.Lists = slices.Delete(k.Lists, i, i+1)
		}
	})
	if err != nil || look == "" {
		return err
	}
	return wiring.AskFor(wiring.BestPath(root), look) // one that isn't missing any more is left alone
}

// knows is whether one of a list made at that time needs no asking: asked for already, or asked for and removed, or
// refused, since.
func (k *kept) knows(t Title, made time.Time) bool {
	if it, ok := k.Items[t.key()]; ok {
		if it.Gone.IsZero() && it.Err == "" {
			return true
		}
		return it.Gone.After(made) || it.Gone.IsZero() && it.At.After(made)
	}
	return slices.ContainsFunc(k.Seen, func(s seen) bool { return s.key() == t.key() })
}

// Picks is what a list is made of. Decade is its first year and Genre TMDB's number; 0 is any.
type Picks struct {
	Kind   string `json:"kind"`
	Top    int    `json:"top"`
	Decade int    `json:"decade,omitempty"`
	Genre  int    `json:"genre,omitempty"`
}

// The genres left out unless one is asked for: TMDB leaves documentaries out of its own top rated films, and nobody
// means the news or a talk show by the best shows.
const (
	documentary = 99
	news        = 10763
	talk        = 10767
)

// Top is the highest rated films or shows, by TMDB's own rule: its average, of those with enough votes for one.
func Top(ctx context.Context, root string, p Picks) (Found, error) {
	out := Found{Hits: []Hit{}}
	if p.Kind != Film && p.Kind != Show || p.Top < 1 || p.Top > listMost || p.Genre < 0 || p.Decade != 0 && (p.Decade < 1900 || p.Decade > 2100) {
		return out, errors.New("Library didn't get which list")
	}
	ctx, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	a := findApps(ctx, root)
	if a.trouble != "" {
		out.Trouble = a.trouble
		return out, nil
	}
	path, votes, from, to := "/api/v1/discover/movies", "300", "primaryReleaseDateGte", "primaryReleaseDateLte"
	leave := []int{documentary}
	if p.Kind == Show {
		path, votes, from, to = "/api/v1/discover/tv", "200", "firstAirDateGte", "firstAirDateLte"
		leave = []int{news, talk}
	}
	q := url.Values{"sortBy": {"vote_average.desc"}, "voteCountGte": {votes}}
	if p.Decade != 0 {
		q.Set(from, fmt.Sprintf("%d-01-01", p.Decade))
		q.Set(to, fmt.Sprintf("%d-12-31", p.Decade+9))
	}
	if p.Genre != 0 {
		q.Set("genre", strconv.Itoa(p.Genre))
		leave = nil
	}
	pages, err := discover(ctx, a.seerr, path, q, (p.Top+19)/20+2) // two more, for those left out
	if err != nil {
		return out, errors.New("The list didn't answer")
	}
	had := map[int]bool{}
	pages = slices.DeleteFunc(pages, func(r result) bool {
		again := had[r.ID]
		had[r.ID] = true
		return again || slices.ContainsFunc(r.Genres, func(g int) bool { return slices.Contains(leave, g) })
	})
	for i := range pages {
		pages[i].Type = "movie"
		if p.Kind == Show {
			pages[i].Type = "tv"
		}
	}
	out.Hits = hits(root, pages, p.Top)
	return out, nil
}

// discover reads so many pages of twenty, four at a time, in their order.
func discover(ctx context.Context, seerr app, path string, q url.Values, most int) ([]result, error) {
	type page struct {
		Total   int      `json:"totalPages"`
		Results []result `json:"results"`
	}
	read := func(n int) (p page, err error) {
		_, err = seerr.ask(ctx, http.MethodGet, path+"?"+q.Encode()+"&page="+strconv.Itoa(n), nil, &p)
		return
	}
	first, err := read(1)
	if err != nil {
		return nil, err
	}
	got, errs := make([]page, max(1, min(most, first.Total))), make([]error, max(1, min(most, first.Total)))
	got[0] = first
	var all sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := 1; i < len(got); i++ {
		all.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			got[i], errs[i] = read(i + 1)
		})
	}
	all.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	var out []result
	for _, p := range got {
		out = append(out, p.Results...)
	}
	return out, nil
}
