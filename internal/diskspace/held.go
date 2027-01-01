package diskspace

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Held is a trash on a disk and what it holds, by the latest reading: space that can be had back.
type Held struct {
	Bytes int64 `json:"bytes"`
	// Library: Library's own trash, which empties itself and can be emptied from Settings › Storage. Otherwise the
	// drive's Trash, which is the system's to empty.
	Library bool `json:"library,omitempty"`
}

// HeldFrom is the least worth a row.
const HeldFrom = 100_000_000

// heldOn are the trashes on v worth a row, Library's first.
func heldOn(rs []Reading, v Volume) []Held {
	if len(rs) == 0 {
		return nil
	}
	var out []Held
	own := media.TidyTrash(ExternalDrive(v.Path))
	for _, m := range OnDisk(rs[len(rs)-1].Measures, v) {
		if m.Kind == "trash" && m.Bytes >= HeldFrom {
			out = append(out, Held{Bytes: m.Bytes, Library: m.Path == own})
		}
	}
	slices.SortStableFunc(out, func(a, b Held) int {
		switch {
		case a.Library == b.Library:
			return 0
		case a.Library:
			return -1
		}
		return 1
	})
	return out
}

// DriveNamed is the external drive called name that one of the homelab's folders is on ("Hobbies": /Volumes/Hobbies).
func DriveNamed(name, root, home string, env map[string]string) (string, error) {
	for _, l := range Locations(root, home, env) {
		if drive := ExternalDrive(l.Path); drive != "" && driveName(drive) == name {
			if !Mounted(drive) {
				return "", fmt.Errorf("%s isn't plugged in", name)
			}
			return drive, nil
		}
	}
	return "", fmt.Errorf("the homelab keeps nothing on a drive called %q", name)
}

// MeasureAgain measures one folder of the latest reading again, as after it was emptied; one that isn't in the
// reading, or there is no reading yet, changes nothing.
func MeasureAgain(path, folder string) error {
	rs := LoadGrowth(path)
	if len(rs) == 0 {
		return nil
	}
	last := rs[len(rs)-1]
	i := slices.IndexFunc(last.Measures, func(m Measure) bool { return m.Path == folder })
	if i < 0 {
		return nil
	}
	day, err := time.ParseInLocation(time.DateOnly, last.Day, time.Local)
	if err != nil {
		return err
	}
	n, err := Allocated(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	last.Measures[i].Bytes = n
	return RecordGrowth(path, day, last.Measures)
}
