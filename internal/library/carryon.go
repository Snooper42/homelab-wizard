// What the owner is partway through: films and shows from Jellyfin, audiobooks and podcasts from Audiobookshelf, the
// last touched first, each opening where it was left. Only read. Jellyfin knows everyone's; only the administrator's
// is shown, never what somebody else here watches. Audiobookshelf answers for the person its key is.

package library

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// TidyCarry is one thing started and not finished.
type TidyCarry struct {
	Kind  string `json:"kind"` // movies, tv, audiobooks or podcasts
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	Art   string `json:"art,omitempty"` // a data: URL
	// Percent is how far in, and Left the minutes left; 0 when its app doesn't say.
	Percent int `json:"percent,omitempty"`
	Left    int `json:"left,omitempty"`
	// App has it, at Path under its address.
	App  string `json:"app"`
	Path string `json:"path"`

	at  int64
	art func() string
}

// shelfAt is Audiobookshelf's address and API key here ("" when Settings has no key). A test sets its own.
var shelfAt = func(root string) (string, string) {
	env := core.Env(root)
	key := strings.TrimSpace(env["AUDIOBOOKSHELF_API_KEY"])
	if key == "" {
		return "", ""
	}
	port := strings.TrimSpace(env["AUDIOBOOKSHELF_PORT"])
	if port == "" {
		port = "13378"
	}
	return "http://127.0.0.1:" + port, key
}

const (
	carryMost = 6
	// carryFor is how long one left alone stays: past it, it was given up.
	carryFor = 60 * 24 * time.Hour
)

// CarryOn is what was left partway, the latest first. An app that doesn't answer leaves its own out.
func CarryOn(root string) []TidyCarry {
	out := []TidyCarry{}
	var both [2][]TidyCarry
	var wait sync.WaitGroup
	wait.Add(2)
	go func() { defer wait.Done(); both[0] = carryJellyfin(root) }()
	go func() { defer wait.Done(); both[1] = carryShelf(root) }()
	wait.Wait()
	since := time.Now().Add(-carryFor).Unix()
	for _, c := range append(both[0], both[1]...) {
		if c.at >= since {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b TidyCarry) int { return int(b.at - a.at) })
	out = out[:min(len(out), carryMost)]
	// Each one's picture, all at once.
	for i := range out {
		wait.Add(1)
		go func() { defer wait.Done(); out[i].Art = out[i].art() }()
	}
	wait.Wait()
	return out
}

func carryJellyfin(root string) []TidyCarry {
	base, key := jellyfinAt(root)
	if base == "" {
		return nil
	}
	var users []struct {
		ID     string `json:"Id"`
		Active string `json:"LastActivityDate"`
		Policy struct {
			Admin bool `json:"IsAdministrator"`
		} `json:"Policy"`
	}
	if get(base+"/Users", key, 4<<20, &users) != nil {
		return nil
	}
	// The administrator who was there last, when there are several.
	me, last := "", ""
	for _, u := range users {
		if u.Policy.Admin && (me == "" || u.Active > last) {
			me, last = u.ID, u.Active
		}
	}
	if me == "" {
		return nil
	}
	q := url.Values{"userId": {me}, "Recursive": {"true"}, "IncludeItemTypes": {"Movie,Episode"}, "Filters": {"IsResumable"},
		"SortBy": {"DatePlayed"}, "SortOrder": {"Descending"}, "Limit": {"12"}, "EnableUserData": {"true"}, "EnableImages": {"false"}}
	var body struct {
		Items []struct {
			ID      string `json:"Id"`
			Name    string `json:"Name"`
			Type    string `json:"Type"`
			Year    int    `json:"ProductionYear"`
			Series  string `json:"SeriesName"`
			Show    string `json:"SeriesId"`
			Season  int    `json:"ParentIndexNumber"`
			Episode int    `json:"IndexNumber"`
			Ticks   int64  `json:"RunTimeTicks"`
			Seen    struct {
				Ticks   int64   `json:"PlaybackPositionTicks"`
				Percent float64 `json:"PlayedPercentage"`
				Last    string  `json:"LastPlayedDate"`
			} `json:"UserData"`
		} `json:"Items"`
	}
	if get(base+"/Items?"+q.Encode(), key, 8<<20, &body) != nil {
		return nil
	}
	var out []TidyCarry
	shows := map[string]bool{}
	for _, it := range body.Items {
		at, err := time.Parse(time.RFC3339Nano, it.Seen.Last)
		if it.ID == "" || err != nil || it.Series != "" && shows[it.Show] {
			continue
		}
		c := TidyCarry{Kind: "movies", Title: it.Name, App: "jellyfin", Path: "/web/#/details?id=" + url.QueryEscape(it.ID),
			Percent: int(it.Seen.Percent), at: at.Unix()}
		if it.Ticks > it.Seen.Ticks {
			c.Left = int((it.Ticks - it.Seen.Ticks) / 600_000_000)
		}
		picture := it.ID
		if it.Type == "Episode" {
			// One line a show: its latest episode.
			shows[it.Show] = true
			c.Kind, c.Title, c.Sub = "tv", it.Series, fmt.Sprintf("S%d E%d", it.Season, it.Episode)
			picture = it.Show
		} else if it.Year > 0 {
			c.Sub = fmt.Sprint(it.Year)
		}
		c.art = carryArt(base+"/Items/"+url.PathEscape(picture)+"/Images/Primary?maxWidth=240&quality=80", "X-Emby-Token", key)
		if out = append(out, c); len(out) == carryMost {
			break
		}
	}
	return out
}

