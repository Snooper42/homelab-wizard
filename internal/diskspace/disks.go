package diskspace

import (
	"math"
	"time"
)

// Disk is one disk as Settings › Storage draws it, on the computer and on
// the web page (the app's own Disk says what each field is).
type Disk struct {
	Label     string `json:"label"`
	Space     string `json:"space"`
	Low       bool   `json:"low"`
	Hint      string `json:"hint,omitempty"`
	Name      string `json:"name,omitempty"`
	Free      uint64 `json:"free"`
	Total     uint64 `json:"total"`
	Filling   bool   `json:"filling,omitempty"`
	Grew      string `json:"grew,omitempty"`
	Purgeable uint64 `json:"purgeable,omitempty"`
	Parts     []Part `json:"parts,omitempty"`
	// Keeps are the homelab's folders on it, by their names in Settings ("media", "downloads").
	Keeps []string `json:"keeps,omitempty"`
	// Held are the trashes on it worth emptying.
	Held []Held `json:"held,omitempty"`
	// FullIn is in how many days it is full at the rate it fills; none when it isn't filling.
	FullIn int `json:"fullIn,omitempty"`
}

// Disks reads the disks under the homelab folder and its folder settings.
// purgeable says what macOS could free on one beyond what is free; nil where
// nothing can ask it.
func Disks(root, home string, env map[string]string, purgeable func(path string, free uint64) uint64) []Disk {
	var out []Disk
	readings := LoadGrowth(GrowthPath(root))
	grew := Grown(readings)
	days := LoadHistory(HistoryPath(root))
	for _, v := range Check(Locations(root, home, env)) {
		d := disk(v, readings, grew, WarnPercent(env), purgeable)
		if in, _, ok := Runway(days[v.Names[0]], time.Now()); ok && in < 730 {
			d.FullIn = max(1, int(math.Round(in)))
		}
		out = append(out, d)
	}
	return out
}

// disk is one volume as the page draws it, warned about from warnAt percent free.
func disk(v Volume, readings []Reading, grew []Measure, warnAt int, purgeable func(path string, free uint64) uint64) Disk {
	d := Disk{Label: v.Label(), Space: v.Describe(), Low: v.Low(), Free: v.Free, Total: v.Total, Filling: v.Filling(warnAt), Parts: Parts(readings, v), Keeps: v.Names, Held: heldOn(readings, v)}
	if purgeable != nil {
		d.Purgeable = purgeable(v.Path, v.Free)
	}
	if d.Filling {
		d.Grew = GrowthWords(OnDisk(grew, v), 3)
	}
	d.Name = v.DriveName()
	if d.Low {
		d.Hint = "Under " + Size(Threshold(v.Total)) + ": " + Advice
	}
	return d
}
