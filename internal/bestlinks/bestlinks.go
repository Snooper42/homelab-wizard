// Package bestlinks picks the best release TorBox has ready for a film or
// a season wanted. What it picks is only ever played as a link, so the
// limits a quality profile sets for files kept on the drive (no Remux, no
// 4K, a largest size) don't count here; the app's other reasons to turn a
// release down (the wrong film, a blocked group) do.
package bestlinks

import (
	"bytes"
	"cmp"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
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

	// What Sonarr reads in the title, for a show it can't place it in (Claim).
	Languages json.RawMessage `json:"languages"`
	Series    string          `json:"seriesTitle"`
	Season    int             `json:"seasonNumber"`
	Numbers   []int           `json:"episodeNumbers"`
	Full      bool            `json:"fullSeason"`
	Published time.Time       `json:"publishDate"`
	Show      int             `json:"mappedSeriesId"`
	// Claimed is one Claim or Packs placed: Sonarr has to be told what it is for.
	Claimed bool `json:"-"`
	// Pack is one of several seasons (Packs).
	Pack bool `json:"-"`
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

// unplaced is what Sonarr says of a title it knows no show for.
var unplaced = regexp.MustCompile(`(?i)^unknown series$`)

// Claim places the releases Sonarr knows no show for, as it does with one
// too new to have its other names yet: they were found searching for this
// show, and one titled as the show is, in the season looked for, is its.
// began is the year the show began; numbers are the season's episodes, by
// their number.
func Claim(rels []Release, show string, began, season int, numbers map[int]int) {
	name, y := plainShow(show)
	since := cmp.Or(y, began)
	for i := range rels {
		r := &rels[i]
		its, ry := plainShow(r.Series)
		if name == "" || its != name || len(r.Episodes) > 0 || r.Season != season || !slices.ContainsFunc(r.Rejections, unplaced.MatchString) {
			continue
		}
		// Two shows can share a name. A year has to be this show's; with none, the show has to have been new when the
		// release came, as an older one's releases are from before it.
		if ry != 0 && ry != since || ry == 0 && (since == 0 || r.Published.Year() < since || r.Published.Year() > since+1) {
			continue
		}
		var ids []int
		for _, n := range r.Numbers {
			if numbers[n] == 0 {
				ids = nil // an episode this season hasn't: another show, or another count
				break
			}
			ids = append(ids, numbers[n])
		}
		if r.Full && len(r.Numbers) == 0 {
			ids = slices.Sorted(maps.Values(numbers))
		}
		if len(ids) == 0 {
			continue
		}
		for _, id := range ids {
			r.Episodes = append(r.Episodes, struct {
				ID int `json:"id"`
			}{id})
		}
		r.Rejections = slices.DeleteFunc(slices.Clone(r.Rejections), unplaced.MatchString)
		r.Claimed = true
	}
}

// severalSeasons is what Sonarr says of a release of more than one season,
// which it never takes by itself, and wrongSeason of one whose first season
// isn't the one looked for.
var (
	severalSeasons = regexp.MustCompile(`(?i)^multi-season release`)
	wrongSeason    = regexp.MustCompile(`(?i)^wrong season$`)
	seasonRange    = regexp.MustCompile(`(?i)\b(?:s|(?:seasons?|series|saison|stagione)[ ._]*)(\d{1,2})[ ._]*(?:-|–|to|thru|through|&|and)?[ ._]*(?:s|(?:seasons?|series|saison|stagione)[ ._]*)?(\d{1,2})\b`)
)

// Packs places the show's releases of several seasons, a whole run of it
// say, in the season looked for, when their title says they hold it. ids are
// that season's episodes. Only what plays in one is filed, so a title that
// says too much does no harm.
func Packs(rels []Release, show, season int, ids []int) {
	for i := range rels {
		r := &rels[i]
		if len(ids) == 0 || r.Show != show || !slices.ContainsFunc(r.Rejections, severalSeasons.MatchString) {
			continue
		}
		m := seasonRange.FindStringSubmatch(r.Title)
		if m == nil {
			continue
		}
		first, _ := strconv.Atoi(m[1])
		last, _ := strconv.Atoi(m[2])
		if season < first || season > last {
			continue
		}
		r.Episodes = nil
		for _, id := range ids {
			r.Episodes = append(r.Episodes, struct {
				ID int `json:"id"`
			}{id})
		}
		r.Rejections = slices.DeleteFunc(slices.Clone(r.Rejections), func(why string) bool {
			return severalSeasons.MatchString(why) || wrongSeason.MatchString(why)
		})
		r.Claimed, r.Pack = true, true
	}
}

// year is the one at a title's end that tells two shows of a name apart.
var year = regexp.MustCompile(`[ ._(]+((?:19|20)\d\d)\)?$`)

// SameName is whether two shows share a name, but for the year that tells
// them apart.
func SameName(a, b string) bool {
	x, _ := plainShow(a)
	y, _ := plainShow(b)
	return x != "" && x == y
}

// plainShow is a show's title in letters and digits alone, and the year it
// ends with; 0 with none.
func plainShow(s string) (string, int) {
	s, y := strings.TrimSpace(strings.ToLower(s)), 0
	if m := year.FindStringSubmatch(s); m != nil {
		s = strings.TrimSuffix(s, m[0])
		y, _ = strconv.Atoi(m[1])
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, strings.ReplaceAll(s, "&", "and")), y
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
// more of what's wanted, then not a pack of several seasons (its size says
// nothing of an episode's), then more data an episode.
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
	if x, y := a.Release.Pack, b.Release.Pack; x != y {
		if x {
			return 1
		}
		return -1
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
