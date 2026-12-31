package requests

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Missing is a show with episodes that aired and aren't here, whoever asked for it. It is all from what the best
// versions keep: Sonarr isn't asked.
type Missing struct {
	ID     int    `json:"id"` // Sonarr's number
	Title  string `json:"title"`
	Poster string `json:"poster,omitempty"` // for Poster, when it was asked for in Seerr
	// Seasons is each with something missing, the first one first; 0 is the specials.
	Seasons []MissingSeason `json:"seasons"`
}

// MissingSeason is what a season lacks, and how looking for it goes.
type MissingSeason struct {
	Season   int       `json:"season"`
	Episodes int       `json:"episodes"`
	Coming   bool      `json:"coming,omitempty"` // a copy is on its way
	Why      string    `json:"why,omitempty"`    // wiring.Why…; empty when it wasn't looked for yet
	Next     time.Time `json:"next,omitzero"`
	Look     bool      `json:"look,omitempty"` // to be looked for within a minute
}

func seasonKey(show, season int) string { return fmt.Sprintf("season-%d-%d", show, season) }

// missing is every show with a gap, by name, without the seasons a request in rows already stands for.
func missing(k kept, best wiring.Best, asked []string, rows []Row) []Missing {
	if !best.On {
		return nil // nothing keeps count then, and what was kept is old
	}
	said, name := map[string]bool{}, map[int]Title{}
	for _, s := range k.Seen {
		if s.Kind != Show || s.Arr == 0 {
			continue
		}
		name[s.Arr] = k.Titles[s.key()]
		if it, ok := k.Items[s.key()]; ok {
			name[s.Arr] = it.Title
		}
		if slices.ContainsFunc(rows, func(r Row) bool {
			return r.key() == s.key() && slices.Contains([]string{Approval, Again, Coming, Looking}, r.State)
		}) {
			for _, n := range s.Seasons {
				said[seasonKey(s.Arr, n)] = true
			}
		}
	}
	at := map[int]int{}
	var out []Missing
	for key, t := range best.Titles {
		p := strings.Split(key, "-")
		if len(p) != 3 || p[0] != "season" || said[key] || t.Name == "" || len(t.Missing) == 0 {
			continue
		}
		show, err := strconv.Atoi(p[1])
		if err != nil {
			continue
		}
		i, ok := at[show]
		if !ok {
			i = len(out)
			at[show], out = i, append(out, Missing{ID: show, Title: t.Name, Poster: name[show].Poster})
		}
		out[i].Seasons = append(out[i].Seasons, MissingSeason{Season: t.Season, Episodes: len(t.Missing), Coming: len(t.Sent) > 0, Why: t.Why, Next: t.Next, Look: slices.Contains(asked, key)})
	}
	for _, m := range out {
		slices.SortFunc(m.Seasons, func(a, b MissingSeason) int { return cmp.Compare(a.Season, b.Season) })
	}
	slices.SortFunc(out, func(a, b Missing) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// LookMissing has a show's missing episodes looked for now, in the best versions' next round.
func LookMissing(root string, show int) error {
	best := wiring.BestPath(root)
	var keys []string
	for key, t := range wiring.LoadBest(best).Titles {
		if strings.HasPrefix(key, fmt.Sprintf("season-%d-", show)) && len(t.Missing) > 0 {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return errors.New("Nothing of it is missing any more")
	}
	slices.Sort(keys)
	return wiring.AskFor(best, keys...)
}

// lookAll is the name of the list Look for all makes.
const lookAll = "Missing episodes"

// LookForAll has everything on the page's Missing episodes looked for, a season at a time, as a list is asked for.
func LookForAll(root, by string, now time.Time) error {
	b := batch{ID: strconv.FormatInt(now.UnixNano(), 36), Name: lookAll, By: by, At: now.UTC()}
	for _, m := range Kept(root).Missing {
		for _, s := range m.Seasons {
			if !s.Coming {
				b.Looks = append(b.Looks, seasonKey(m.ID, s.Season))
			}
		}
	}
	if b.Of = len(b.Looks); b.Of == 0 {
		return errors.New("Nothing is missing that isn't on its way")
	}
	return update(root, func(k *kept) {
		if !slices.ContainsFunc(k.Lists, func(b batch) bool { return len(b.Looks) > 0 }) { // pressed on two devices
			k.Lists = append(k.Lists, b)
		}
	})
}
