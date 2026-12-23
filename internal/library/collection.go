// What each library holds, item by item (albums, films, shows, books, audiobooks, comics' series,
// games), for Library's collection pages: read from the folders, never written. Each library's
// list is kept in memory (names, folders, dates: no images) and read again when its folder
// changes; covers are small JPEG copies in a cache folder on disk, made once and served as files.

package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// TidyItem is one thing a library holds: an album, a film, a show, a book, an audiobook, a comics
// series, or a game. ID is its path inside the library (slash-separated), which every other call
// takes back; Title and Sub are its words ("OK Computer", "Radiohead · 1997").
type TidyItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	// Added is when it came (Unix seconds): newest first. A film's, album's or book's folder was made then; a show's or a
	// comics series' last changed.
	Added int64 `json:"added"`
	// Cover: it keeps a cover file Library can show.
	Cover bool `json:"cover,omitempty"`
	// Music's table: the album's artist and year, its tracks, how many have lyrics beside them
	// (.lrc), and its size in bytes.
	Artist string `json:"artist,omitempty"`
	Year   string `json:"year,omitempty"`
	Tracks int    `json:"tracks,omitempty"`
	Lyrics int    `json:"lyrics,omitempty"`
	Size   int64  `json:"size,omitempty"`
	// Films and shows: a show's seasons and episodes (its video files; links and .strm streams are
	// never counted), and whether the film or TV engine's own record has any of its videos to shrink
	// ("could") or with Tdarr now ("shrinking"). Read only, from ~/.homelab-media/{kind}.json.
	Seasons int `json:"seasons,omitempty"`
	// Books: the formats its Calibre folder keeps ("EPUB, PDF").
	Formats string `json:"formats,omitempty"`
	// Comics: a series' issues (its comic files: .cbz, .cbr, .pdf…; its cover and ComicInfo aren't issues).
	Issues   int    `json:"issues,omitempty"`
	Episodes int    `json:"episodes,omitempty"`
	Shrink   string `json:"shrink,omitempty"`
	// Quality is a film's picture ("4K", "1080p", "720p", "SD"), a show's the one most of its episodes have; Unreadable
	// is that the last scan couldn't open one of its videos. From the engine's record, as Shrink is.
	Quality    string `json:"quality,omitempty"`
	Unreadable bool   `json:"unreadable,omitempty"`
	// LyricsKnown: the lyrics check has read its songs (or each has a .lrc beside it), so Lyrics is a count, not
	// a guess; before, the table says nothing.
	LyricsKnown bool `json:"lyricsKnown,omitempty"`
	// videos are its video files' paths, as the engine's record keys them; tracks an album's songs, each with
	// whether a .lrc sits beside it.
	videos []string
	tracks map[string]bool
}

// TidyItems is a page of a library's items, newest first, and how many match in all.
type TidyItems struct {
	Kind  string     `json:"kind"`
	Total int        `json:"total"`
	Items []TidyItem `json:"items"`
	// Genres is the library's genres, the biggest first, each with how many it holds ("" is no genre,
	// last), once the genre count has read each film, show or book: what only's "genre:" takes.
	Genres []TidyGenre `json:"genres,omitempty"`
	// Filters is what else the library can be narrowed to, each with how many it holds, none with nothing: what only takes.
	Filters []TidyFilter `json:"filters,omitempty"`
}

// TidyFilter is one way to narrow a library ("quality:4K", "nocover") and how many of its items it leaves.
type TidyFilter struct {
	Only  string `json:"only"`
	Count int    `json:"count"`
}

