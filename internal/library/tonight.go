// Something to watch tonight: films and shows nobody here has watched, by how long there is and by mood, a few at a
// time. What Jellyfin knows of each comes with what was watched (watched.go). Only read: nothing is asked of any service
// but Jellyfin on this computer, and what is picked is written nowhere.

package library

import (
	"math/rand/v2"
	"slices"
	"strings"
)

// TidyTonight is a few things to watch.
type TidyTonight struct {
	Picks []TidyPick `json:"picks"`
	// Moods are those anything here fits, in order.
	Moods []string `json:"moods"`
	// More: there are others than the ones picked and those shown before.
	More bool `json:"more,omitempty"`
	// Reading: Jellyfin is being asked now; worth asking again in a moment.
	Reading bool `json:"reading,omitempty"`
}

// TidyPick is one of them: a film, or a show from its first episode.
type TidyPick struct {
	Kind string   `json:"kind"`
	Item TidyItem `json:"item"`
	Art  string   `json:"art,omitempty"` // a data: URL, newEdge pixels on its long side
	// Minutes is how long the film, or one of the show's episodes, is; 0 when Jellyfin doesn't know.
	Minutes int    `json:"minutes,omitempty"`
	Genre   string `json:"genre,omitempty"`
}

const tonightMost = 3

// moods are the page's, each with the words of the genres that fit it.
var moods = []struct {
	name   string
	genres []string
}{
	{"Funny", []string{"comedy"}},
	{"Tense", []string{"thriller", "mystery", "crime", "suspense"}},
	{"Action", []string{"action", "adventure", "war", "western"}},
	{"Drama", []string{"drama", "romance"}},
	{"Sci-fi", []string{"science fiction", "sci-fi", "fantasy"}},
	{"Scary", []string{"horror"}},
	{"Family", []string{"family", "animation", "kids"}},
	{"Documentary", []string{"documentary", "history", "biography"}},
}

func inMood(mood string, genres []string) bool {
	i := slices.IndexFunc(moods, func(m struct {
		name   string
		genres []string
	}) bool {
		return m.name == mood
	})
	return i >= 0 && slices.ContainsFunc(genres, func(g string) bool {
		return slices.ContainsFunc(moods[i].genres, func(w string) bool { return strings.Contains(strings.ToLower(g), w) })
	})
}

// luck orders the ones that fit: by chance, the better rated a little ahead. A test sets its own.
var luck = func(rating float64) float64 {
	if rating == 0 {
		rating = 6 // unrated: neither ahead nor behind
	}
	return rating + rand.Float64()*4 // #nosec G404 -- shuffles films, nothing secret
}

// Tonight picks a few unwatched films and shows no longer than minutes (0: any) in the mood ("" any), none of them
// already shown (their "kind/id").
func Tonight(root string, minutes int, mood string, shown []string) TidyTonight {
	out := TidyTonight{Picks: []TidyPick{}, Moods: []string{}}
	if base, _ := jellyfinAt(root); base == "" {
		return out
	}
	watched := knownWatched(root)
	if watched == nil {
		out.Reading = true
		return out
	}
	about := knownAbout(root)
	type one struct {
		TidyPick
		luck float64
	}
	var fit []one
	some := map[string]bool{}
	for _, kind := range []string{"movies", "tv"} {
		folder, err := collectionFolder(root, kind)
		if err != nil {
			continue
		}
		items, err := collection(folder, kind)
		if err != nil {
			continue
		}
		for _, it := range items {
			key := strings.ToLower(strings.SplitN(it.ID, "/", 2)[0])
			if by, known := watched[key]; by || !known {
				continue
			}
			a := about[key]
			// Longer than there is, or nobody knows: not offered for a set time.
			if minutes > 0 && (a.minutes == 0 || a.minutes > minutes) {
				continue
			}
			for _, m := range moods {
				some[m.name] = some[m.name] || inMood(m.name, a.genres)
			}
			if mood != "" && !inMood(mood, a.genres) || slices.Contains(shown, kind+"/"+it.ID) {
				continue
			}
			p := TidyPick{Kind: kind, Item: it, Minutes: a.minutes}
			if len(a.genres) > 0 {
				p.Genre = a.genres[0]
			}
			fit = append(fit, one{p, luck(a.rating)})
		}
	}
	for _, m := range moods {
		if some[m.name] {
			out.Moods = append(out.Moods, m.name)
		}
	}
	slices.SortStableFunc(fit, func(a, b one) int {
		switch {
		case a.luck > b.luck:
			return -1
		case a.luck < b.luck:
			return 1
		}
		return 0
	})
	out.More = len(fit) > tonightMost
	for _, f := range fit[:min(len(fit), tonightMost)] {
		f.Art = coverData(itemCover(root, f.Kind, f.Item.ID, newEdge))
		out.Picks = append(out.Picks, f.TidyPick)
	}
	return out
}
