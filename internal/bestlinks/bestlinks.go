// Package bestlinks picks the best release TorBox has ready for a film or
// a season wanted. What it picks is only ever played as a link, so the
// limits a quality profile sets for files kept on the drive (no Remux, no
// 4K, a largest size) don't count here; the app's other reasons to turn a
// release down (the wrong film, a blocked group) do.
package bestlinks

import (
	"bytes"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Quality is a release's or a file's quality, as the apps say it, and Raw,
// to hand back to them.
type Quality struct {
	Name       string
	Resolution int
	Raw        json.RawMessage
}

// UnmarshalJSON reads {"quality": {"name": …, "resolution": …}, …}.
func (q *Quality) UnmarshalJSON(data []byte) error {
	var v struct {
		Quality struct {
			Name       string `json:"name"`
			Resolution int    `json:"resolution"`
		} `json:"quality"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	q.Name, q.Resolution, q.Raw = v.Quality.Name, v.Quality.Resolution, bytes.Clone(data)
	return nil
}

// Grade is the quality's grade (Grade).
func (q Quality) Grade(top int) int { return Grade(q.Name, q.Resolution, top) }

// Release is one of Sonarr's or Radarr's search results (GET release).
type Release struct {
	GUID          string   `json:"guid"`
	IndexerID     int      `json:"indexerId"`
	Protocol      string   `json:"protocol"`
	Title         string   `json:"title"`
	InfoHash      string   `json:"infoHash"`
	MagnetURL     string   `json:"magnetUrl"`
	Size          int64    `json:"size"`
	Quality       Quality  `json:"quality"`
	Rejections    []string `json:"rejections"`
	MappedMovieID int      `json:"mappedMovieId"`
	Episodes      []struct {
		ID int `json:"id"`
	} `json:"mappedEpisodeInfo"`
}

var (
	never    = regexp.MustCompile(`(?i)raw-?hd|br-?disk|unknown|cam|telesync|telecine|workprint|dvdscr|regional`)
	flat     = regexp.MustCompile(`(?i)\b(3d|h-?sbs|half-?(sbs|ou))\b`)
	foreign  = regexp.MustCompile(`(?i)\b(multi|dual|truefrench|french|vff|vostfr|german|ita(lian)?|spanish|latino|castellano|russian|rus|hindi|polish|pl|dubbed)\b`)
	magnet   = regexp.MustCompile(`(?i)btih:([0-9a-z]+)`)
	hexHash  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	overlook = regexp.MustCompile(`(?i)existing file|disk space|free space|not monitored|same torrent hash|recent grab|in queue|seeder|is not wanted in profile|larger than maximum|smaller than minimum`)
)

// Grade is how good a quality is, best highest, up to a resolution; 0 is
// one never taken: a film shot off a screen, a disc image, an unknown one,
// and anything under 720p, which is left to the app's own search.
func Grade(name string, resolution, top int) int {
	if resolution > top || resolution < 720 || never.MatchString(name) {
		return 0
	}
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "remux") && resolution >= 2160:
		return 90
	case strings.Contains(n, "remux"):
		return 80
	}
	kind := 1
	if strings.Contains(n, "bluray") {
		kind = 3
	} else if strings.Contains(n, "web") {
		kind = 2
	}
	switch {
	case resolution >= 2160:
		return 60 + kind
	case resolution >= 1080:
		return 40 + kind
	}
	return 20 + kind
}

// Hash is the release's infohash in lower-case hex; "" when it doesn't say.
func (r Release) Hash() string {
	h := r.InfoHash
	if h == "" {
		if m := magnet.FindStringSubmatch(r.MagnetURL + " " + r.GUID); m != nil {
			h = m[1]
		}
	}
	if len(h) == 32 {
		if b, err := base32.StdEncoding.DecodeString(strings.ToUpper(h)); err == nil {
			h = hex.EncodeToString(b)
		}
	}
	if h = strings.ToLower(h); !hexHash.MatchString(h) {
		return ""
	}
	return h
}

// Hashes are the releases' infohashes, each once, to ask TorBox about.
func Hashes(rels []Release) []string {
	var out []string
	for _, r := range rels {
		if h := r.Hash(); h != "" && r.Protocol == "torrent" {
			out = append(out, h)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Pick is a release worth sending, and what it fills.
type Pick struct {
	Release Release
	Hash    string
	Covers  []int // the wanted episodes it holds, or the film
}

// Choose is the releases to send for what's wanted (a film's id, or a
// season's episodes', each with the grade it has now, 0 with none), of
// those TorBox has ready: the best quality first, each bettering something
// those before it don't.
func Choose(rels []Release, ready map[string]bool, wanted map[int]int, top int) []Pick {
	var all []Pick
	for _, r := range rels {
		h := r.Hash()
		if r.Protocol != "torrent" || h == "" || !ready[h] || flat.MatchString(r.Title) || r.Quality.Grade(top) == 0 {
			continue
		}
		if slices.ContainsFunc(r.Rejections, func(why string) bool { return !overlook.MatchString(why) }) {
			continue
		}
		has := []int{r.MappedMovieID}
		for _, e := range r.Episodes {
			has = append(has, e.ID)
		}
		var covers []int
		for id, now := range wanted {
			if id > 0 && now < r.Quality.Grade(top) && slices.Contains(has, id) {
				covers = append(covers, id)
			}
		}
		slices.Sort(covers)
		if len(covers) > 0 {
			all = append(all, Pick{r, h, covers})
		}
	}
	slices.SortStableFunc(all, func(a, b Pick) int { return better(a, b, top) })
	var out []Pick
	filled := map[int]bool{}
	for _, p := range all {
		p.Covers = slices.DeleteFunc(p.Covers, func(id int) bool { return filled[id] })
		if len(p.Covers) == 0 {
			continue
		}
		for _, id := range p.Covers {
			filled[id] = true
		}
		out = append(out, p)
	}
	return out
}

// better orders two picks: the quality, then not a foreign edition, then
// more of what's wanted, then more data an episode.
func better(a, b Pick, top int) int {
	if d := b.Release.Quality.Grade(top) - a.Release.Quality.Grade(top); d != 0 {
		return d
	}
	if x, y := foreign.MatchString(a.Release.Title), foreign.MatchString(b.Release.Title); x != y {
		if x {
			return 1
		}
		return -1
	}
	if d := len(b.Covers) - len(a.Covers); d != 0 {
		return d
	}
	each := func(p Pick) int64 { return p.Release.Size / int64(max(1, len(p.Release.Episodes))) }
	switch x, y := each(a), each(b); {
	case x > y:
		return -1
	case x < y:
		return 1
	}
	return 0
}
