package linkscmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Jellyfin looks at what it was told of only after a quiet minute, and everything new starts that minute again. While
// many requests arrive it would never look, so then its own library scan is started.
const (
	quietMinute = 90 * time.Second // told again sooner than this, it hasn't looked yet
	heldOffMost = 2 * time.Minute
)

// told is how long Jellyfin has been told of new things without a quiet minute, kept between rounds.
type told struct{ Since, Last time.Time }

func (t *told) add(now time.Time) {
	if gap := now.Sub(t.Last); gap < 0 || gap >= quietMinute {
		t.Since = now
	}
	t.Last = now
}

func (t told) heldOff() bool { return t.Last.Sub(t.Since) >= heldOffMost }

type jellyfin struct{ port, key string }

func (j jellyfin) call(ctx context.Context, method, path string, send, into any) error {
	var body io.Reader
	if send != nil {
		b, err := json.Marshal(send)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	port := j.port
	if port == "" {
		port = "8096"
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost:"+port+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+j.key+`"`)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return errors.New("Jellyfin isn't answering: it shows what's new after its next scan")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return errors.New("Jellyfin answered " + resp.Status + ": it shows what's new after its next scan")
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(into)
}

// lookIfHeldOff notes that Jellyfin was told now, and starts its scan once it has been held off too long.
func (j jellyfin) lookIfHeldOff(ctx context.Context, path string, now time.Time) error {
	var t told
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &t) // unreadable: counted from now
	}
	t.add(now)
	var err error
	if t.heldOff() {
		var started bool
		if started, err = j.scan(ctx); started {
			t.Since = now
		}
	}
	data, _ := json.Marshal(t)
	err = errors.Join(err, os.MkdirAll(filepath.Dir(path), 0o755))
	return errors.Join(err, lockedfile.Write(path, data, 0o600))
}

// scan starts Jellyfin's library scan; false when one is running, or when a library folder is empty or away: a scan
// would take its titles out.
func (j jellyfin) scan(ctx context.Context) (bool, error) {
	var tasks []struct{ ID, Key, State string }
	if err := j.call(ctx, http.MethodGet, "/ScheduledTasks", nil, &tasks); err != nil {
		return false, err
	}
	id := ""
	for _, t := range tasks {
		if t.Key == "RefreshLibrary" && t.State == "Idle" {
			id = t.ID
		}
	}
	if id == "" {
		return false, nil
	}
	var libraries []struct{ Locations []string }
	if err := j.call(ctx, http.MethodGet, "/Library/VirtualFolders", nil, &libraries); err != nil {
		return false, err
	}
	for _, l := range libraries {
		for _, folder := range l.Locations {
			if !holdsSomething(folder) {
				return false, nil
			}
		}
	}
	if err := j.call(ctx, http.MethodPost, "/ScheduledTasks/Running/"+id, nil, nil); err != nil {
		return false, err
	}
	return true, nil
}

func holdsSomething(folder string) bool {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return true
		}
	}
	return false
}
