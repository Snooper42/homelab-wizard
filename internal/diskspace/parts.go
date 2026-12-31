package diskspace

import (
	"path/filepath"
	"strings"
)

// What takes each disk, for Settings › Storage's bar and its legend (the
// owner, Dec 20: "a legend and stacked chart with the different media
// types"): the latest reading's folders on the disk, as kinds people know.

// Part is one kind on a disk and the space its folders take.
type Part struct {
	Kind  string `json:"kind"` // movies, tv, music, books, photos, downloads, backups, apps, trash
	Name  string `json:"name"` // "Movies"
	Bytes int64  `json:"bytes"`
}

// partKinds are the kinds in the bar's order, each as people say it.
var partKinds = []struct{ kind, name string }{
	{"movies", "Movies"}, {"tv", "TV"}, {"music", "Music"}, {"books", "Books"},
	{"photos", "Photos"}, {"downloads", "Downloads"}, {"backups", "Backups"}, {"apps", "Apps"}, {"trash", "Trash"},
}

// partOf is the part a measure counts in: Audiobooks and Comics with
// Books, every app's folder as Apps; a measure from before kinds were
// kept goes by its name ("Movies"), else it is an app's.
func partOf(m Measure) string {
	k := m.Kind
	if k == "" {
		for kind, name := range libraryNames {
			if m.Name == name {
				k = kind
			}
		}
	}
	switch k {
	case "audiobooks", "comics":
		return "books"
	case "movies", "tv", "music", "books", "photos", "downloads", "backups", "trash":
		return k
	}
	return "apps"
}

// Parts is what each kind takes on v by the latest reading, in the bar's
// order, kinds with nothing left out. A folder inside another measured one
// (a library under the downloads folder) is taken out of the one holding
// it, and a folder measured twice counts once, so nothing is counted twice.
func Parts(rs []Reading, v Volume) []Part {
	if len(rs) == 0 {
		return nil
	}
	ms := OnDisk(rs[len(rs)-1].Measures, v)
	sums := map[string]int64{}
	for i, m := range ms {
		n, twice := m.Bytes, false
		for j, c := range ms {
			switch {
			case i == j:
			case c.Path == m.Path:
				twice = twice || j < i
			case inside(c.Path, m.Path) && !between(ms, c.Path, m.Path):
				n -= c.Bytes
			}
		}
		if !twice && n > 0 {
			sums[partOf(m)] += n
		}
	}
	var out []Part
	for _, k := range partKinds {
		if sums[k.kind] > 0 {
			out = append(out, Part{Kind: k.kind, Name: k.name, Bytes: sums[k.kind]})
		}
	}
	return out
}

// inside: p is a folder under dir.
func inside(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// between: another measured folder holds p and sits under dir, so p is
// taken out of that one, not of dir as well.
func between(ms []Measure, p, dir string) bool {
	for _, k := range ms {
		if k.Path != p && k.Path != dir && inside(p, k.Path) && inside(k.Path, dir) {
			return true
		}
	}
	return false
}
