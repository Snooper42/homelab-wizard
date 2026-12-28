package wiring

// The library itself, brought up to the best version a title at a time:
// when nothing requested is waiting, a round looks at one film or season of
// links for something better than it has, or at one whose link TorBox has
// dropped. A file on the drive is touched only when the owner had its show
// freed (space.go), and a link goes only when
// Sonarr or Radarr files another in its place, once that one plays.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/bestlinks"
)

const (
	betterAnHour = 30                  // of bestAnHour: the rest is kept for requests
	betterEvery  = 30 * 24 * time.Hour // before a title is looked at again
	freshFor     = 14 * 24 * time.Hour // after it comes out, better versions keep turning up
	freshEvery   = 6 * time.Hour       // so it's looked at again this often meanwhile
	dayApart     = 24 * time.Hour      // between looks for a link that is gone, and at a show with nothing due
	showsAtOnce  = 5                   // shows read in one round, to find a season
	seasonLinks  = 100                 // links opened in a season's folder, at most

	arriveIn   = 2 * time.Hour      // what was sent is in the library by then, or it never will be
	missesMax  = 3                  // releases in a row that didn't arrive, before a longer wait
	afterAMiss = 7 * 24 * time.Hour // that wait: as long as badFor, so they can be tried again
)

// Swap is what a release was sent for: the film, or episodes of a show.
type Swap struct {
	App     string          `json:"app,omitempty"`
	Name    string          `json:"name,omitempty"`
	Better  bool            `json:"better,omitempty"` // for a link the library had
	Drive   bool            `json:"drive,omitempty"`  // for a file on the drive (space.go)
	Said    bool            `json:"said,omitempty"`   // filed, and in Best.Done
	ID      int             `json:"id"`               // the film's or the show's
	Season  int             `json:"season,omitempty"`
	IDs     []int           `json:"ids"`
	Quality json.RawMessage `json:"quality,omitempty"` // as the search said it
	At      time.Time       `json:"at"`
}

// alsoFor is whether a pack just sent for one of a show's seasons, and not
// filed yet, can bring another of them too: it isn't sent twice.
func (s Swap) alsoFor(t wanted, now time.Time) bool {
	return s.App == t.app && s.ID == t.id && s.Season != t.season && s.Better == t.better && s.Drive == t.drive &&
		!s.Said && now.Sub(s.At) < bestFiling
}

// Look is a library title's last look.
type Look struct {
	At   time.Time `json:"at"`
	Sent bool      `json:"sent,omitempty"`
	// Failed is a look that ended in an error (TorBox not answering, say):
	// it doesn't count for a month, only for a day.
	Failed bool `json:"failed,omitempty"`
	// Picks is what was sent, to see that it arrived (missed): a release
	// that won't file leaves the title as it was, and says nothing.
	Picks []LookPick `json:"picks,omitempty"`
	// Misses is how many looks in a row sent something that didn't arrive.
	Misses int `json:"misses,omitempty"`
}

// LookPick is one release sent, and the grade the film or the episodes in
// IDs have once it's there.
type LookPick struct {
	Hash  string `json:"hash"`
	Grade int    `json:"grade"`
	IDs   []int  `json:"ids"`
}

// missed is the release sent for a film or an episode that didn't arrive,
// by the grade its file has now; false when it did, or still can. Looks
// kept before Picks were have no release to name.
func (l Look) missed(id, grade int, now time.Time) (string, bool) {
	if !l.Sent || now.Sub(l.At) < arriveIn {
		return "", false
	}
	for _, p := range l.Picks {
		if slices.Contains(p.IDs, id) {
			return p.Hash, grade < p.Grade
		}
	}
	return "", len(l.Picks) == 0
}

// again is how long until a title that isn't the best is looked at again;
// fresh is one just out.
func (l Look) again(fresh bool) time.Duration {
	if l.Misses > 0 {
		return afterAMiss
	}
	if fresh {
		return freshEvery
	}
	return betterEvery
}

// libraryFile is a film's or an episode's file, in its app's words.
type libraryFile struct {
	ID      int               `json:"id"`
	Path    string            `json:"path"`
	Season  int               `json:"seasonNumber"`
	Size    int64             `json:"size"`
	Quality bestlinks.Quality `json:"quality"`
}

func isLink(p string) bool { return strings.HasSuffix(strings.ToLower(p), ".strm") }

