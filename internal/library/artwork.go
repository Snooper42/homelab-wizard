// A few covers from each library for Overview's artwork stacks: found by a short, bounded look
// for the cover files the apps keep beside the media (cover.jpg, poster.jpg, folder.jpg), opened
// read only and made into small thumbnails. Nothing in a library is ever written.

package library

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // covers saved as PNG
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

const (
	artPerLibrary = 3
	// artVisits bounds the folders looked in per library, so a library of thousands of albums
	// costs a moment, not a walk.
	artVisits   = 80
	artMaxBytes = 12 << 20
	artEdge     = 240
	artKeep     = time.Hour
)

// artNames are the cover files the apps keep beside the media (Navidrome and beets, Jellyfin,
// Calibre, Audiobookshelf), in the order looked for.
var artNames = []string{"cover", "poster", "folder", "front", "album"}

var artExts = []string{".jpg", ".jpeg", ".png"}

// gameArtNames are RomM's box art files, the big one first.
var gameArtNames = []string{"big", "small"}

var artCache = struct {
	sync.Mutex
	at  map[string]time.Time
	got map[string][]string
}{at: map[string]time.Time{}, got: map[string][]string{}}

// Artwork is up to three small covers (data: URLs) from a library, the most recently changed
// folders first; none for a library that isn't there or keeps no cover files (Games: RomM keeps
// its box art in its own data).
func Artwork(root, kind string) []string {
	names, depth := artNames, 3
	var folder string
	switch {
	case kind == Games:
		// RomM's own box art, beside the homelab (stacks/romm: ./appdata/romm/resources), never the ROMs' folder:
		// resources/roms/{platform}/{rom}/cover/big.png.
		folder, names, depth = filepath.Join(root, "appdata", "romm", "resources", "roms"), gameArtNames, 4
	case slices.Contains(media.Kinds, kind):
		home, _ := os.UserHomeDir()
		folder = media.Library(core.Env(root), home, kind)
	default:
		return []string{}
	}
	artCache.Lock()
	if at, ok := artCache.at[folder]; ok && time.Since(at) < artKeep {
		got := artCache.got[folder]
		artCache.Unlock()
		return got
	}
	artCache.Unlock()
	got := []string{}
	for _, p := range findCovers(folder, names, depth, artPerLibrary, artVisits) {
		if u := thumbnail(p, artEdge); u != "" {
			got = append(got, u)
		}
	}
	// Comics keep no cover files: the series newest on the drive, by their first pages.
	if kind == "comics" && len(got) == 0 {
		got = append(got, comicArt(folder)...)
	}
	artCache.Lock()
	artCache.at[folder], artCache.got[folder] = time.Now(), got
	artCache.Unlock()
	return got
}

// findCovers looks for cover files (by names) up to depth folders down (Artist/Album, Movie,
// Author/Book), newest folders first, visiting at most visits folders; hidden folders are skipped.
func findCovers(folder string, names []string, depth, want, visits int) []string {
	var out []string
	queue := []struct {
		dir   string
		depth int
	}{{folder, 0}}
	for len(queue) > 0 && len(out) < want && visits > 0 {
		at := queue[0]
		queue = queue[1:]
		visits--
		entries, err := os.ReadDir(at.dir)
		if err != nil {
			continue
		}
		if at.depth > 0 {
			if p := coverIn(at.dir, entries, names); p != "" {
				out = append(out, p)
				continue
			}
		}
		if at.depth >= depth {
			continue
		}
		type sub struct {
			path string
			mod  time.Time
		}
		var subs []sub
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "@") {
				continue
			}
			var mod time.Time
			if fi, err := e.Info(); err == nil {
				mod = fi.ModTime()
			}
			subs = append(subs, sub{filepath.Join(at.dir, e.Name()), mod})
		}
		sort.SliceStable(subs, func(i, j int) bool { return subs[i].mod.After(subs[j].mod) })
		for _, s := range subs {
			queue = append(queue, struct {
				dir   string
				depth int
			}{s.path, at.depth + 1})
		}
	}
	return out
}

// coverIn is the cover file in one folder's entries, or "".
func coverIn(dir string, entries []os.DirEntry, names []string) string {
	files := map[string]string{}
	for _, e := range entries {
		if e.Type().IsRegular() {
			files[strings.ToLower(e.Name())] = e.Name()
		}
	}
	for _, n := range names {
		for _, x := range artExts {
			if name, ok := files[n+x]; ok {
				return filepath.Join(dir, name)
			}
		}
	}
	return ""
}

// thumbnail opens an image read only and gives it back at most edge pixels on its long side, as
// a JPEG data: URL; "" for a file too big or not an image.
func thumbnail(path string, edge int) string {
	return asData(shrink(path, edge))
}

func asData(dst image.Image) string {
	if dst == nil {
		return ""
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 80}) != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// shrink opens an image read only and gives it back at most edge pixels on its long side; nil for
// a file too big or not an image.
func shrink(path string, edge int) image.Image {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > artMaxBytes {
		return nil
	}
	f, err := os.Open(path) // #nosec G304 -- a cover file found inside a library folder, opened read only
	if err != nil {
		return nil
	}
	defer f.Close()
	return shrinkFrom(f, edge)
}

// shrinkFrom decodes a picture (a file, or one a song keeps inside itself) and shrinks it to edge pixels on
// its long side.
func shrinkFrom(r io.Reader, edge int) image.Image {
	src, _, err := image.Decode(r)
	if err != nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return nil
	}
	scale := min(1, float64(edge)/float64(max(w, h)))
	tw, th := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		for x := range tw {
			// The middle of what it covers, from up to sixteen points of it: one point alone leaves a page's lines ragged.
			var sum [4]uint32
			for i := range uint32(16) {
				r, g, bl, a := src.At(b.Min.X+(x*4+int(i%4))*w/(tw*4), b.Min.Y+(y*4+int(i/4))*h/(th*4)).RGBA()
				sum[0], sum[1], sum[2], sum[3] = sum[0]+r, sum[1]+g, sum[2]+bl, sum[3]+a
			}
			dst.SetRGBA64(x, y, color.RGBA64{R: uint16(sum[0] / 16), G: uint16(sum[1] / 16), B: uint16(sum[2] / 16), A: uint16(sum[3] / 16)}) // #nosec G115 -- the middle of sixteen 16-bit values fits 16 bits
		}
	}
	return dst
}
