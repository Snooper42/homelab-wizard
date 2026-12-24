// The cover of a comics series that keeps no cover file: the first page of its first issue, read from inside the
// .cbz (a zip) or .cbr (a RAR, or a zip by the wrong name). The comic is only read.
package library

import (
	"archive/zip"
	"bytes"
	"cmp"
	"image"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/nwaples/rardecode/v2"
	_ "golang.org/x/image/webp" // pages saved as WebP
)

// pagedExts are the comics a page can be read from.
var pagedExts = []string{".cbz", ".cbr"}

var pageExts = []string{".jpg", ".jpeg", ".png", ".webp"}

const (
	pageMaxBytes  = 40 << 20
	pageMaxPixels = 80_000_000
	// rarDictionary bounds what unpacking one page may take: WinRAR's own default, twice.
	rarDictionary = 64 << 20
)

// onePage has one page unpacked at a time: a page is large, and a table asks for forty covers at once.
var onePage sync.Mutex

// firstIssue is a series' first comic a page can be read from: in its own folder, or its first volume's.
func firstIssue(dir string) string {
	sub, files := dirs(dir)
	var names []string
	for _, f := range files {
		if slices.Contains(pagedExts, strings.ToLower(filepath.Ext(f.Name()))) {
			names = append(names, f.Name())
		}
	}
	if len(names) > 0 {
		return filepath.Join(dir, slices.MinFunc(names, naturally))
	}
	names = names[:0]
	for _, d := range sub {
		if aVolume.MatchString(d.Name()) {
			names = append(names, d.Name())
		}
	}
	slices.SortFunc(names, naturally)
	for _, n := range names {
		if p := firstIssue(filepath.Join(dir, n)); p != "" {
			return p
		}
	}
	return ""
}

// naturally compares names as people order them: page 2 before page 10.
func naturally(a, b string) int {
	x, y := strings.ToLower(a), strings.ToLower(b)
	digits := func(s string) string { return s[:len(s)-len(strings.TrimLeft(s, "0123456789"))] }
	for x != "" && y != "" {
		m, n := digits(x), digits(y)
		if m != "" && n != "" {
			p, q := strings.TrimLeft(m, "0"), strings.TrimLeft(n, "0")
			if len(p) != len(q) {
				return len(p) - len(q)
			}
			if c := strings.Compare(p, q); c != 0 {
				return c
			}
			x, y = x[len(m):], y[len(n):]
			continue
		}
		if x[0] != y[0] {
			return int(x[0]) - int(y[0])
		}
		x, y = x[1:], y[1:]
	}
	if len(x) != len(y) {
		return len(x) - len(y)
	}
	return strings.Compare(a, b)
}

// isPage is whether a file inside a comic is one of its pages, not what a Mac or a scanner left beside them.
func isPage(name string) bool {
	name = strings.ReplaceAll(name, `\`, "/")
	return slices.Contains(pageExts, strings.ToLower(path.Ext(name))) && !strings.HasPrefix(path.Base(name), ".") && !strings.Contains("/"+name, "/__MACOSX/")
}

// firstPage is a comic's first page, at most edge pixels on its long side; nil when it can't be read.
func firstPage(comic string, edge int) image.Image {
	onePage.Lock()
	defer onePage.Unlock()
	data := pageIn(comic)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > pageMaxPixels/cfg.Height {
		return nil
	}
	return shrinkFrom(bytes.NewReader(data), edge)
}

// pageIn is the first page's own bytes, nil when there is none. What the comic is, is read from its first bytes:
// many a .cbr is a zip.
func pageIn(comic string) []byte {
	f, err := os.Open(comic) // #nosec G304 -- a comic found inside the comics folder, opened read only
	if err != nil {
		return nil
	}
	defer f.Close()
	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil {
		return nil
	}
	if string(magic) == "Rar!" {
		return rarPage(comic)
	}
	fi, err := f.Stat()
	if err != nil {
		return nil
	}
	z, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return nil
	}
	var first *zip.File
	for _, e := range z.File {
		if isPage(e.Name) && !e.FileInfo().IsDir() && (first == nil || naturally(e.Name, first.Name) < 0) {
			first = e
		}
	}
	if first == nil {
		return nil
	}
	return allOf(first.Open())
}

func rarPage(comic string) []byte {
	all, err := rardecode.List(comic, rardecode.MaxDictionarySize(rarDictionary))
	if err != nil {
		return nil
	}
	var first *rardecode.File
	for _, e := range all {
		if isPage(e.Name) && !e.IsDir && !e.Encrypted && (first == nil || naturally(e.Name, first.Name) < 0) {
			first = e
		}
	}
	if first == nil {
		return nil
	}
	return allOf(first.Open())
}

// allOf is all of one page, nil when it is too large or breaks off.
func allOf(r io.ReadCloser, err error) []byte {
	if err != nil {
		return nil
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, pageMaxBytes+1))
	if err != nil || len(b) > pageMaxBytes {
		return nil
	}
	return b
}

// comicArt is Overview's few covers for comics.
func comicArt(folder string) (out []string) {
	top, _ := dirs(folder)
	slices.SortStableFunc(top, func(a, b os.DirEntry) int { return cmp.Compare(modOf(b), modOf(a)) })
	for i, d := range top {
		if len(out) == artPerLibrary || i == artVisits/4 {
			break
		}
		for _, s := range comicSeries(folder, d.Name(), 0, 2) {
			if !s.paged {
				continue
			}
			if u := asData(firstPage(firstIssue(filepath.Join(folder, filepath.FromSlash(s.id))), artEdge)); u != "" {
				out = append(out, u)
			}
			break
		}
	}
	return out
}
