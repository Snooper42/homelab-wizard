// What each library holds, item by item (albums, films, shows, books, audiobooks, comics' series,
// games), for Library's collection pages: read from the folders, never written. Each library's
// list is kept in memory (names, folders, dates: no images) and read again when its folder
// changes; covers are small JPEG copies in a cache folder on disk, made once and served as files.

package library

import (
	"errors"
	"fmt"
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
	// Stream is a film that plays from the internet: a .strm file, or a link. Read by its name alone.
	Stream bool `json:"stream,omitempty"`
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
	// Calibre is a book's number in Calibre's library, which is its page in Calibre-Web; 0 when it isn't in it.
	Calibre int `json:"calibre,omitempty"`
}

// TidyGap is a season's missing episodes: Season 0 is the specials, -1 a show numbered without seasons.
type TidyGap struct {
	Season   int   `json:"season"`
	Episodes []int `json:"episodes"`
}

var (
	audioExts = media.SongTypes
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
	if kind != Games {
		d.Title = withColons(d.Title)
	}
	if kind == "books" {
		if m := calibreID.FindStringSubmatch(d.Title); m != nil {
			d.Title = m[1]
		}
		if n, ok := calibreNames(filepath.Dir(filepath.Dir(p)))[id]; ok {
			d.Title, d.Sub = n.title, n.authors
		}
	}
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
		x := strings.ToLower(filepath.Ext(e.Name()))
		if link := e.Type()&os.ModeSymlink != 0; kind == "movies" && (x == ".strm" || link && slices.Contains(videoExts, x)) {
			if rel, _ := filepath.Rel(p, path); len(d.Files) < 500 {
				d.Files = append(d.Files, TidyItemFile{Name: filepath.ToSlash(rel), Stream: true})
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
	if kind == "books" {
		if books, err := collectionFolder(root, kind); err == nil {
			d.Calibre = calibreNumber(books, id)
		}
	}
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
