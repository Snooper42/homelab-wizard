package library

import (
	"slices"
	"sort"
	"strings"
	"time"
)

// TidyNew is one thing lately added to a library, with its cover, for Library's front page.
type TidyNew struct {
	Kind string   `json:"kind"`
	Item TidyItem `json:"item"`
	Art  string   `json:"art"` // a data: URL, newEdge pixels on its long side
}

const (
	newFor  = 30 * 24 * time.Hour // how long a thing is new
	newMost = 12                  // the most shown, and
	newEach = 4                   // of one library while others have some too: a disc ripped a day would fill the row
	newEdge = 240                 // drawn up to 108 high, sharp on a Retina screen
)

// Newest is what the libraries were given in the last month, newest first: only what has a cover to show. Podcasts
// (an episode most days) and games (their art is RomM's) aren't in it, nor a library that can't be read now.
func Newest(root string) []TidyNew {
	type one struct {
		kind string
		it   TidyItem
	}
	var all []one
	since := time.Now().Add(-newFor).Unix()
	for _, kind := range []string{"movies", "tv", "music", "books", "audiobooks", "comics"} {
		folder, err := collectionFolder(root, kind)
		if err != nil {
			continue
		}
		items, err := collection(folder, kind)
		if err != nil {
			continue
		}
		var jelly map[string]string
		if kind == "movies" || kind == "tv" {
			jelly = knownPosters(root)
		}
		n := 0
		for _, it := range items { // newest first
			if it.Added < since || n == newMost {
				break
			}
			if it.Cover = it.Cover || jelly[strings.ToLower(strings.SplitN(it.ID, "/", 2)[0])] != ""; it.Cover {
				all = append(all, one{kind, it})
				n++
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].it.Added > all[j].it.Added })
	out, each := []TidyNew{}, map[string]int{}
	take := func(o one) bool {
		art := coverData(itemCover(root, o.kind, o.it.ID, newEdge))
		if art == "" {
			return false
		}
		out = append(out, TidyNew{Kind: o.kind, Item: o.it, Art: art})
		each[o.kind]++
		return true
	}
	var rest []one
	for _, o := range all {
		if len(out) == newMost {
			break
		}
		if each[o.kind] == newEach {
			rest = append(rest, o)
			continue
		}
		take(o)
	}
	for _, o := range rest {
		if len(out) == newMost {
			break
		}
		take(o)
	}
	slices.SortStableFunc(out, func(a, b TidyNew) int { return cmpInt(b.Item.Added, a.Item.Added) })
	return out
}
