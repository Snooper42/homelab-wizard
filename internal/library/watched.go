// Which films and shows somebody here has watched, from Jellyfin: any person's play, finished or only started, counts.
// Only read, as the posters are. Who watched what never leaves this file, only that somebody did. With anyone's history
// unread nothing is said at all: a film is never called unwatched on half an answer.

package library

import (
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

type watchedList struct {
	at    time.Time
	by    map[string]bool       // a film's or show's folder name (lower case), each Jellyfin knows → somebody has watched it
	about map[string]jellyAbout // the same names → how long it is and what kind (tonight.go)
}

// jellyAbout is what Jellyfin knows of a film, or of a show's episodes.
type jellyAbout struct {
	minutes int
	genres  []string
	rating  float64 // out of ten; 0 unrated
}

var watches = struct {
	sync.Mutex
	by       map[string]watchedList
	fetching map[string]bool
}{by: map[string]watchedList{}, fetching: map[string]bool{}}

// knownWatched is what watchedIn last found, without waiting: one out of date is read again in the background, for the
// next page.
func knownWatched(root string) map[string]bool {
	base, key := jellyfinAt(root)
	if base == "" {
		return nil
	}
	watches.Lock()
	defer watches.Unlock()
	w, ok := watches.by[base]
	stale := !ok || time.Since(w.at) >= 15*time.Minute || w.by == nil && time.Since(w.at) >= time.Minute
	if stale && !watches.fetching[base] {
		watches.fetching[base] = true
		go func() {
			by, about := watchedIn(base, key)
			watches.Lock()
			watches.by[base] = watchedList{at: time.Now(), by: by, about: about}
			delete(watches.fetching, base)
			watches.Unlock()
		}()
	}
	return w.by
}

// knownAbout is what came with knownWatched's last answer.
func knownAbout(root string) map[string]jellyAbout {
	base, _ := jellyfinAt(root)
	watches.Lock()
	defer watches.Unlock()
	return watches.by[base].about
}

type jellyItems struct {
	Items []struct {
		ID     string   `json:"Id"`
		Series string   `json:"SeriesId"`
		Path   string   `json:"Path"`
		Type   string   `json:"Type"`
		Ticks  int64    `json:"RunTimeTicks"` // ten million a second
		Genres []string `json:"Genres"`
		Rating float64  `json:"CommunityRating"`
	} `json:"Items"`
}

// watchedIn is every film and show Jellyfin has, and whether anybody watched any of it; nil when any of it couldn't be read.
func watchedIn(base, key string) (map[string]bool, map[string]jellyAbout) {
	var users []struct {
		ID string `json:"Id"`
	}
	if get(base+"/Users", key, 4<<20, &users) != nil || len(users) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	for _, u := range users {
		for _, how := range []string{"IsPlayed", "IsResumable"} {
			q := url.Values{"userId": {u.ID}, "Recursive": {"true"}, "IncludeItemTypes": {"Movie,Episode"}, "Filters": {how}, "EnableImages": {"false"}}
			var body jellyItems
			if u.ID == "" || get(base+"/Items?"+q.Encode(), key, 64<<20, &body) != nil {
				return nil, nil
			}
			for _, it := range body.Items {
				seen[it.ID] = true
				if it.Series != "" {
					seen[it.Series] = true
				}
			}
		}
	}
	q := url.Values{"Recursive": {"true"}, "IncludeItemTypes": {"Movie,Series"}, "Fields": {"Path,Genres"}, "EnableImages": {"false"}}
	var body jellyItems
	if get(base+"/Items?"+q.Encode(), key, 32<<20, &body) != nil {
		return nil, nil
	}
	by, about := map[string]bool{}, map[string]jellyAbout{}
	for _, it := range body.Items {
		if name := folderOf(it.Path, it.Type); name != "" {
			by[name] = by[name] || seen[it.ID] // two cuts in one folder: either watched is the film watched
			about[name] = jellyAbout{minutes: int(it.Ticks / 600_000_000), genres: it.Genres, rating: it.Rating}
		}
	}
	return by, about
}

// folderOf is the name (lower case) of the folder a film's or show's Jellyfin Path is: a film's Path is its video, a
// show's its folder.
func folderOf(at, kind string) string {
	p := strings.ReplaceAll(at, "\\", "/")
	if kind == "Movie" && path.Ext(p) != "" {
		p = path.Dir(p)
	}
	if name := strings.ToLower(path.Base(p)); name != "." && name != "/" {
		return name
	}
	return ""
}