// betterOne looks at the first title of the library that is due.
func (w *Wirer) betterOne(ctx context.Context, b *Best, r *BestReport, ready func(context.Context, []string) (map[string]bool, error), top int, now time.Time) error {
	if len(b.Sent) >= betterAnHour {
		return nil
	}
	t, err := w.due(ctx, b, top, now)
	if err != nil || t == nil {
		return err
	}
	client, err := w.linkClient(ctx, t.app)
	if err != nil || client == 0 || !t.lost && w.limited(ctx, t.app) {
		return err // what a resting site still takes is for requests
	}
	r.Bettered++
	look := Look{At: now}
	if t.missed {
		look.Misses = b.Looked[t.key].Misses + 1
	}
	sent, _, err := w.sendBest(ctx, *t, b, client, ready, top, now)
	look.Sent, look.Failed = len(sent) > 0, err != nil
	for _, h := range sent {
		var q bestlinks.Quality
		_ = json.Unmarshal(b.Swaps[h].Quality, &q)
		look.Picks = append(look.Picks, LookPick{h, q.Grade(top), b.Swaps[h].IDs})
	}
	b.Looked[t.key] = look
	for _, h := range sent {
		r.Sent = append(r.Sent, SentLink{t.app, t.id, h})
	}
	return err
}

// due is the first film or season to look at; nil with none. One whose
// link is gone, which nobody can play, comes first, then what the owner
// asked to free, then what is just out.
func (w *Wirer) due(ctx context.Context, b *Best, top int, now time.Time) (*wanted, error) {
	if len(w.Gone) > 0 {
		if t, err := w.dueOf(ctx, b, top, now, lost); err != nil || t != nil {
			return t, err
		}
	}
	if t, err := w.dueSpace(ctx, b, top, now); err != nil || t != nil {
		return t, err
	}
	if t, err := w.dueOf(ctx, b, top, now, fresh); err != nil || t != nil {
		return t, err
	}
	return w.dueOf(ctx, b, top, now, rest)
}

// Which titles dueOf looks among: those with a link gone, those just out, or
// the others.
type among int

const (
	rest among = iota
	fresh
	lost
)

// isFresh is whether something that came out then is just out.
func isFresh(out, now time.Time) bool { return !out.After(now) && now.Sub(out) < freshFor }

