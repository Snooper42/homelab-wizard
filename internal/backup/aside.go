package backup

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// Aside is what an app held before a rollback replaced it, in
// recovery-staging/rolled-back/<app>/<ID>/. Nothing deletes it by itself:
// only someone at the computer (homelab rollback <app> --delete <ID>).
type Aside struct {
	App  string    `json:"app"`
	Name string    `json:"name"`
	ID   string    `json:"id"`
	When time.Time `json:"when"`
	Size int64     `json:"size"`
	// Needed says the app's rollback was cut short: what it holds is a mix of
	// two days, and this may be all there is of today's. It can't be deleted.
	Needed bool `json:"needed,omitempty"`
	// Versioned says its record has the version it belongs to.
	Versioned bool `json:"-"`
}

// Asides is everything rollbacks set aside in the homelab at root, newest
// first; one whose record was never written too, as it takes room all the same.
func Asides(root string, name func(app string) string) []Aside {
	dir := filepath.Join(root, "recovery-staging", RolledBackFolder)
	out := []Aside{}
	apps, _ := os.ReadDir(dir)
	for _, app := range apps {
		if !app.IsDir() {
			continue
		}
		needed := stopped.CutShort(root, app.Name())
		copies, _ := os.ReadDir(filepath.Join(dir, app.Name()))
		for _, c := range copies {
			if !c.IsDir() {
				continue
			}
			at := filepath.Join(dir, app.Name(), c.Name())
			a := Aside{App: app.Name(), Name: name(app.Name()), ID: c.Name(), Needed: needed, Size: folderSize(at)}
			if rec, err := loadCopy(at); err == nil && !rec.When.IsZero() {
				a.When, a.Versioned = rec.When, rec.ImageID != ""
			} else if len(c.Name()) >= len(CopyStamp) {
				a.When, _ = time.ParseInLocation(CopyStamp, c.Name()[:len(CopyStamp)], time.Local)
			}
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b Aside) int {
		return cmp.Or(b.When.Compare(a.When), cmp.Compare(a.App, b.App), cmp.Compare(b.ID, a.ID))
	})
	return out
}

// folderSize is what a folder's files take; what can't be read counts as nothing.
func folderSize(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // counted as nothing
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
