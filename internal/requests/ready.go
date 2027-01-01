package requests

// Ready to watch: the household is told once something asked for can be played. Seerr's word isn't enough for it: a
// file Radarr or Sonarr has counts as available there before Jellyfin has read it. Jellyfin having it is.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	// readyEvery is between two looks, and how long a show's episodes have to stay as many: Jellyfin reads them one by one.
	readyEvery = 5 * time.Minute
	// listsHour is when what came from lists is told of, together, once a day.
	listsHour = 18
)

// readyLooks is how often Jellyfin is asked for one that arrived and isn't there: so many looks, each this long after
// the last; then never. Only a look it answered counts.
var readyLooks = []struct {
	looks int
	every time.Duration
}{{12, readyEvery}, {46, 30 * time.Minute}, {144, time.Hour}} // an hour, a day, a week

// readyKept is data/ready.json: numbers, never names.
type readyKept struct {
	// Began: what had arrived by then is never told of.
	Began time.Time `json:"began,omitzero"`
	Read  time.Time `json:"read,omitzero"` // Seerr's list, last
	// Told is each one done with, and which seasons of it.
	Told map[string][]int      `json:"told,omitempty"`
	Wait map[string]*readyWait `json:"wait,omitempty"`
	// Lists is what is ready from lists and not told of yet; ListsAt when that last was.
	Lists   []string  `json:"lists,omitempty"`
	ListsAt time.Time `json:"lists_at,omitzero"`
}

// readyWait is one that arrived and that Jellyfin hasn't.
type readyWait struct {
	Looks    int       `json:"looks"`
	Next     time.Time `json:"next"`
	Episodes int       `json:"episodes,omitempty"` // of the seasons asked for, at the last look
}

// Ready is what to tell of now: One asked for by itself, Lists from Add a list.
type Ready struct{ One, Lists []string }

func readyPath(root string) string { return filepath.Join(root, "data", "ready.json") }

func loadReady(root string) (r readyKept) {
	b, _ := lockedfile.Read(readyPath(root))
	_ = json.Unmarshal(b, &r)
	if r.Told == nil {
		r.Told = map[string][]int{}
	}
	if r.Wait == nil {
		r.Wait = map[string]*readyWait{}
	}
	return r
}

