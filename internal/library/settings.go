// Library's settings, kept in .env: the watched folders and when they're filed, Tdarr's pace, and where the
// libraries live.

package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// inboxWhens are TIDY_INBOX_WHEN's choices; arrive when unset.
var inboxWhens = []string{"arrive", "daily", "manual"}

func inboxWhen(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if slices.Contains(inboxWhens, v) {
		return v
	}
	return "arrive"
}

// SetInbox keeps the folders Tidy Up watches and when it files what's
// in them (the Inbox card's Add, Remove, and when), in .env.
func SetInbox(folders []string, when string, save Save) error {
	var keep []string
	for _, f := range folders {
		if f = strings.TrimSpace(f); f != "" && !slices.Contains(keep, f) {
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		return errors.New("keep at least one folder for Library to watch")
	}
	if !slices.Contains(inboxWhens, when) {
		return fmt.Errorf("when is arrive, daily, or manual, not %q", when)
	}
	return save(map[string]string{"TIDY_INBOX_FOLDERS": strings.Join(keep, ";"), "TIDY_INBOX_WHEN": when})
}

// SetPace keeps how fast Tdarr shrinks films and episodes (the
// Shrinking card's Gentle or Fast: TIDY_TDARR_PACE). Library's next look at
// Tdarr, within minutes while anything is with it, sets its nodes to it.
func SetPace(pace string, save Save) error {
	if !slices.Contains(media.TdarrPaces, pace) {
		return fmt.Errorf("the pace is gentle or fast, not %q", pace)
	}
	return save(map[string]string{"TIDY_TDARR_PACE": pace})
}

// SetMediaRoot keeps where the libraries live (MEDIA_ROOT in .env),
// making the folder when its drive is there. The apps that read the
// libraries run on the old folder until they're recreated: the screen
// runs homelab fix next, which lists them and asks first.
//
// From a drive that isn't here, the downloads on it follow; the photos only when that drive
// never was, so Immich never starts on an empty folder beside photos that are only away.
func SetMediaRoot(homelab, root string, save Save) error {
	root = strings.TrimSpace(root)
	if !filepath.IsAbs(root) {
		return errors.New("choose a folder or a drive")
	}
	root = filepath.Clean(root)
	if _, err := os.Stat(filepath.Dir(root)); err != nil {
		return fmt.Errorf("%s isn't there: plug in its drive", filepath.Dir(root))
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	to := map[string]string{"MEDIA_ROOT": root}
	env := core.Env(homelab)
	home, _ := os.UserHomeDir()
	old := mediaRoot(env, home)
	if diskspace.MissingDrive([]string{old}) != "" {
		move := []string{"DOWNLOADS_ROOT"}
		if neverHere(old, media.LoadRecord(homelab), media.LoadSizes(home)) {
			move = append(move, "IMMICH_UPLOAD_LOCATION")
		}
		for _, k := range move {
			at := strings.TrimSpace(env[k])
			if at == "" || !under(at, old) {
				continue
			}
			rel, err := filepath.Rel(filepath.Clean(old), filepath.Clean(at))
			if err != nil {
				return err
			}
			to[k] = filepath.Join(root, rel)
			if err := os.MkdirAll(to[k], 0o755); err != nil {
				return err
			}
		}
	}
	return save(to)
}