// dueOf is due among some of the titles.
func (w *Wirer) dueOf(ctx context.Context, b *Best, top int, now time.Time, of among) (*wanted, error) {
	highest := 80
	if top >= 2160 {
		highest = 90
	}
	gone := map[string]bool{}
	for _, p := range w.Gone {
		gone[p] = true
	}
	// grade is what the file is worth now, whether its title is due, and
	// whether that's because what was sent for it never arrived.
	grade := func(key string, id int, f libraryFile) (g int, due, missed bool) {
		last, seen := b.Looked[key]
		if last.Failed && now.Sub(last.At) < dayApart {
			return 0, false, false
		}
		if gone[f.Path] && (last.At.Before(w.GoneAt) || !last.Sent && now.Sub(last.At) >= dayApart) {
			return 0, true, false
		}
		if g = f.Quality.Grade(top); g >= highest {
			return g, false, false
		}
		if h, ok := last.missed(id, g, now); ok && (last.Misses < missesMax || now.Sub(last.At) >= afterAMiss) {
			if h != "" && w.came(h) {
				b.Bad[h] = now // another release is taken instead
			}
			return g, true, true
		}
		return g, !seen || last.Failed || now.Sub(last.At) >= last.again(of == fresh), false
	}
	if w.has("radarr") {
		key, err := w.ready(ctx, "radarr")
		if err != nil {
			return nil, err
		}
		var movies []struct {
			ID       int         `json:"id"`
			Title    string      `json:"title"`
			File     libraryFile `json:"movieFile"`
			Digital  time.Time   `json:"digitalRelease"`
			Physical time.Time   `json:"physicalRelease"`
		}
		if err := w.call(ctx, "radarr", key, http.MethodGet, "movie", nil, &movies); err != nil {
			return nil, err
		}
		for _, m := range movies {
			k := "film-" + strconv.Itoa(m.ID)
			if !isLink(m.File.Path) || of == lost && !gone[m.File.Path] ||
				of != lost && (of == fresh) != (isFresh(m.Digital, now) || isFresh(m.Physical, now)) {
				continue
			}
			if g, due, missed := grade(k, m.ID, m.File); due {
				return &wanted{app: "radarr", key: k, name: m.Title, better: true, lost: of == lost, missed: missed, id: m.ID, ids: map[int]int{m.ID: g}}, nil
			}
		}
	}
	if !w.has("sonarr") {
		return nil, nil
	}
	key, err := w.ready(ctx, "sonarr")
	if err != nil {
		return nil, err
	}
	var shows []struct {
		ID    int       `json:"id"`
		Title string    `json:"title"`
		Path  string    `json:"path"`
		Aired time.Time `json:"previousAiring"`
	}
	if err := w.call(ctx, "sonarr", key, http.MethodGet, "series", nil, &shows); err != nil {
		return nil, err
	}
	read := 0
	for _, s := range shows {
		k := "show-" + strconv.Itoa(s.ID)
		every := dayApart
		switch of {
		case fresh:
			if !isFresh(s.Aired, now) {
				continue
			}
			k, every = "new-"+k, freshEvery
		case lost:
			if !slices.ContainsFunc(w.Gone, func(p string) bool { return strings.HasPrefix(p, strings.TrimRight(s.Path, "/")+"/") }) {
				continue
			}
			k = "lost-" + k // read once a check, and again the next day
		}
		last := b.Looked[k].At
		if now.Sub(last) < every && (of != lost || !last.Before(w.GoneAt)) {
			continue
		}
		if read++; read > showsAtOnce {
			return nil, nil // the next round goes on
		}
		files, episodes, err := w.season(ctx, key, s.ID)
		if err != nil {
			return nil, err
		}
		seasons := map[int]*wanted{}
		for _, e := range episodes {
			f, ok := files[e.FileID]
			if !ok || !isLink(f.Path) || of == lost && !gone[f.Path] || of != lost && (of == fresh) != isFresh(e.Aired, now) {
				continue
			}
			sk := fmt.Sprintf("season-%d-%d", s.ID, e.Season)
			if of == fresh {
				sk = "new-" + sk // the season's other episodes keep their own time
			}
			if g, due, missed := grade(sk, e.ID, f); due {
				if seasons[e.Season] == nil {
					seasons[e.Season] = &wanted{app: "sonarr", key: sk, name: s.Title, better: true, lost: of == lost, id: s.ID, season: e.Season, ids: map[int]int{}}
				}
				seasons[e.Season].ids[e.ID] = g
				seasons[e.Season].missed = seasons[e.Season].missed || missed
			}
		}
		first := -1
		for n := range seasons {
			if first < 0 || n < first {
				first = n
			}
		}
		if first >= 0 {
			return seasons[first], nil
		}
		b.Looked[k] = Look{At: now} // nothing (more) due in this show today
	}
	return nil, nil
}

type episode struct {
	ID      int       `json:"id"`
	FileID  int       `json:"episodeFileId"`
	Season  int       `json:"seasonNumber"`
	Number  int       `json:"episodeNumber"`
	Title   string    `json:"title"`
	Runtime int       `json:"runtime"`
	Aired   time.Time `json:"airDateUtc"`
}

// season is a show's files by their number, and its episodes.
func (w *Wirer) season(ctx context.Context, key string, show int) (map[int]libraryFile, []episode, error) {
	var list []libraryFile
	if err := w.call(ctx, "sonarr", key, http.MethodGet, fmt.Sprintf("episodefile?seriesId=%d", show), nil, &list); err != nil {
		return nil, nil, err
	}
	files := map[int]libraryFile{}
	for _, f := range list {
		files[f.ID] = f
	}
	var episodes []episode
	err := w.call(ctx, "sonarr", key, http.MethodGet, fmt.Sprintf("episode?seriesId=%d", show), nil, &episodes)
	return files, episodes, err
}

// numbered finds one episode's number in a file's name.
var numbered = regexp.MustCompile(`(?i)\bS(\d{1,2})[ ._]?E(\d{1,3})(?:[^\dE-]|$)`)