// ForgetReady is for when nobody wants to be told: turned on again, it starts with what arrives from then on.
func ForgetReady(root string) error {
	if err := os.Remove(readyPath(root)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// LookReady is the agent's every minute: what can be watched since the last one. onWay is whether Seerr has anything on
// its way; without that, and with nothing kept that is, no app is asked. It is written down before it is given back, so
// that nothing is told of twice.
func LookReady(ctx context.Context, root string, a apps, jellyfin, key string, onWay bool, now time.Time) (Ready, error) {
	r := loadReady(root)
	before, _ := json.Marshal(r)
	k := load(root)
	var bad error
	if now.Sub(r.Read) >= readyEvery || now.Before(r.Read) {
		if r.Began.IsZero() || onWay || comes(k) || r.nameless(k) || len(r.due(arrivedNow(k, wiring.LoadBest(wiring.BestPath(root))), now)) > 0 {
			if a.trouble != "" {
				return Ready{}, nil
			}
			if bad = keep(ctx, root, a); bad == nil {
				k = load(root)
				bad = r.look(ctx, root, k, app{jellyfin, key}, now)
			}
			if bad == nil && r.nameless(k) {
				_ = fromSeerr(ctx, root, a.seerr, 1<<20) // else it is told of once its name is there
				k = load(root)
			}
			if bad != nil {
				r = loadReady(root) // it all goes on from where it was
			}
			r.Read = now.UTC()
		}
	}
	out := r.tell(k, now)
	if after, _ := json.Marshal(r); string(after) != string(before) {
		if err := lockedfile.Write(readyPath(root), append(after, '\n'), 0o600); err != nil {
			return Ready{}, err
		}
	}
	return out, bad
}

// due is those that arrived, nobody was told of, and Jellyfin is to be asked for now.
func (r *readyKept) due(here map[string]seen, now time.Time) (out []seen) {
	for key, s := range here {
		if _, ok := r.untold(s); !ok {
			continue
		}
		if w := r.Wait[key]; w == nil || !now.Before(w.Next) {
			out = append(out, s)
		}
	}
	return out
}

// comes is whether anything kept is still on its way.
func comes(k kept) bool {
	there := map[string]bool{}
	for _, s := range k.Seen {
		there[s.key()] = true
	}
	for key, it := range k.Items {
		if it.Gone.IsZero() && it.Err == "" && !there[key] {
			return true
		}
	}
	return slices.ContainsFunc(k.Seen, func(s seen) bool {
		return s.Status != reqDeclined && s.Status != reqDone && s.Media != mediaHere && s.Media != mediaGone && k.Items[s.key()].Gone.IsZero()
	})
}

// arrivedNow is each one that arrived, with the seasons asked for.
func arrivedNow(k kept, best wiring.Best) map[string]seen {
	out := map[string]seen{}
	for _, s := range k.Seen {
		if it, mine := k.Items[s.key()]; mine && (!it.Gone.IsZero() || it.Err != "") {
			continue
		}
		var row Row
		// One of a show's seasons being filed isn't all that was asked for: that is Seerr's to say.
		if s.Kind == Show && s.Media != mediaHere && s.Status != reqDone || !stand(&row, s, best) || row.State != Arrived {
			continue
		}
		out[s.key()] = s
	}
	return out
}

// untold is the seasons of s nobody was told of; whether there is anything to tell at all.
func (r *readyKept) untold(s seen) ([]int, bool) {
	told, ok := r.Told[s.key()]
	if !ok {
		return s.Seasons, true
	}
	var out []int
	for _, n := range s.Seasons {
		if !slices.Contains(told, n) {
			out = append(out, n)
		}
	}
	return out, len(out) > 0
}

func (r *readyKept) done(s seen) {
	r.Told[s.key()] = append([]int{}, s.Seasons...)
	delete(r.Wait, s.key())
}

func (r *readyKept) look(ctx context.Context, root string, k kept, jelly app, now time.Time) error {
	here := arrivedNow(k, wiring.LoadBest(wiring.BestPath(root)))
	if r.Began.IsZero() {
		r.Began = now.UTC()
		for _, s := range here {
			r.done(s)
		}
		return nil
	}
	asked := map[string]bool{}
	for _, s := range k.Seen {
		asked[s.key()] = true
	}
	for key := range r.Told { // taken back: asked for again, it is told of again
		if !asked[key] {
			delete(r.Told, key)
		}
	}
	for key := range r.Wait {
		if _, ok := here[key]; !ok {
			delete(r.Wait, key)
		}
	}
	due := r.due(here, now)
	if len(due) == 0 {
		return nil
	}
	has, err := inJellyfin(ctx, jelly)
	if err != nil {
		return err
	}
	for _, s := range due {
		w := r.Wait[s.key()]
		if w == nil {
			w = &readyWait{}
			r.Wait[s.key()] = w
		}
		seasons, _ := r.untold(s)
		ready := len(has[s.key()]) > 0
		if ready && s.Kind == Show {
			episodes, all, err := episodesOf(ctx, jelly, has[s.key()], seasons)
			if err != nil {
				return err
			}
			ready = all && episodes == w.Episodes
			w.Episodes = episodes
		}
		if ready {
			r.done(s)
			r.Lists = append(r.Lists, s.key()) // told apart in tell
			continue
		}
		w.Looks++
		if w.Next = nextLook(w.Looks, now); w.Next.IsZero() {
			r.done(s) // it can't match it: enough
		}
	}
	return nil
}

// nextLook is after so many looks; zero for never.
func nextLook(looks int, now time.Time) time.Time {
	for _, l := range readyLooks {
		if looks < l.looks {
			return now.Add(l.every - 10*time.Second).UTC() // the agent's minute isn't exact
		}
		looks -= l.looks
	}
	return time.Time{}
}

// tell takes what is to be told of now out of Lists: at once what was asked for by itself, in the evening what came
// from a list.
func (r *readyKept) tell(k kept, now time.Time) (out Ready) {
	local := now.Local()
	evening := time.Date(local.Year(), local.Month(), local.Day(), listsHour, 0, 0, 0, local.Location())
	due := !local.Before(evening) && r.ListsAt.Before(evening)
	var stay []string
	for _, key := range r.Lists {
		it, mine := k.Items[key]
		t := it.Title
		if !mine {
			t = k.Titles[key]
		}
		switch {
		case !it.Gone.IsZero() || !mine && !k.asked(key): // taken back since
		case t.Title == "":
			stay = append(stay, key)
		case !it.List:
			out.One = append(out.One, t.name())
		case due:
			out.Lists = append(out.Lists, t.name())
		default:
			stay = append(stay, key)
		}
	}
	r.Lists = stay
	if len(out.Lists) > 0 {
		r.ListsAt = now.UTC()
	}
	slices.Sort(out.One)
	slices.Sort(out.Lists)
	return out
}

// nameless is whether one that is ready has no name to tell of it by yet.
func (r *readyKept) nameless(k kept) bool {
	return slices.ContainsFunc(r.Lists, func(key string) bool {
		_, mine := k.Items[key]
		return !mine && k.Titles[key].Title == "" && k.asked(key)
	})
}

// asked is whether Seerr has one on its list.
func (k kept) asked(key string) bool {
	return slices.ContainsFunc(k.Seen, func(s seen) bool { return s.key() == key })
}

func (t Title) name() string {
	if t.Year == 0 {
		return t.Title
	}
	return fmt.Sprintf("%s (%d)", t.Title, t.Year)
}

type jellyItems struct {
	Items []struct {
		ID     string            `json:"Id"`
		Type   string            `json:"Type"`
		IDs    map[string]string `json:"ProviderIds"`
		Season *int              `json:"ParentIndexNumber"`
		Where  string            `json:"LocationType"`
	} `json:"Items"`
}

func (a app) jellyItems(ctx context.Context, q url.Values) (out jellyItems, err error) {
	q.Set("Recursive", "true")
	q.Set("EnableImages", "false")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.url, "/")+"/Items?"+q.Encode(), nil)
	if err != nil {
		return out, errJellyfin
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+a.key+`"`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return out, errJellyfin
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, most)).Decode(&out) != nil {
		return out, errJellyfin
	}
	return out, nil
}

