package library

import (
	"cmp"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// TidySeason is one season of a show, its episodes in order: Number 0 is the specials, -1 a show numbered without seasons.
type TidySeason struct {
	Number   int           `json:"number"`
	Episodes []TidyEpisode `json:"episodes"`
	// Size is its videos' on the drive; a stream takes none.
	Size int64 `json:"size,omitempty"`
}

// TidyEpisode is one episode: its number (and the last, for a file that holds two), its title when one is written down,
// and what plays it, a video on the drive or a stream (a link, or a .strm file).
type TidyEpisode struct {
	Number int    `json:"number"`
	To     int    `json:"to,omitempty"`
	Title  string `json:"title,omitempty"`
	File   string `json:"file"`
	Size   int64  `json:"size,omitempty"`
	Stream bool   `json:"stream,omitempty"`
}

var (
	episodeRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,4})[ ._-]*e(\d{1,4})(?:[ ._-]*-?[ ._-]*e(\d{1,4}))?`)
	crossRe   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(\d{1,2})x(\d{2,3})(?:[^a-z0-9]|$)`)
	nfoTitle  = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	// tagRe is where a file name stops being a title: its picture, its source or its codec.
	tagRe = regexp.MustCompile(`(?i)[ ._\-\[(]+(?:\d{3,4}[pi]\b|4k\b|uhd\b|sdtv|hdtv|web[ ._-]?(?:dl|rip)?\b|blu-?ray|bdrip|dvd|remux|proper|repack|x26[45]|h\.?26[45]|hevc|av1\b).*$`)
)

// episodeOf reads a season and an episode from a path inside a show ("Season 01/Show - S01E02.mkv", "1x02.mkv").
func episodeOf(rel string) (season, first, last int, after string, ok bool) {
	name := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	if m := episodeRe.FindStringSubmatchIndex(name); m != nil {
		season, first = num(name[m[2]:m[3]]), num(name[m[4]:m[5]])
		if m[6] >= 0 {
			last = num(name[m[6]:m[7]])
		}
		return season, first, last, name[m[1]:], true
	}
	if m := crossRe.FindStringSubmatchIndex(name); m != nil {
		return num(name[m[2]:m[3]]), num(name[m[4]:m[5]]), 0, name[m[5]:], true
	}
	return 0, 0, 0, "", false
}

// titleAfter is the title a tidy file name carries after its number ("Show - S01E02 - The Pilot [1080p]"): only one set
// off by a dash, so a release's own words ("S01E02.PROPER.1080p") are never taken for one.
func titleAfter(after string) string {
	t, ok := strings.CutPrefix(after, " - ")
	if !ok {
		return ""
	}
	return strings.Trim(tagRe.ReplaceAllString(" "+t, ""), " -.")
}

// noteTitle is the title in the .nfo Sonarr or Jellyfin writes beside an episode; "" without one.
func noteTitle(video string) string {
	f, err := os.Open(strings.TrimSuffix(video, filepath.Ext(video)) + ".nfo") // #nosec G304 -- beside a file of the library's own
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return ""
	}
	if m := nfoTitle.FindSubmatch(b); m != nil {
		return strings.TrimSpace(html.UnescapeString(string(m[1])))
	}
	return ""
}

// guide is a show's seasons and episodes, from its folder: read by name alone, a link never followed and a .strm never
// opened. An episode kept twice (a video and a stream) is said once, as its video.
func guide(dir string) []TidySeason {
	seasons := map[int]map[int]TidyEpisode{}
	_ = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path != dir && (strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "@")) {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		x, link := strings.ToLower(filepath.Ext(e.Name())), e.Type()&os.ModeSymlink != 0
		if e.IsDir() || !link && !e.Type().IsRegular() || x != ".strm" && !slices.Contains(videoExts, x) || strings.Contains(strings.ToLower(e.Name()), "sample") {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		season, first, last, after, ok := episodeOf(rel)
		if !ok {
			return nil
		}
		ep := TidyEpisode{Number: first, To: last, File: filepath.ToSlash(rel), Stream: link || x == ".strm"}
		if last <= first {
			ep.To = 0
		}
		if !ep.Stream {
			if info, err := e.Info(); err == nil {
				ep.Size = info.Size()
			}
		}
		if ep.Title = noteTitle(path); ep.Title == "" {
			ep.Title = titleAfter(after)
		}
		if seasons[season] == nil {
			seasons[season] = map[int]TidyEpisode{}
		}
		had, twice := seasons[season][first]
		if twice && (!had.Stream || ep.Stream) {
			if had.Title == "" {
				had.Title = ep.Title
				seasons[season][first] = had
			}
			return nil
		}
		if ep.Title == "" {
			ep.Title = had.Title
		}
		seasons[season][first] = ep
		return nil
	})
	out := []TidySeason{}
	for n, eps := range seasons {
		s := TidySeason{Number: n}
		for _, ep := range eps {
			s.Episodes, s.Size = append(s.Episodes, ep), s.Size+ep.Size
		}
		slices.SortFunc(s.Episodes, func(a, b TidyEpisode) int { return cmp.Compare(a.Number, b.Number) })
		out = append(out, s)
	}
	// In order, the specials last.
	slices.SortFunc(out, func(a, b TidySeason) int {
		if (a.Number == 0) != (b.Number == 0) {
			return cmp.Compare(b.Number, a.Number)
		}
		return cmp.Compare(a.Number, b.Number)
	})
	return out
}