// fileSeason has Sonarr file the episodes a release was sent for, each only
// if its link plays and is as long as the episode, and none over a file on
// the drive but one the owner had freed, which the recycle bin then keeps.
func (w *Wirer) fileSeason(ctx context.Context, key, download, folder string, s Swap) (filing, error) {
	if done, err := w.filedFrom(ctx, "sonarr", key, s.ID, folder, s.At.Add(-time.Minute)); err != nil || done {
		return filed, err
	}
	at, err := w.Links(ctx, folder)
	if err != nil || len(at) == 0 {
		return nothing, err
	}
	files, episodes, err := w.season(ctx, key, s.ID)
	if err != nil {
		return nothing, err
	}
	var show struct {
		Runtime int `json:"runtime"`
	}
	if err := w.call(ctx, "sonarr", key, http.MethodGet, "series/"+strconv.Itoa(s.ID), nil, &show); err != nil {
		return nothing, err
	}
	var drive DiskLook
	if s.Drive {
		if bin, err := w.recycleBin(ctx, key, false); err != nil || bin.Path == "" || w.Disk == nil {
			return nothing, err
		}
		if drive, err = w.Disk(ctx, ""); err != nil {
			return nothing, err
		}
	}
	want, byNumber := map[int]episode{}, map[[2]int]int{} // a pack is for more than one season
	for _, e := range episodes {
		byNumber[[2]int{e.Season, e.Number}] = e.ID
		if f, ok := files[e.FileID]; slices.Contains(s.IDs, e.ID) && (!ok || isLink(f.Path) || s.mayReplace(f, 2160, drive)) {
			want[e.ID] = e
		}
	}
	var items []resource
	q := url.Values{"folder": {folder}, "filterExistingFiles": {"false"}}
	if err := w.call(ctx, "sonarr", key, http.MethodGet, "manualimport?"+q.Encode(), nil, &items); err != nil {
		return nothing, err
	}
	type found struct {
		item resource
		ids  []int
		as   string // the name to file it under, when its own has the wrong number
	}
	type candidate struct {
		found
		minutes int
	}
	var maybe []candidate
	var look []string
	for _, it := range items {
		p, _ := it["path"].(string)
		if at[p] == "" || len(maybe) >= seasonLinks {
			continue
		}
		ids, as := episodesOf(it, s, byNumber), ""
		if len(ids) < 2 && ofThisShow(it, s) {
			if e := byTitle(p, episodes); e != nil {
				if ids, as = []int{e.ID}, renumbered(p, e); as != "" && w.CopyLink == nil {
					continue
				}
			}
		}
		minutes, ok := 0, len(ids) > 0
		for _, id := range ids {
			e, wants := want[id]
			ok = ok && wants
			if e.Runtime == 0 {
				e.Runtime = show.Runtime
			}
			minutes += e.Runtime
		}
		if ok {
			maybe, look = append(maybe, candidate{found{it, ids, as}, minutes}), append(look, at[p])
		}
	}
	seen := w.probe(ctx, look)
	if ctx.Err() != nil {
		return nothing, ctx.Err()
	}
	var good []found
	taken := map[int]bool{}
	for i, c := range maybe {
		v, plays := seen[look[i]]
		if !plays || slices.ContainsFunc(c.ids, func(id int) bool { return taken[id] }) ||
			judge(v, c.minutes) == notFilm || s.Drive && v.Minutes < 1 { // for a file on the drive its length must be read
			continue
		}
		for _, id := range c.ids {
			taken[id] = true
		}
		good = append(good, c.found)
	}
	// A file of two episodes goes only when both have another.
	for n := -1; n != len(good); {
		n = len(good)
		covered, whole := map[int]bool{}, map[int]bool{0: true}
		for _, g := range good {
			for _, id := range g.ids {
				covered[id] = true
			}
		}
		for _, e := range episodes {
			if _, seen := whole[e.FileID]; !seen {
				whole[e.FileID] = true
			}
			if e.FileID != 0 && !covered[e.ID] {
				whole[e.FileID] = false
			}
		}
		good = slices.DeleteFunc(good, func(g found) bool {
			return slices.ContainsFunc(g.ids, func(id int) bool { return !whole[want[id].FileID] })
		})
	}
	if len(good) == 0 {
		return nothing, nil
	}
	send := map[string][]any{} // by how they're filed: a copy of ours is moved
	for _, g := range good {
		mode, from := "copy", g.item["path"]
		if g.as != "" {
			if err := w.CopyLink(ctx, g.item["path"].(string), g.as); err != nil {
				return nothing, err
			}
			mode, from = "move", g.as
		}
		file := map[string]any{
			"path": from, "folderName": path.Base(folder), "seriesId": s.ID, "episodeIds": g.ids, "downloadId": download,
			"quality": g.item["quality"], "languages": g.item["languages"], "releaseGroup": g.item["releaseGroup"],
			"indexerFlags": g.item["indexerFlags"], "releaseType": g.item["releaseType"],
		}
		if q := w.sentQuality(download, g.item["quality"]); q != nil {
			file["quality"] = q
		}
		dropNil(file)
		send[mode] = append(send[mode], file)
	}
	for _, mode := range []string{"copy", "move"} {
		if len(send[mode]) == 0 {
			continue
		}
		if err := w.call(ctx, "sonarr", key, http.MethodPost, "command", map[string]any{"name": "ManualImport", "importMode": mode, "files": send[mode]}, nil); err != nil {
			return nothing, err
		}
	}
	return asked, nil
}