var errJellyfin = errors.New("Jellyfin isn't answering")

// inJellyfin is every film and show Jellyfin has with a number at TMDB, by Title.key, with its own IDs: one it has in
// two libraries has two.
func inJellyfin(ctx context.Context, jelly app) (map[string][]string, error) {
	got, err := jelly.jellyItems(ctx, url.Values{"IncludeItemTypes": {"Movie,Series"}, "Fields": {"ProviderIds"}})
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, it := range got.Items {
		kind := map[string]string{"Movie": Film, "Series": Show}[it.Type]
		for by, id := range it.IDs {
			if n, err := strconv.Atoi(id); err == nil && strings.EqualFold(by, "tmdb") && kind != "" {
				key := Title{Kind: kind, ID: n}.key()
				out[key] = append(out[key], it.ID)
			}
		}
	}
	return out, nil
}

// episodesOf is how many episodes of these seasons Jellyfin can play, and whether each season has one.
func episodesOf(ctx context.Context, jelly app, shows []string, seasons []int) (n int, all bool, err error) {
	has := map[int]bool{}
	for _, id := range shows {
		got, err := jelly.jellyItems(ctx, url.Values{"ParentId": {id}, "IncludeItemTypes": {"Episode"}})
		if err != nil {
			return 0, false, err
		}
		for _, e := range got.Items {
			// Virtual: one it only knows of.
			if e.Season != nil && e.Where != "Virtual" && (len(seasons) == 0 || slices.Contains(seasons, *e.Season)) {
				has[*e.Season] = true
				n++
			}
		}
	}
	for _, s := range seasons {
		if !has[s] {
			return n, false, nil
		}
	}
	return n, n > 0, nil
}
