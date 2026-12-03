package wiring

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// ImportMinimumKey is the setting for the free space Sonarr, Radarr and
// Lidarr keep on the drive: they refuse an import that would leave less
// (Settings › Media Management › Minimum Free Space), so downloads stop
// before the media drive fills.
const ImportMinimumKey = "IMPORT_MIN_FREE_GB"

// importMinimumDefault is the minimum in GB when the setting is empty.
const importMinimumDefault = 50

// ImportMinimumGB is the minimum free space in GB that wiring sets: 50
// unless IMPORT_MIN_FREE_GB says otherwise; 0 leaves each app's own.
// A value that is not a whole number of GB is the default.
func ImportMinimumGB(env map[string]string) int {
	n, err := strconv.Atoi(strings.TrimSpace(env[ImportMinimumKey]))
	if err != nil || n < 0 {
		return importMinimumDefault
	}
	return n
}

// importMinimum sets the app's minimum free space when importing, in MB as
// its API keeps it (config/mediamanagement, read from the running apps:
// minimumFreeSpaceWhenImporting, 100 out of the box), leaving the rest of
// Media Management as it is.
func (w *Wirer) importMinimum(ctx context.Context, id string) (string, string, error) {
	key, err := w.ready(ctx, id)
	if err != nil {
		return "", "", err
	}
	var cfg resource
	if err := w.call(ctx, id, key, http.MethodGet, "config/mediamanagement", nil, &cfg); err != nil {
		return "", "", err
	}
	if cfg == nil || cfg["id"] == nil {
		return "", "", fmt.Errorf("%s gave no Media Management settings", w.name(id))
	}
	want := ImportMinimumGB(w.Env) * 1024
	if fmt.Sprint(cfg["minimumFreeSpaceWhenImporting"]) == strconv.Itoa(want) {
		return "already", "", nil
	}
	cfg["minimumFreeSpaceWhenImporting"] = want
	if err := w.call(ctx, id, key, http.MethodPut, "config/mediamanagement/"+fmt.Sprint(cfg["id"]), cfg, nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}
