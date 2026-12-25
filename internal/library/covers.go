// The covers beside a library's items (collection.go): small JPEG copies in a cache folder on disk, made once, the
// oldest dropped past a limit.

package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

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
	// A comic is its own cover: its series' first issue, by its first page.
	page := false
	if src == "" && kind == "comics" {
		src, page = firstIssue(p), true
	}
	if src == "" {
		return ""
	}
	fi, err := os.Stat(src)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s\x00%d\x00%d\x00%v\x00%d", src, fi.Size(), fi.ModTime().UnixNano(), embedded, edge)
	if page {
		key += "\x00page"
	}
	return smallCover(key, func() image.Image {
		if page {
			return firstPage(src, edge)
		}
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
