package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

// ErrNightGone means Duplicati doesn't have the night asked for: its own
// clean-up removes old ones.
var ErrNightGone = errors.New("that night's backup is no longer there")

// Nights is when each version the job named job keeps was made, newest first.
func (c *Client) Nights(ctx context.Context, job string) ([]time.Time, error) {
	id, err := c.jobID(ctx, job)
	if err != nil {
		return nil, err
	}
	kept, err := c.nights(ctx, id)
	if err != nil {
		return nil, err
	}
	var all []time.Time
	for _, n := range kept {
		all = append(all, n.at)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].After(all[j]) })
	return all, nil
}

// night is one version: when it was made, and that in Duplicati's own words.
type night struct {
	at   time.Time
	says string
}

func (c *Client) nights(ctx context.Context, id string) ([]night, error) {
	var sets []struct{ Time string }
	if err := c.call(ctx, http.MethodGet, "/api/v1/backup/"+id+"/filesets", nil, &sets); err != nil {
		return nil, err
	}
	var kept []night
	for _, s := range sets {
		if at, err := time.Parse(time.RFC3339, s.Time); err == nil {
			kept = append(kept, night{at, s.Time})
		}
	}
	return kept, nil
}

// RestoreNight is Restore from the version made at exactly at, one of
// Nights'. Any other time is refused: Duplicati restores the newest version
// for a time before its first, the one before for a time between two, and
// says it completed (seen on 2.4.1.1). So it is looked up again afterwards
// too, in case the clean-up removed it meanwhile; what was restored can't be
// trusted then.
func (c *Client) RestoreNight(ctx context.Context, job string, at time.Time, paths []string, restorePath string, wait time.Duration) error {
	id, err := c.jobID(ctx, job)
	if err != nil {
		return err
	}
	when, err := c.find(ctx, id, at)
	if err != nil {
		return err
	}
	if err := c.restore(ctx, id, when, paths, restorePath, true, wait); err != nil {
		return err
	}
	_, err = c.find(ctx, id, at)
	return err
}

// find is the version made at at, in Duplicati's own words.
func (c *Client) find(ctx context.Context, id string, at time.Time) (string, error) {
	kept, err := c.nights(ctx, id)
	if err != nil {
		return "", err
	}
	for _, n := range kept {
		if n.at.Equal(at) {
			return n.says, nil
		}
	}
	return "", ErrNightGone
}

// Held is one thing a night holds, at its path as Duplicati sees it.
type Held struct {
	Path string // a folder's ends in /
	Size int64  // a file's
	Dir  bool
	Link bool
}

// heldPage is how many entries Held asks for at a time.
var heldPage = 1000

// Held is everything in folder (/source/appdata/memos/), at any depth, in
// the version of the job named job made at exactly at; nothing when that
// version has no such folder. It is what a restore is held against: Duplicati
// says it completed for one that left links out (seen on 2.4.1.1).
func (c *Client) Held(ctx context.Context, job string, at time.Time, folder string) ([]Held, error) {
	id, err := c.jobID(ctx, job)
	if err != nil {
		return nil, err
	}
	when, err := c.find(ctx, id, at)
	if err != nil {
		return nil, err
	}
	var all []Held
	for folders := []string{folder}; len(folders) > 0; folders = folders[1:] {
		for page, pages := 0, 1; page < pages; page++ {
			body, _ := json.Marshal(map[string]any{"BackupId": id, "Time": when, "Paths": []string{folders[0]}, "PageSize": heldPage, "Page": page})
			var got struct {
				Success  bool
				Error    string
				PageInfo struct{ Pages int }
				Data     []struct {
					Path                   string
					Size                   int64
					IsDirectory, IsSymlink bool
				}
			}
			if err := c.call(ctx, http.MethodPost, "/api/v2/backup/list-folder", body, &got); err != nil {
				return nil, err
			}
			if !got.Success {
				return nil, fmt.Errorf("listing %s: %s", folders[0], got.Error)
			}
			if page == 0 {
				pages = got.PageInfo.Pages // only the first page says
			}
			for _, e := range got.Data {
				all = append(all, Held{Path: e.Path, Size: max(e.Size, 0), Dir: e.IsDirectory, Link: e.IsSymlink})
				if e.IsDirectory {
					folders = append(folders, e.Path)
				}
			}
		}
	}
	return all, nil
}