// ofThisShow is whether Sonarr takes a link for this show, or can't tell:
// of two shows with one name it may take the other, and then only an
// episode's title says which it is (byTitle).
func ofThisShow(it resource, s Swap) bool {
	show, ok := it["series"].(map[string]any)
	name, _ := show["title"].(string)
	return !ok || show["id"] == float64(s.ID) || bestlinks.SameName(name, s.Name)
}

// untitled is a title that says nothing: Episode 5.
var untitled = regexp.MustCompile(`^(episode|part|chapter)\d`)

// byTitle is the episode whose title a link's name gives after its number;
// nil with none. Some releases count a season another way than Sonarr, and
// only the title settles which episode it is (Robot Chicken's season 11).
func byTitle(p string, episodes []episode) *episode {
	name := path.Base(p)
	at := numbered.FindStringSubmatchIndex(name)
	if at == nil {
		return nil
	}
	season, _ := strconv.Atoi(name[at[2]:at[3]])
	rest := plainTitle(name[at[5]:])
	var best *episode
	longest, same := 0, false
	for i, e := range episodes {
		t := plainTitle(e.Title)
		if e.Season != season || len(t) < 8 || untitled.MatchString(t) || !strings.HasPrefix(rest, t) {
			continue
		}
		switch {
		case len(t) > longest:
			best, longest, same = &episodes[i], len(t), false
		case len(t) == longest:
			same = true
		}
	}
	if same {
		return nil
	}
	return best
}

// renumbered is a link's path with this episode's number in its name; ""
// when it has it already.
func renumbered(p string, e *episode) string {
	dir, name := path.Split(p)
	at := numbered.FindStringSubmatchIndex(name)
	if at == nil {
		return ""
	}
	if n, _ := strconv.Atoi(name[at[4]:at[5]]); n == e.Number {
		return ""
	}
	return dir + name[:at[4]] + fmt.Sprintf("%02d", e.Number) + name[at[5]:]
}

var accents = strings.NewReplacer("&", "and", "á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ñ", "n", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u")

// plainTitle is a title's letters and digits alone, as release names have them.
func plainTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, accents.Replace(strings.ToLower(s)))
}

// episodesOf is which of the show's episodes Sonarr takes a link for; when
// it can't tell, the number in the link's name.
func episodesOf(it resource, s Swap, byNumber map[[2]int]int) []int {
	if show, ok := it["series"].(map[string]any); ok && show["id"] != float64(s.ID) {
		return nil
	}
	var ids []int
	list, _ := it["episodes"].([]any)
	for _, x := range list {
		if e, ok := x.(map[string]any); ok {
			if id, ok := e["id"].(float64); ok {
				ids = append(ids, int(id))
			}
		}
	}
	if len(ids) > 0 {
		return ids
	}
	p, _ := it["path"].(string)
	m := numbered.FindStringSubmatch(path.Base(p))
	if m == nil {
		return nil
	}
	season, _ := strconv.Atoi(m[1])
	number, _ := strconv.Atoi(m[2])
	if id := byNumber[[2]int{season, number}]; id != 0 {
		return []int{id}
	}
	return nil
}

// sentQuality is the quality the search gave a release of ours, when it is
// better than what the app reads from the link's own name; else nil.
func (w *Wirer) sentQuality(download string, read any) json.RawMessage {
	s, ok := w.Swaps[strings.ToLower(download)]
	if !ok || len(s.Quality) == 0 {
		return nil
	}
	var said, name bestlinks.Quality
	data, _ := json.Marshal(read)
	if json.Unmarshal(s.Quality, &said) != nil {
		return nil
	}
	_ = json.Unmarshal(data, &name)
	if said.Grade(2160) <= name.Grade(2160) {
		return nil
	}
	return s.Quality
}

func dropNil(file map[string]any) {
	for k, v := range file {
		if v == nil {
			delete(file, k)
		}
	}
}
