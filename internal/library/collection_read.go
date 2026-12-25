// How each library's folders are read into its list (collection.go): what a film, show, album, book, comic or game
// is made of, and what the engines and Jellyfin know of it.

package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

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

// comicFiles is how many issues a series folder keeps, their size,
// and whether one of them can show its first page.
func comicFiles(dir string) (n int, size int64, paged bool) {
	_, files := dirs(dir)
	for _, f := range files {
		if !slices.Contains(comicExts, strings.ToLower(filepath.Ext(f.Name()))) {
			continue
		}
		n++
		paged = paged || slices.Contains(pagedExts, strings.ToLower(filepath.Ext(f.Name())))
		if info, err := f.Info(); err == nil {
			size += info.Size()
		}
	}
	return n, size, paged
}

// series is a folder of comics: where it is under the library ("DC/Batman"),
// its issues, their size, and when it last changed.
type series struct {
	id     string
	issues int
	size   int64
	added  int64
	// paged: one of its comics can show its first page (pages.go).
	paged bool
}

// aVolume is a folder that divides a series, and is no series of its own.
var aVolume = regexp.MustCompile(`(?i)^(v|vol\.?|volume|book|part|season|annuals?|specials?|tpbs?)?\s*\d*$`)

// comicSeries is the series under folder/id, depth folders deep at most: a
// folder that holds comics is one, whatever it is sorted under (a publisher,
// then an era), and its Volume 1 and Annuals are part of it.
func comicSeries(folder, id string, added int64, depth int) (out []series) {
	dir := filepath.Join(folder, filepath.FromSlash(id))
	own := series{id: id, added: added}
	own.issues, own.size, own.paged = comicFiles(dir)
	subs, _ := dirs(dir)
	for _, d := range subs {
		if depth <= 1 {
			break
		}
		for _, s := range comicSeries(folder, id+"/"+d.Name(), modOf(d), depth-1) {
			if s.id == id+"/"+d.Name() && aVolume.MatchString(d.Name()) {
				own.issues, own.size, own.added = own.issues+s.issues, own.size+s.size, max(own.added, s.added)
				own.paged = own.paged || s.paged
				continue
			}
			out = append(out, s)
		}
	}
	if own.issues > 0 {
		out = append([]series{own}, out...)
	}
	return out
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
		if kind != Games { // a game's name is its file's, exactly
			title = withColons(title)
		}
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
		names := calibreNames(folder)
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
				if n, ok := names[it.ID]; ok {
					it.Title, it.Sub, it.Artist = n.title, n.authors, n.authors
				}
				it.Formats, it.Size = bookFiles(bdir)
			}
		}
	case "comics":
		for _, d := range top {
			under := comicSeries(folder, d.Name(), modOf(d), 4)
			if len(under) == 0 {
				under = []series{{id: d.Name(), added: modOf(d)}}
			}
			for _, s := range under {
				sub := plural(s.issues, "issue")
				if from, _, deeper := strings.Cut(s.id, "/"); deeper {
					sub = join(from, sub)
				}
				add(s.id, path.Base(s.id), sub, s.added, filepath.Join(folder, filepath.FromSlash(s.id)))
				it := &items[len(items)-1]
				it.Issues, it.Size = s.issues, s.size
				it.Cover = it.Cover || s.paged
			}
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