// TidyGenre is one genre and how many of a library's items it holds.
type TidyGenre struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// TidyItemFile is one file of an item: a track, a film's video, a book's format.
type TidyItemFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// TidyItemDetail is an item's page: its files (the first 500), their size, and what they are.
type TidyItemDetail struct {
	TidyItem
	Folder string         `json:"folder"`
	Files  []TidyItemFile `json:"files"`
	More   int            `json:"more,omitempty"` // files past the first 500
	Size   int64          `json:"size"`
	// Format is the kind of file most of them are ("FLAC", "MKV", "EPUB").
	Format string `json:"format,omitempty"`
	// Lyrics is how many tracks have lyrics, beside them (.lrc) or in them, as the table counts them; music only.
	Lyrics int `json:"lyrics,omitempty"`
	// Art is its cover, large enough for its page, as a data: URL; "" with none.
	Art string `json:"art,omitempty"`
	// Genre is its genre, once its library's were counted; Minutes how long a film lasts, from the last scan.
	Genre   string `json:"genre,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	// Missing is the episodes the last scan found missing from a show, a season each.
	Missing []TidyGap `json:"missing,omitempty"`
	// Guide is a show's seasons and episodes, read from its files' names: what its page lists in place of the files.
	Guide []TidySeason `json:"guide,omitempty"`
}

// TidyGap is a season's missing episodes: Season 0 is the specials, -1 a show numbered without seasons.
type TidyGap struct {
	Season   int   `json:"season"`
	Episodes []int `json:"episodes"`
}

var (
	audioExts = []string{".mp3", ".m4a", ".m4b", ".flac", ".ogg", ".opus", ".wav", ".aac", ".alac", ".aiff", ".wma"}
	videoExts = []string{".mkv", ".mp4", ".m4v", ".avi", ".mov", ".wmv", ".ts", ".webm"}
	yearRe    = regexp.MustCompile(`^(.*?)\s*[\(\[](\d{4})[\)\]]\s*$`)
	calibreID = regexp.MustCompile(`^(.*?)\s*\(\d+\)$`)
)

// collectionKeep is how long a library's list is trusted without looking again; a change to its
// top folder (something added or removed) reads it again at once.
const collectionKeep = 10 * time.Minute

type collected struct {
	at    time.Time
	mod   time.Time
	items []TidyItem
}

var collections = struct {
	sync.Mutex
	by map[string]collected
}{by: map[string]collected{}}

// collectionFolder is where a library's items are: its folder, for games RomM's roms/, for
// podcasts Audiobookshelf's podcasts folder.
func collectionFolder(root, kind string) (string, error) {
	env := core.Env(root)
	home, _ := os.UserHomeDir()
	switch {
	case kind == Games:
		return filepath.Join(mediaRoot(env, home), Games, "roms"), nil
	case kind == Podcasts:
		return filepath.Join(mediaRoot(env, home), Podcasts), nil
	case slices.Contains(media.Kinds, kind):
		return media.Library(env, home, kind), nil
	}
	return "", fmt.Errorf("there is no library called %q", kind)
}

// Items is a page of a library's items, those whose title or sub has query in it (any case),
// sorted by sortBy ("added", the default, newest first; "title", "artist", "year", "size"; a
// leading "-" turns it round); offset and limit page through them (limit at most 200). only
// narrows films and shows: "could" (some video could shrink), "shrinking" (with Tdarr now),
// "missing" (a show the last TV scan found episodes missing from); and films, shows and books by
// genre: "genre:Drama", or "genre:" for those with none. Any library: "nocover"; music, "nolyrics" (a song
// checked and without); films and shows, "quality:4K" and the like, "unreadable", and "unwatched" (by anybody, says Jellyfin); games, "platform:snes". Two at once with a "|"
// between: "genre:Drama|quality:4K". "" is all.
func Items(root, kind, query, sortBy, only string, offset, limit int) (TidyItems, error) {
	folder, err := collectionFolder(root, kind)
	if err != nil {
		return TidyItems{}, err
	}
	all, err := collection(folder, kind)
	if err != nil {
		return TidyItems{Kind: kind, Items: []TidyItem{}}, err
	}
	q := strings.Fields(foldWords(query))
	var states videoRecord
	var words, jelly map[string]string
	var missing, watched map[string]bool
	if kind == "movies" || kind == "tv" {
		jelly, watched = knownPosters(root), knownWatched(root)
	}
	if kind == "music" {
		home, _ := os.UserHomeDir()
		words = lyricWords(home)
	}
	if kind == "movies" || kind == "tv" {
		home, _ := os.UserHomeDir()
		states = videoStates(home, kind)
		if strings.Contains(only, "missing") {
			missing = missingShows(media.LoadRecord(root).Last[kind]["scan"].Result)
		}
	}
	var genres map[string]string
	if kind == "movies" || kind == "tv" || kind == "books" {
		home, _ := os.UserHomeDir()
		genres = itemGenres(home, kind)
	}
	// What an item is, of all there is to narrow by but its genre.
	is := func(it TidyItem, what string) bool {
		switch what {
		case "nocover":
			return !it.Cover
		case "nolyrics":
			return it.LyricsKnown && it.Lyrics < it.Tracks
		case "unreadable":
			return it.Unreadable
		case "unwatched":
			by, known := watched[strings.ToLower(strings.SplitN(it.ID, "/", 2)[0])]
			return known && !by
		case "missing":
			return missing[it.ID] || missing[it.Title]
		}
		if p, ok := strings.CutPrefix(what, "platform:"); ok {
			return p != "" && kind == Games && strings.HasPrefix(it.ID, p+"/")
		}
		if q, ok := strings.CutPrefix(what, "quality:"); ok {
			return q != "" && it.Quality == q
		}
		return what != "" && it.Shrink == what
	}
	keeps := func(it TidyItem) bool {
		for _, what := range strings.Split(only, "|") {
			if genre, ok := strings.CutPrefix(what, "genre:"); ok {
				if genres == nil || genres[it.ID] != genre {
					return false
				}
			} else if what != "" && !is(it, what) {
				return false
			}
		}
		return true
	}
	ways := narrows
	if kind == Games {
		ways = platformsOf(all)
	}
	counts := map[string]int{}
	var match []TidyItem
	for _, it := range all {
		if states.Files != nil {
			it.Shrink = shrinkOf(it.videos, states)
			it.Quality, it.Unreadable = pictureOf(it.videos, states)
		}
		if !it.Cover && jelly[strings.ToLower(strings.SplitN(it.ID, "/", 2)[0])] != "" {
			it.Cover = true
		}
		if kind == "music" && len(it.tracks) > 0 {
			it.Lyrics, it.LyricsKnown = lyricsOf(it.tracks, words)
		}
		for _, what := range ways {
			if is(it, what) {
				counts[what]++
			}
		}
		if !keeps(it) {
			continue
		}
		if holdsWords(foldWords(it.Title+" "+it.Sub), q) {
			match = append(match, it)
		}
	}
	sortItems(match, sortBy)
	limit = max(1, min(limit, 200))
	offset = max(0, offset)
	out := TidyItems{Kind: kind, Total: len(match), Items: []TidyItem{}, Genres: genreList(all, genres)}
	for _, what := range ways {
		// Every one of them, it narrows nothing (no covers in a library whose folders keep none).
		if counts[what] > 0 && counts[what] < len(all) {
			out.Filters = append(out.Filters, TidyFilter{Only: what, Count: counts[what]})
		}
	}
	if offset < len(match) {
		out.Items = match[offset:min(len(match), offset+limit)]
	}
	return out, nil
}

// sortItems puts a page's matches in the order asked; the same order every time (ties by ID).
// plainLetters writes letters as they're typed on a plain keyboard, so beyonce finds Beyoncé, and leaves out
// apostrophes, so dont finds Don't.
var plainLetters = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a", "ă", "a", "ą", "a", "æ", "ae",
	"ç", "c", "ć", "c", "č", "c", "ď", "d", "đ", "d", "ð", "d",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e", "ė", "e", "ę", "e", "ě", "e", "ğ", "g",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i", "ı", "i", "ł", "l", "ñ", "n", "ń", "n", "ň", "n",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ø", "o", "ō", "o", "ő", "o", "œ", "oe",
	"ř", "r", "ś", "s", "š", "s", "ş", "s", "ß", "ss", "ť", "t", "þ", "th",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u", "ů", "u", "ű", "u", "ý", "y", "ÿ", "y",
	"ź", "z", "ż", "z", "ž", "z", "'", "", "’", "", "‘", "",
	// The accent as a letter of its own after its base, as macOS writes file names.
	"\u0300", "", "\u0301", "", "\u0302", "", "\u0303", "", "\u0308", "", "\u030a", "", "\u030c", "", "\u0327", "",
)

func foldWords(s string) string { return plainLetters.Replace(strings.ToLower(s)) }

// holdsWords is whether text holds every word, in any order; with none, everything does.
func holdsWords(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func sortItems(items []TidyItem, by string) {
	desc := strings.HasPrefix(by, "-")
	by = strings.TrimPrefix(by, "-")
	less := func(a, b TidyItem) int {
		switch by {
		case "title":
			return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		case "artist":
			return strings.Compare(strings.ToLower(a.Artist+a.Sub), strings.ToLower(b.Artist+b.Sub))
		case "year":
			return strings.Compare(a.Year, b.Year)
		case "size":
			return cmpInt(a.Size, b.Size)
		default: // added: newest first unless turned round
			return -cmpInt(a.Added, b.Added)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		c := less(items[i], items[j])
		if desc {
			c = -c
		}
		if c == 0 {
			return items[i].ID < items[j].ID
		}
		return c < 0
	})
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// collection is a library's whole list, from memory while its folder hasn't changed.
func collection(folder, kind string) ([]TidyItem, error) {
	fi, err := os.Stat(folder)
	if err != nil {
		return nil, err
	}
	key := kind + "\x00" + folder
	collections.Lock()
	c, ok := collections.by[key]
	collections.Unlock()
	if ok && fi.ModTime().Equal(c.mod) && time.Since(c.at) < collectionKeep {
		return c.items, nil
	}
	items := readCollection(folder, kind)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Added != items[j].Added {
			return items[i].Added > items[j].Added
		}
		return items[i].ID < items[j].ID
	})
	collections.Lock()
	collections.by[key] = collected{at: time.Now(), mod: fi.ModTime(), items: items}
	collections.Unlock()
	return items, nil
}

// dirs lists a folder's visible subfolders and files.
func dirs(dir string) (sub, files []os.DirEntry) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "@") {
			continue
		}
		if e.IsDir() {
			sub = append(sub, e)
		} else if e.Type().IsRegular() {
			files = append(files, e)
		}
	}
	return sub, files
}

// madeOf is when a folder came here (addedAt).
func madeOf(e os.DirEntry) int64 {
	if fi, err := e.Info(); err == nil {
		return addedAt(fi)
	}
	return 0
}

func modOf(e os.DirEntry) int64 {
	if fi, err := e.Info(); err == nil {
		return fi.ModTime().Unix()
	}
	return 0
}

func hasExt(files []os.DirEntry, exts []string) bool {
	for _, f := range files {
		if slices.Contains(exts, strings.ToLower(filepath.Ext(f.Name()))) {
			return true
		}
	}
	return false
}

// videoFiles is a film's or show's video files (a show's seasons a level down), never a link or a .strm stream (dirs
// keeps regular files only), nor a sample; their size; and how many links to a video it holds (Decypharr's).
func videoFiles(dir string, depth int) (paths []string, size int64, links int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, 0
	}
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "@") {
			continue
		}
		x := strings.ToLower(filepath.Ext(n))
		video := slices.Contains(videoExts, x) && !strings.Contains(strings.ToLower(n), "sample")
		switch {
		case e.Type()&os.ModeSymlink != 0:
			if video {
				links++
			}
		case e.IsDir() && depth > 1:
			p, sz, l := videoFiles(filepath.Join(dir, n), depth-1)
			paths, size, links = append(paths, p...), size+sz, links+l
		case e.Type().IsRegular() && video:
			paths = append(paths, filepath.Join(dir, n))
			if info, err := e.Info(); err == nil {
				size += info.Size()
			}
		}
	}
	return paths, size, links
}

// narrows is what a library's menu narrows it to beside its genres, in its order. What could shrink, what's shrinking
// and the missing episodes aren't in it (the owner, Dec 20): To do, the line over it and their own fold say those.
var narrows = []string{"quality:4K", "quality:1080p", "quality:720p", "quality:SD", "nolyrics", "nocover", "unwatched", "unreadable"}

// platformsOf is each platform there are games for, as Items narrows by it, by folder.
func platformsOf(games []TidyItem) []string {
	var out []string
	for _, g := range games {
		if p, _, ok := strings.Cut(g.ID, "/"); ok && !slices.Contains(out, "platform:"+p) {
			out = append(out, "platform:"+p)
		}
	}
	slices.Sort(out)
	return out
}

// videoRecord is the film or TV engine's record: its word on each video it has read (lean, bloated, queued,
// failed) and its picture's height, by path; and the videos its last read couldn't open.
type videoRecord struct {
	Files      map[string]videoFacts `json:"files"`
	Unreadable []string              `json:"unreadable"`
	shut       map[string]bool
}

type videoFacts struct {
	Status   string
	Height   int
	Duration float64 // seconds
}

// videoStates is the engine's own record, read only.
func videoStates(home, kind string) videoRecord {
	var out videoRecord
	data, err := os.ReadFile(filepath.Join(home, ".homelab-media", kind+".json"))
	if err != nil {
		return out
	}
	if json.Unmarshal(data, &out) != nil {
		return videoRecord{}
	}
	out.shut = map[string]bool{}
	for _, p := range out.Unreadable {
		out.shut[p] = true
	}
	return out
}

// pictureName is a picture's size as people say it, from its height: a wide film's is cut above and below, so
// a 1080p one can be 800 lines and a 4K one 1600.
func pictureName(height int) string {
	switch {
	case height <= 0:
		return ""
	case height > 1200:
		return "4K"
	case height > 720:
		return "1080p"
	case height > 480 && height != 576: // 576 is a European DVD's
		return "720p"
	}
	return "SD"
}

// pictureOf is the picture most of an item's videos have (the larger, on a tie), and whether any couldn't be opened.
func pictureOf(videos []string, rec videoRecord) (quality string, unreadable bool) {
	n := map[string]int{}
	for _, v := range videos {
		n[pictureName(rec.Files[v].Height)]++
		unreadable = unreadable || rec.shut[v]
	}
	for _, q := range []string{"4K", "1080p", "720p", "SD"} {
		if n[q] > n[quality] || quality == "" && n[q] > 0 {
			quality = q
		}
	}
	return quality, unreadable
}

// itemGenres is each film's, show's or book's genre as the last genre count read it ("" for none), by its path in the
// library: the engine's own record (~/.homelab-media/genres-{kind}.json), read only; nil before a count kept one.
func itemGenres(home, kind string) map[string]string {
	data, err := os.ReadFile(filepath.Join(home, ".homelab-media", "genres-"+kind+".json")) // #nosec G304 -- the genre count's own record in ~/.homelab-media
	if err != nil {
		return nil
	}
	var out map[string]string
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// genreList is the genres of what the library holds now, the biggest first and none last; one added
// since the count has none.
func genreList(items []TidyItem, genres map[string]string) []TidyGenre {
	if genres == nil {
		return nil
	}
	n := map[string]int{}
	for _, it := range items {
		n[genres[it.ID]]++
	}
	out := make([]TidyGenre, 0, len(n))
	for name, c := range n {
		out = append(out, TidyGenre{Name: name, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Name == "") != (b.Name == "") {
			return b.Name == ""
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Name < b.Name
	})
	return out
}

// shrinkOf is a film's or show's state from its videos': shrinking if any is with Tdarr, could if
// any could shrink, else nothing to say.
func shrinkOf(videos []string, rec videoRecord) string {
	could := false
	for _, v := range videos {
		switch rec.Files[v].Status {
		case "queued":
			return "shrinking"
		case "bloated":
			could = true
		}
	}
	if could {
		return "could"
	}
	return ""
}

// missingShows is the shows the last TV scan found episodes missing from (its missing_list).
func missingShows(result map[string]any) map[string]bool {
	out := map[string]bool{}
	list, _ := result["missing_list"].([]any)
	for _, g := range list {
		if m, ok := g.(map[string]any); ok {
			if show, ok := m["show"].(string); ok {
				out[show] = true
			}
		}
	}
	return out
}

// missingFrom is what the last TV scan found missing from one show, by its folder's name or its title.
func missingFrom(result map[string]any, id, title string) (out []TidyGap) {
	list, _ := result["missing_list"].([]any)
	for _, g := range list {
		m, _ := g.(map[string]any)
		show, _ := m["show"].(string)
		if show == "" || show != id && show != title {
			continue
		}
		gap := TidyGap{Season: -1}
		if n, ok := m["season"].(float64); ok {
			gap.Season = int(n)
		}
		eps, _ := m["episodes"].([]any)
		for _, e := range eps {
			if n, ok := e.(float64); ok {
				gap.Episodes = append(gap.Episodes, int(n))
			}
		}
		if len(gap.Episodes) > 0 {
			out = append(out, gap)
		}
	}
	return out
}

// trackFigures counts an album's tracks, and its size; and each track's path, with whether a .lrc sits beside it.
func trackFigures(dir string, files []os.DirEntry) (tracks int, paths map[string]bool, size int64) {
	lrc := map[string]bool{}
	for _, f := range files {
		if strings.EqualFold(filepath.Ext(f.Name()), ".lrc") {
			lrc[strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))] = true
		}
	}
	paths = map[string]bool{}
	for _, f := range files {
		if info, err := f.Info(); err == nil {
			size += info.Size()
		}
		if slices.Contains(audioExts, strings.ToLower(filepath.Ext(f.Name()))) {
			tracks++
			paths[filepath.Join(dir, f.Name())] = lrc[strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))]
		}
	}
	return tracks, paths, size
}

// bookExts are the book formats Calibre keeps in a book's folder (its cover, opf and the like aren't books).
var bookExts = []string{".epub", ".pdf", ".mobi", ".azw3", ".azw", ".kepub", ".kfx", ".fb2", ".djvu", ".cbz", ".cbr", ".txt", ".rtf", ".docx", ".lit"}

// bookFiles is a book's formats, in a set order, and the size of its books (not its cover).
func bookFiles(dir string) (string, int64) {
	_, files := dirs(dir)
	have := map[string]bool{}
	var size int64
	for _, f := range files {
		x := strings.ToLower(filepath.Ext(f.Name()))
		if !slices.Contains(bookExts, x) {
			continue
		}
		have[x] = true
		if info, err := f.Info(); err == nil {
			size += info.Size()
		}
	}
	var out []string
	for _, x := range bookExts {
		if have[x] {
			out = append(out, strings.ToUpper(strings.TrimPrefix(x, ".")))
		}
	}
	return strings.Join(out, ", "), size
}

// comicExts are a comic's own files (a series' cover, ComicInfo.xml and the like aren't issues).
var comicExts = []string{".cbz", ".cbr", ".cb7", ".cbt", ".pdf", ".epub"}

// comicFiles is how many issues a series folder keeps, and their size.
func comicFiles(dir string) (int, int64) {
	_, files := dirs(dir)
	var n int
	var size int64
	for _, f := range files {
		if !slices.Contains(comicExts, strings.ToLower(filepath.Ext(f.Name()))) {
			continue
		}
		n++
		if info, err := f.Info(); err == nil {
			size += info.Size()
		}
	}
	return n, size
}

// episodeFiles is a podcast's episodes (its audio files, depth folders deep; a link is never one),
// their size, and when the newest of them was written (Unix seconds).
func episodeFiles(dir string, depth int) (n int, size, newest int64) {
	sub, files := dirs(dir)
	for _, f := range files {
		if !slices.Contains(audioExts, strings.ToLower(filepath.Ext(f.Name()))) {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		n++
		size += info.Size()
		newest = max(newest, info.ModTime().Unix())
	}
	if depth > 1 {
		for _, d := range sub {
			sn, ss, sw := episodeFiles(filepath.Join(dir, d.Name()), depth-1)
			n, size, newest = n+sn, size+ss, max(newest, sw)
		}
	}
	return n, size, newest
}

// lyricWords is the lyrics check's word on each song it has read (synced, plain, instrumental, none), by
// path: its own record (~/.homelab-media/lyrics-songs.json), read only. Most lyrics are written into the
// songs, so a .lrc count alone says almost every album has none.
func lyricWords(home string) map[string]string {
	p := filepath.Join(home, ".homelab-media", "lyrics-songs.json")
	fi, err := os.Stat(p)
	if err != nil {
		return nil
	}
	// Read once, and again only when the check writes it anew: not on every page of the table.
	lyricsRead.Lock()
	defer lyricsRead.Unlock()
	if lyricsRead.path == p && lyricsRead.mod.Equal(fi.ModTime()) && lyricsRead.size == fi.Size() {
		return lyricsRead.words
	}
	data, err := os.ReadFile(p) // #nosec G304 -- the lyrics check's own record in ~/.homelab-media
	if err != nil {
		return nil
	}
	var out map[string]string
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	lyricsRead.path, lyricsRead.mod, lyricsRead.size, lyricsRead.words = p, fi.ModTime(), fi.Size(), out
	return out
}

var lyricsRead struct {
	sync.Mutex
	path  string
	mod   time.Time
	size  int64
	words map[string]string
}

// lyricsOf is how many of an album's songs have lyrics (a .lrc beside it, or the check's synced, plain or
// instrumental), and whether that's known: the check read one of them, or every one has a .lrc.
func lyricsOf(tracks map[string]bool, words map[string]string) (n int, known bool) {
	lrcAll := true
	for p, lrc := range tracks {
		w, read := words[p]
		known = known || read
		lrcAll = lrcAll && lrc
		if lrc || w == "synced" || w == "plain" || w == "instrumental" {
			n++
		}
	}
	return n, known || lrcAll
}

// titleYear splits "Heat (1995)" into "Heat" and "1995".
func titleYear(name string) (string, string) {
	if m := yearRe.FindStringSubmatch(name); m != nil && m[1] != "" {
		return m[1], m[2]
	}
	return name, ""
}

func join(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " · ")
}

// readCollection reads a library's items by how its folder is laid out.
func readCollection(folder, kind string) []TidyItem {
	items := []TidyItem{}
	// An album or audiobook may keep its cover inside its first track: offered, and looked for only when its row
	// shows (ItemCover); a row with none keeps its blank square.
	inside := kind == "music" || kind == "audiobooks"
	add := func(id, title, sub string, added int64, dir string) {
		items = append(items, TidyItem{ID: id, Title: title, Sub: sub, Added: added, Cover: dir != "" && (inside || hasCover(dir))})
	}
	top, loose := dirs(folder)
	switch kind {
	case "music", "audiobooks":
		// Artist/Album (Author/Book); a folder of tracks at the top is an item of its own.
		exts := audioExts
		for _, a := range top {
			adir := filepath.Join(folder, a.Name())
			subs, files := dirs(adir)
			if hasExt(files, exts) {
				t, y := titleYear(a.Name())
				add(a.Name(), t, y, madeOf(a), adir)
			}
			for _, b := range subs {
				bdir := filepath.Join(adir, b.Name())
				if _, tracks := dirs(bdir); hasExt(tracks, exts) || kind == "audiobooks" {
					t, y := titleYear(b.Name())
					add(a.Name()+"/"+b.Name(), t, join(a.Name(), y), madeOf(b), bdir)
					it := &items[len(items)-1]
					it.Artist, it.Year = a.Name(), y
					it.Tracks, it.tracks, it.Size = trackFigures(bdir, tracks)
				}
			}
		}
		for _, f := range loose {
			if slices.Contains(exts, strings.ToLower(filepath.Ext(f.Name()))) {
				add(f.Name(), strings.TrimSuffix(f.Name(), filepath.Ext(f.Name())), "", modOf(f), "")
			}
		}
	case "movies", "tv":
		for _, d := range top {
			dir := filepath.Join(folder, d.Name())
			t, y := titleYear(d.Name())
			sub := y
			seasons, _ := dirs(dir)
			if kind == "tv" && len(seasons) > 0 {
				sub = join(y, plural(len(seasons), "season"))
			}
			at := modOf(d) // a show's changes with each new season
			if kind == "movies" {
				at = madeOf(d)
			}
			add(d.Name(), t, sub, at, dir)
			it := &items[len(items)-1]
			it.Year = y
			var links int
			it.videos, it.Size, links = videoFiles(dir, 3)
			if kind == "tv" {
				// Every episode, a Decypharr link included (it's in the library), as the engine counts them;
				// the size and the shrinking are the real files' alone.
				it.Seasons, it.Episodes = len(seasons), len(it.videos)+links
			}
		}
		for _, f := range loose {
			if slices.Contains(videoExts, strings.ToLower(filepath.Ext(f.Name()))) {
				t, y := titleYear(strings.TrimSuffix(f.Name(), filepath.Ext(f.Name())))
				add(f.Name(), t, y, modOf(f), "")
				it := &items[len(items)-1]
				it.Year = y
				if info, err := f.Info(); err == nil {
					it.Size = info.Size()
				}
				it.videos = []string{filepath.Join(folder, f.Name())}
			}
		}
	case "books":
		// Calibre's own layout: Author/Title (id)/.
		for _, a := range top {
			adir := filepath.Join(folder, a.Name())
			books, _ := dirs(adir)
			for _, b := range books {
				t := b.Name()
				if m := calibreID.FindStringSubmatch(t); m != nil {
					t = m[1]
				}
				bdir := filepath.Join(adir, b.Name())
				add(a.Name()+"/"+b.Name(), t, a.Name(), madeOf(b), bdir)
				it := &items[len(items)-1]
				it.Artist = a.Name()
				it.Formats, it.Size = bookFiles(bdir)
			}
		}
	case "comics":
		for _, d := range top {
			dir := filepath.Join(folder, d.Name())
			issues, size := comicFiles(dir)
			add(d.Name(), d.Name(), plural(issues, "issue"), modOf(d), dir)
			it := &items[len(items)-1]
			it.Issues, it.Size = issues, size
		}
	case Podcasts:
		// A folder each podcast, its episodes in it (or a level down): how many, their size, and when the newest came.
		for _, d := range top {
			dir := filepath.Join(folder, d.Name())
			eps, size, newest := episodeFiles(dir, 2)
			if newest == 0 {
				newest = modOf(d)
			}
			add(d.Name(), d.Name(), plural(eps, "episode"), newest, dir)
			it := &items[len(items)-1]
			it.Episodes, it.Size = eps, size
		}
	case Games:
		// roms/{platform}/: each game once (countGames' rule), never BIOS or saves.
		for _, p := range top {
			pdir := filepath.Join(folder, p.Name())
			subs, files := dirs(pdir)
			sheets := false
			for _, f := range files {
				if x := strings.ToLower(filepath.Ext(f.Name())); x == ".cue" || x == ".gdi" {
					sheets = true
				}
			}
			seen := map[string]bool{}
			for _, f := range files {
				x := strings.ToLower(filepath.Ext(f.Name()))
				stem := strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))
				if (sheets && slices.Contains(trackExts, x)) || seen[stem] {
					continue
				}
				seen[stem] = true
				add(p.Name()+"/"+f.Name(), stem, p.Name(), modOf(f), "")
			}
			for _, d := range subs {
				add(p.Name()+"/"+d.Name(), d.Name(), p.Name(), modOf(d), "")
			}
		}
	}
	return items
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// hasCover is whether a folder keeps a cover file (cover.jpg, poster.jpg, folder.jpg…).
func hasCover(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && coverIn(dir, entries, artNames) != ""
}

// itemPath is an item's file or folder inside its library, refusing an ID that leads out of it
// (.., an absolute path, a link pointing elsewhere).
func itemPath(root, kind, id string) (string, error) {
	folder, err := collectionFolder(root, kind)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(filepath.FromSlash(id))
	if id == "" || filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("that isn't something in this library")
	}
	p := filepath.Join(folder, clean)
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", errors.New("that isn't there any more")
	}
	base, err := filepath.EvalSymlinks(folder)
	if err != nil || !under(real, base) {
		return "", errors.New("that isn't something in this library")
	}
	return p, nil
}

// pictured fills in what the film or TV engine's record knows of its videos: their picture, whether one wouldn't
// open, and how long a film is.
func (d *TidyItemDetail) pictured(home, kind string, videos []string) {
	if kind != "movies" && kind != "tv" {
		return
	}
	rec := videoStates(home, kind)
	d.Quality, d.Unreadable = pictureOf(videos, rec)
	if kind == "movies" {
		longest := 0.0 // its extras are shorter
		for _, v := range videos {
			longest = max(longest, rec.Files[v].Duration)
		}
		d.Minutes = int(longest/60 + 0.5)
	}
}

// Item is one item's page: its files, size and format, read from its folder.
func Item(root, kind, id string) (TidyItemDetail, error) {
	p, err := itemPath(root, kind, id)
	if err != nil {
		return TidyItemDetail{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return TidyItemDetail{}, errors.New("that isn't there any more")
	}
	d := TidyItemDetail{Folder: p, Files: []TidyItemFile{}}
	d.ID, d.Added = id, fi.ModTime().Unix()
	d.Title, d.Sub = titleYear(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
	home, _ := os.UserHomeDir()
	if kind == "movies" || kind == "tv" || kind == "books" {
		d.Genre = itemGenres(home, kind)[id]
	}
	if !fi.IsDir() {
		d.pictured(home, kind, []string{p})
		d.Files = append(d.Files, TidyItemFile{Name: fi.Name(), Size: fi.Size()})
		d.Size, d.Format = fi.Size(), strings.ToUpper(strings.TrimPrefix(filepath.Ext(p), "."))
		return d, nil
	}
	d.Art = coverData(itemCover(root, kind, id, pageEdge))
	d.Cover = d.Art != ""
	exts := map[string]int{}
	var videos []string
	lrc := map[string]bool{}
	_ = filepath.WalkDir(p, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path != p && strings.HasPrefix(e.Name(), ".") {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		x := strings.ToLower(filepath.Ext(e.Name()))
		// The cover is the page's own picture, not one of its files.
		if slices.Contains(artExts, x) && slices.Contains(artNames, strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))) {
			return nil
		}
		if x == ".lrc" {
			lrc[strings.TrimSuffix(path, filepath.Ext(path))] = true
			return nil
		}
		d.Size += info.Size()
		rel, _ := filepath.Rel(p, path)
		if len(d.Files) < 500 {
			d.Files = append(d.Files, TidyItemFile{Name: filepath.ToSlash(rel), Size: info.Size()})
		} else {
			d.More++
		}
		if slices.Contains(videoExts, x) {
			videos = append(videos, path)
		}
		if slices.Contains(audioExts, x) || slices.Contains(videoExts, x) || x == ".epub" || x == ".pdf" || x == ".mobi" || x == ".azw3" || x == ".cbz" || x == ".cbr" {
			exts[x]++
		}
		return nil
	})
	if kind == "music" {
		// Counted once every file is read: a track's .lrc can come before or after it.
		tracks := map[string]bool{}
		for _, f := range d.Files {
			if slices.Contains(audioExts, strings.ToLower(filepath.Ext(f.Name))) {
				path := filepath.Join(p, filepath.FromSlash(f.Name))
				tracks[path] = lrc[strings.TrimSuffix(path, filepath.Ext(path))]
			}
		}
		d.Lyrics, d.LyricsKnown = lyricsOf(tracks, lyricWords(home))
	}
	d.pictured(home, kind, videos)
	if kind == "tv" {
		d.Missing = missingFrom(media.LoadRecord(root).Last[kind]["scan"].Result, id, d.Title)
		d.Guide = guide(p)
	}
	best := 0
	for x, n := range exts {
		if n > best || (n == best && strings.ToUpper(strings.TrimPrefix(x, ".")) < d.Format) {
			best, d.Format = n, strings.ToUpper(strings.TrimPrefix(x, "."))
		}
	}
	return d, nil
}

// itemEdge is a table cover's long side in pixels: drawn about 26 wide, so 96 is sharp on a Retina screen and a
// sixth of a 240-pixel copy's memory once WebKit has drawn it (the owner, Dec 20: memory creeping to 550 MB).
const itemEdge = 96

// pageEdge is the long side of the cover on an item's own page.
const pageEdge = 480

// coversAtOnce is the most covers one ItemCovers answers.
const coversAtOnce = 40

// ItemCovers are the small covers of up to coversAtOnce items of one library, as data: URLs by ID, for a phone or another
// computer, which can't load the window's own /covers/ files. An item with none, or an ID leading out of the library, is
// left out.
func ItemCovers(root, kind string, ids []string) map[string]string {
	out := map[string]string{}
	for i, id := range ids {
		if i == coversAtOnce {
			break
		}
		if u := coverData(ItemCover(root, kind, id)); u != "" {
			out[id] = u
		}
	}
	return out
}

// coverData is a cached cover (ItemCover's path) as a data: URL.
func coverData(p string) string {
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p) // #nosec G304 -- a cover this package made in its own cache folder
	if err != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
}

// coverCacheLimit bounds the covers' cache folder; the covers least recently used go first.
const coverCacheLimit = 500 << 20

// CoverDir is where the covers' small copies are kept (the system's cache folder).
var CoverDir = func() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "Homelab Wizard", "covers")
}

// ItemCover is the path of a small copy (itemEdge pixels on its long side) of an item's cover, made
// on first ask and kept in CoverDir; "" when the item keeps no cover. The cover itself is only read.
func ItemCover(root, kind, id string) string { return itemCover(root, kind, id, itemEdge) }

func itemCover(root, kind, id string, edge int) string {
	p, err := itemPath(root, kind, id)
	if err != nil {
		return ""
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return ""
	}
	src := coverIn(p, entries, artNames)
	// No cover file: the picture inside the album's first track (the music clean-up embeds the art).
	embedded := false
	if src == "" && (kind == "music" || kind == "audiobooks") {
		src, embedded = firstTrack(p, entries), true
	}
	if src == "" && (kind == "movies" || kind == "tv") {
		return jellyfinCover(root, strings.SplitN(filepath.ToSlash(id), "/", 2)[0], edge)
	}
	if src == "" {
		return ""
	}
	fi, err := os.Stat(src)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s\x00%d\x00%d\x00%v\x00%d", src, fi.Size(), fi.ModTime().UnixNano(), embedded, edge)
	return smallCover(key, func() image.Image {
		if embedded {
			if art := embeddedArt(src); art != nil {
				return shrinkFrom(bytes.NewReader(art), edge)
			}
			return nil
		}
		return shrink(src, edge)
	})
}

// jellyfinCover is a film's or show's small poster from Jellyfin (by its folder's name), made once into CoverDir.
func jellyfinCover(root, folder string, edge int) string {
	id := posterIDs(root)[strings.ToLower(folder)]
	if id == "" {
		return ""
	}
	return smallCover(fmt.Sprintf("jellyfin\x00%s\x00%d", id, edge), func() image.Image {
		if img := posterOf(root, folder); img != nil {
			return shrinkFrom(bytes.NewReader(img), edge)
		}
		return nil
	})
}

// smallCover is the cached small copy named by key, made by draw on first ask; "" when there's none to make.
func smallCover(key string, draw func() image.Image) string {
	sum := sha256.Sum256([]byte(key))
	out := filepath.Join(CoverDir(), hex.EncodeToString(sum[:12])+".jpg")
	if _, err := os.Stat(out); err == nil {
		now := time.Now()
		_ = os.Chtimes(out, now, now) // used: kept longest
		return out
	}
	img := draw()
	if img == nil {
		return ""
	}
	if err := os.MkdirAll(CoverDir(), 0o755); err != nil {
		return ""
	}
	tmp := out + ".part"
	f, err := os.Create(tmp) // #nosec G304 -- a file in the app's own cache folder, named by a hash
	if err != nil {
		return ""
	}
	err = jpeg.Encode(f, img, &jpeg.Options{Quality: 80})
	if cerr := f.Close(); err != nil || cerr != nil || os.Rename(tmp, out) != nil {
		_ = os.Remove(tmp)
		return ""
	}
	trimCovers(CoverDir(), coverCacheLimit)
	return out
}

// trimCovers keeps the cache folder under limit bytes, the covers least recently used going first.
func trimCovers(dir string, limit int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type c struct {
		path string
		size int64
		mod  time.Time
	}
	var all []c
	var total int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".jpg") {
			all = append(all, c{filepath.Join(dir, e.Name()), info.Size(), info.ModTime()})
			total += info.Size()
		}
	}
	if total <= limit {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].mod.Before(all[j].mod) })
	for _, x := range all {
		if total <= limit {
			return
		}
		if os.Remove(x.path) == nil {
			total -= x.size
		}
	}
}
