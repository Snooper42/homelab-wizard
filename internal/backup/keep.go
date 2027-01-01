package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// UpdateCopy is what the homelab keeps of an app's own data just before it
// updates the app (ADR-0020), in recovery-staging/before-update/<app>/<time>/:
// an archive of each folder and named volume it writes to, and its
// databases' dumps. A rollback puts it back.
type UpdateCopy struct {
	App  string    `json:"app"`
	When time.Time `json:"when"`
	// ImageID is the image the app ran when the copy was made.
	ImageID string         `json:"imageID"`
	Mounts  []CopiedMount  `json:"mounts,omitempty"`
	Skipped []SkippedMount `json:"skipped,omitempty"`
	Dumps   []CopiedDump   `json:"dumps,omitempty"`
	// Digest pulls that image again (AppImage.Digest). Only on what was set
	// aside, as its ImageID is; what v0.82 and before set aside has neither.
	Digest string `json:"digest,omitempty"`
	// WentBack is on what a rollback, or a return to a night, set aside, until
	// it is put back: homelab rollback <app> --undo puts back the newest that
	// has it.
	WentBack *WentBack `json:"wentBack,omitempty"`
	// Dir is the copy's folder (not saved).
	Dir string `json:"-"`
}

// WentBack is the rollback that set a copy aside.
type WentBack struct {
	To   time.Time `json:"to,omitzero"`    // the night, for a return to one
	Held bool      `json:"held,omitempty"` // the app's updates were, before it
}

// CopiedMount is one folder or volume in a copy.
type CopiedMount struct {
	Kind    string `json:"kind"`   // folder or volume
	Source  string `json:"source"` // the folder on this machine, or the volume's name
	Target  string `json:"target"` // where the app sees it
	Archive string `json:"archive"`
	Bytes   int64  `json:"bytes"`
}

// SkippedMount is a folder or volume left out of a copy, and why.
type SkippedMount struct {
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Bytes  int64  `json:"bytes,omitempty"`
	Why    string `json:"why"`
}

// CopiedDump is a database's dump kept with a copy.
type CopiedDump struct {
	App  string `json:"app"` // the database
	File string `json:"file"`
}

// CopiesFolder and RolledBackFolder are in recovery-staging: the copies
// made before updates, and the data a rollback set aside (never deleted
// by the rollback).
const (
	CopiesFolder     = "before-update"
	RolledBackFolder = stopped.RolledBackFolder
	copyFile         = "copy.json"
)

// CopyStamp names a copy's folder by its time.
const CopyStamp = "20060102-150405"

// NewCopy is an empty copy of app's data, in its own folder under staging.
func NewCopy(staging, app, imageID string, now time.Time) UpdateCopy {
	return UpdateCopy{App: app, When: now, ImageID: imageID, Dir: filepath.Join(staging, CopiesFolder, app, now.Format(CopyStamp))}
}

// Save writes the copy's record into its folder.
func (c UpdateCopy) Save() error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(c.Dir, copyFile), append(data, '\n'))
}

// writeSynced writes a small file whole and on the disk, or not at all.
func writeSynced(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if serr := syncClose(tmp); err == nil {
		err = serr
	}
	if err != nil {
		return err
	}
	return keep(tmp.Name(), path)
}

// Begin marks a copy of today's data, set aside whole, as the one to put
// back: from here on the app's own is being replaced. Finish takes the mark
// away, once the app has one day's data again, whichever.
func (c UpdateCopy) Begin() error {
	return writeSynced(filepath.Join(c.Dir, stopped.UnfinishedFile), []byte(c.App+"\n"))
}

// Finish is Begin's end.
func (c UpdateCopy) Finish() error {
	if err := os.Remove(filepath.Join(c.Dir, stopped.UnfinishedFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// NoteRan keeps that the app was started since Begin, by something other than
// the homelab: Docker forgets it once the container is made again.
func (c UpdateCopy) NoteRan() error {
	return writeSynced(filepath.Join(c.Dir, stopped.RanFile), []byte(c.App+"\n"))
}

// Ran is NoteRan's note.
func (c UpdateCopy) Ran() bool {
	_, err := os.Stat(filepath.Join(c.Dir, stopped.RanFile))
	return err == nil
}

// Unfinished is the copy of an app's data set aside by a rollback that was
// cut short while it replaced it; the oldest, should there be more: a later
// one was made of a mix. One whose record can't be read is an error, with
// its folder: the app's data is a mix all the same.
func Unfinished(staging, app string) (c UpdateCopy, ok bool, err error) {
	marks, _ := filepath.Glob(filepath.Join(staging, RolledBackFolder, app, "*", stopped.UnfinishedFile))
	for _, m := range marks {
		this, err := loadCopy(filepath.Dir(m))
		if err == nil && (this.App != app || this.When.IsZero()) {
			err = errors.New("it is not whole")
		}
		if err != nil {
			return UpdateCopy{App: app, Dir: filepath.Dir(m)}, true, fmt.Errorf("the record of what %s held, set aside in %s, can't be read: %w", app, filepath.Dir(m), err)
		}
		if !ok || this.When.Before(c.When) {
			c, ok = this, true
		}
	}
	return c, ok, nil
}

// ToUndo is what the newest rollback of an app, or return to a night, not
// undone since, set aside.
func ToUndo(staging, app string) (c UpdateCopy, ok bool) {
	records, _ := filepath.Glob(filepath.Join(staging, RolledBackFolder, app, "*", copyFile))
	for _, p := range records {
		if this, err := loadCopy(filepath.Dir(p)); err == nil && this.App == app && this.WentBack != nil && (!ok || this.When.After(c.When)) {
			c, ok = this, true
		}
	}
	return c, ok
}

func loadCopy(dir string) (UpdateCopy, error) {
	var c UpdateCopy
	data, err := os.ReadFile(filepath.Join(dir, copyFile))
	if err == nil {
		err = json.Unmarshal(data, &c)
	}
	c.Dir = dir
	return c, err
}

// Copies are an app's complete copies (those with a record), newest first.
func Copies(staging, app string) []UpdateCopy {
	dirs, _ := filepath.Glob(filepath.Join(staging, CopiesFolder, app, "*", copyFile))
	var out []UpdateCopy
	for _, p := range dirs {
		if c, err := loadCopy(filepath.Dir(p)); err == nil {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return out
}

// LatestCopy is an app's newest complete copy.
func LatestCopy(staging, app string) (UpdateCopy, bool) {
	if cs := Copies(staging, app); len(cs) > 0 {
		return cs[0], true
	}
	return UpdateCopy{}, false
}

// PruneCopies keeps an app's newest copy and removes the others, and any
// folder a copy left unfinished. It returns what it removed.
func PruneCopies(staging, app string) []string {
	keep := ""
	if c, ok := LatestCopy(staging, app); ok {
		keep = c.Dir
	}
	dirs, _ := filepath.Glob(filepath.Join(staging, CopiesFolder, app, "*"))
	var removed []string
	for _, d := range dirs {
		if d != keep && os.RemoveAll(d) == nil {
			removed = append(removed, d)
		}
	}
	return removed
}

// ExpireCopies removes the copies older than maxAge, the rollback window:
// after it there is no earlier image to go back to either.
func ExpireCopies(staging string, now time.Time, maxAge time.Duration) []string {
	apps, _ := os.ReadDir(filepath.Join(staging, CopiesFolder))
	var removed []string
	for _, a := range apps {
		for _, c := range Copies(staging, a.Name()) {
			if now.Sub(c.When) > maxAge && os.RemoveAll(c.Dir) == nil {
				removed = append(removed, c.Dir)
			}
		}
	}
	return removed
}
