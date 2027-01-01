package imagecheck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

const (
	again  = 20 * time.Hour // the list is made once a day
	failed = time.Hour      // and asked for again this long after no answer
	wait   = 15 * time.Second
)

// record is data/image-check.json: the last good list as published, and when to ask for the next.
type record struct {
	Asked time.Time       `json:"asked"`
	Next  time.Time       `json:"next"`
	List  json.RawMessage `json:"list,omitempty"`
}

func path(root string) string { return filepath.Join(root, "data", "image-check.json") }

// Keep is the list, fetched (selfupdate.ImageCheck, which proves it) when it is time. With no answer, or one this app
// can't read, the last good one stays; Of stops believing it once it is old. ok is false when there is none.
func Keep(ctx context.Context, root string, now time.Time, fetch func(context.Context) ([]byte, error)) (l List, ok bool) {
	var r record
	if data, err := lockedfile.Read(path(root)); err == nil {
		_ = json.Unmarshal(data, &r)
	}
	if r.Asked.IsZero() || !now.Before(r.Next) || now.Before(r.Asked) {
		// Kept before it asks: with nowhere to keep it, every look would ask again.
		r.Asked, r.Next = now, now.Add(failed)
		if r.save(root) == nil {
			ctx, cancel := context.WithTimeout(ctx, wait)
			defer cancel()
			if data, err := fetch(ctx); err == nil {
				if _, err := Parse(data); err == nil {
					r.List, r.Next = data, now.Add(again)
					_ = r.save(root)
				}
			}
		}
	}
	l, err := Parse(r.List)
	return l, err == nil
}

func (r record) save(root string) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path(root)), 0o755); err != nil {
		return err
	}
	return lockedfile.Write(path(root), append(data, '\n'), 0o600)
}