// carryArt reads a small picture as a data: URL, "" when there is none.
func carryArt(u, header, key string) func() string {
	return func() string {
		var img []byte
		if fetch(u, header, key, 1<<20, &img) != nil {
			return ""
		}
		kind := http.DetectContentType(img)
		if !strings.HasPrefix(kind, "image/") {
			return ""
		}
		return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(img)
	}
}

func carryShelf(root string) []TidyCarry {
	base, key := shelfAt(root)
	if base == "" {
		return nil
	}
	ask := func(path string, into any) error {
		return fetch(base+path, "Authorization", "Bearer "+key, 8<<20, into)
	}
	var me struct {
		Progress []struct {
			Item     string  `json:"libraryItemId"`
			Episode  string  `json:"episodeId"`
			Part     float64 `json:"progress"`
			Now      float64 `json:"currentTime"`
			Long     float64 `json:"duration"`
			Finished bool    `json:"isFinished"`
			Hidden   bool    `json:"hideFromContinueListening"`
			Last     int64   `json:"lastUpdate"` // milliseconds
		} `json:"mediaProgress"`
	}
	var got struct {
		Items []struct {
			ID    string `json:"id"`
			Media struct {
				About struct {
					Title  string `json:"title"`
					Author string `json:"authorName"`
				} `json:"metadata"`
			} `json:"media"`
			Episode struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"recentEpisode"`
		} `json:"libraryItems"`
	}
	if ask("/api/me", &me) != nil || ask("/api/me/items-in-progress?limit=12", &got) != nil {
		return nil
	}
	var out []TidyCarry
	for _, it := range got.Items {
		for _, p := range me.Progress {
			if it.ID == "" || p.Item != it.ID || p.Episode != it.Episode.ID || p.Finished || p.Hidden {
				continue
			}
			c := TidyCarry{Kind: "audiobooks", Title: it.Media.About.Title, Sub: it.Media.About.Author, App: "audiobookshelf", Path: "/item/" + url.PathEscape(it.ID),
				Percent: int(p.Part * 100), Left: max(0, int((p.Long-p.Now)/60)), at: p.Last / 1000,
				art: carryArt(base+"/api/items/"+url.PathEscape(it.ID)+"/cover?width=240", "Authorization", "Bearer "+key)}
			if it.Episode.ID != "" {
				c.Kind, c.Title, c.Sub = "podcasts", it.Episode.Title, it.Media.About.Title
			}
			out = append(out, c)
			break
		}
	}
	return out
}
