package diskspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// What grew: the sizes the homelab already measures (each app's folder, by
// the nightly backup; each library, by Library), kept one reading a day for
// two weeks, so the heads-up and the Sunday summary can say which folders
// took the space this week ("TV +12 GB"). Nothing new is measured for it.

// Measure is one folder's size now: what it is to people ("TV", "Lidarr")
// and where it is, to tell which disk it is on.
type Measure struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	// Kind is what it is, for each disk's parts (parts.go): "app" for an
	// app's folder, a library's kind ("movies"), "photos", "downloads",
	// "backups" or "trash"; none in readings from before it was kept.
	Kind string `json:"kind,omitempty"`
}

// Reading is one day's measures.
type Reading struct {
	Day      string    `json:"day"` // 2006-01-02, local
	Measures []Measure `json:"measures"`
}

// GrowthPath is where the readings are kept in the homelab folder.
func GrowthPath(root string) string { return filepath.Join(root, "data", "growth.json") }

// growthKeepDays is how long readings are kept: a week to compare with,
// and a week more for nights the computer was off.
const growthKeepDays = 15

// LoadGrowth reads the readings, oldest first; none (or a damaged file) is none.
func LoadGrowth(path string) []Reading {
	var rs []Reading
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &rs)
	}
	return rs
}

// RecordGrowth keeps today's measures (a later reading the same day replaces
// the earlier) and drops readings older than two weeks.
func RecordGrowth(path string, now time.Time, measures []Measure) error {
	day := now.Format(time.DateOnly)
	oldest := now.AddDate(0, 0, -growthKeepDays).Format(time.DateOnly)
	var kept []Reading
	for _, r := range LoadGrowth(path) {
		if r.Day != day && r.Day >= oldest {
			kept = append(kept, r)
		}
	}
	kept = append(kept, Reading{Day: day, Measures: measures})
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Day < kept[j].Day })
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(kept, "", " ")
	if err != nil {
		return err
	}
	return lockedfile.Write(path, append(data, '\n'), 0o600)
}

// GrewFrom is the least growth worth naming: a folder a few hundred MB
// bigger is a database at work, not where the disk went.
const GrewFrom = 1 << 30

// Grown is how much each folder grew this week, largest first: the newest
// reading against the one nearest a week before it, at least six days
// older. None until there are readings that far apart; a folder in only one
// of them (a new app, a library first measured) is left out, as is one
// that grew under GrewFrom or shrank.
func Grown(rs []Reading) []Measure {
	if len(rs) < 2 {
		return nil
	}
	last := rs[len(rs)-1]
	at, err := time.Parse(time.DateOnly, last.Day)
	if err != nil {
		return nil
	}
	want := at.AddDate(0, 0, -7)
	var base *Reading
	best := time.Duration(1<<63 - 1)
	for i := range rs[:len(rs)-1] {
		d, err := time.Parse(time.DateOnly, rs[i].Day)
		if err != nil || at.Sub(d) < 6*24*time.Hour {
			continue
		}
		off := d.Sub(want)
		if off < 0 {
			off = -off
		}
		if off < best {
			best, base = off, &rs[i]
		}
	}
	if base == nil {
		return nil
	}
	before := map[string]int64{}
	for _, m := range base.Measures {
		before[m.Name] = m.Bytes
	}
	var out []Measure
	for _, m := range last.Measures {
		was, ok := before[m.Name]
		if !ok || m.Bytes-was < GrewFrom {
			continue
		}
		out = append(out, Measure{Name: m.Name, Path: m.Path, Bytes: m.Bytes - was})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Bytes != out[j].Bytes {
			return out[i].Bytes > out[j].Bytes
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// OnDisk is the growth on v's disk. A folder no longer there (an app
// removed, a library moved) is on none: on Windows its drive letter alone
// would still name a disk.
func OnDisk(grew []Measure, v Volume) []Measure {
	id := volumeID(v.Path)
	var out []Measure
	for _, g := range grew {
		if _, err := os.Stat(g.Path); err == nil && volumeID(g.Path) == id {
			out = append(out, g)
		}
	}
	return out
}

// GrowthWords names the n folders that grew most: "TV +12 GB, Music +3.1 GB".
func GrowthWords(grew []Measure, n int) string {
	var parts []string
	for i, g := range grew {
		if i == n {
			break
		}
		parts = append(parts, g.Name+" +"+Size(uint64(g.Bytes))) // #nosec G115 -- growth is positive
	}
	return strings.Join(parts, ", ")
}
