package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// measuring keeps it to one walk of the drives at a time.
var measuring sync.Mutex

// MeasureStorage measures the libraries and the photos, downloads and
// backups folders now (Settings › Storage's Measure now, in the app and on
// the web page), with the apps' folders as the last backup measured them,
// and keeps the reading. It only reads the drives; asked again while one
// walk runs, it waits for that one and measures nothing more.
func MeasureStorage(root string) error {
	if !IsRoot(root) {
		return errors.New("no homelab folder")
	}
	if !measuring.TryLock() {
		measuring.Lock()
		measuring.Unlock() //nolint:staticcheck // only waiting for the walk that runs
		return nil
	}
	defer measuring.Unlock()
	home, _ := os.UserHomeDir()
	path := diskspace.GrowthPath(root)
	var ms []diskspace.Measure
	if rs := diskspace.LoadGrowth(path); len(rs) > 0 {
		for _, m := range rs[len(rs)-1].Measures {
			if m.Kind == "app" || (m.Kind == "" && strings.HasPrefix(m.Path, appdata.Dir(root)+string(filepath.Separator))) {
				ms = append(ms, m)
			}
		}
	}
	ms = append(ms, diskspace.Folders(Env(root), root, home, time.Now(), true)...)
	return diskspace.RecordGrowth(path, time.Now(), ms)
}
