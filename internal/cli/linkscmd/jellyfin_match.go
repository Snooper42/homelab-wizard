package linkscmd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Jellyfin names a film or show by its folder's name, and takes another one with a like name at times. Radarr and
// Sonarr know which was asked for.
const (
	matchEvery = 10 * time.Minute
	matchMost  = 3 // a look: each has Jellyfin fetch a title's details again
)

// matches is what Jellyfin has under another name, kept between rounds.
type matches struct {
	Looked time.Time
	Wrong  map[string]wrongMatch // by the title's folder
}

type wrongMatch struct {
	Since time.Time
	Fixed bool // once only: a match someone picks in Jellyfin after that stays
}

func loadMatches(path string) matches {
	var m matches
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &m) // unreadable: looked at anew
	}
	if m.Wrong == nil {
		m.Wrong = map[string]wrongMatch{}
	}
	return m
}

func (m matches) due(now time.Time) bool {
	gap := now.Sub(m.Looked)
	return gap < 0 || gap >= matchEvery
}

type jellyfinTitle struct {
	ID          string
	Path        string
	ProviderIDs map[string]string
	LockData    bool
}

// another is whether Jellyfin has a title as something else, or as nothing: no number of the two agrees, and one
// that both have differs.
func (t jellyfinTitle) another(ids map[string]string) bool {
	known, differs := false, false
	for k, v := range t.ProviderIDs {
		for name, want := range ids {
			if v == "" || !strings.EqualFold(k, name) {
				continue
			}
			if v == want {
				return false
			}
			differs = true
		}
		known = known || v != ""
	}
	return differs || !known
}

// match gives Jellyfin the right title for each it has had wrong since the last look: one just added is still being
// looked up. One locked in Jellyfin is left alone.
func (j jellyfin) match(ctx context.Context, path string, m matches, all []wiring.LibraryTitle, now time.Time) error {
	var have struct{ Items []jellyfinTitle }
	if err := j.call(ctx, http.MethodGet, "/Items?Recursive=true&IncludeItemTypes=Movie,Series&Fields=Path,ProviderIds,Settings", nil, &have); err != nil {
		return err
	}
	at := map[string]jellyfinTitle{}
	for _, t := range have.Items {
		at[t.Path] = t
	}
	m.Looked = now
	var fix []func() error
	for _, t := range all {
		var its jellyfinTitle
		for _, p := range t.Paths {
			if x, ok := at[p]; ok && p != "" {
				its = x
			}
		}
		was, seen := m.Wrong[t.Paths[0]]
		switch {
		case its.ID == "" || was.Fixed:
		case its.LockData || !its.another(t.IDs):
			delete(m.Wrong, t.Paths[0])
		case !seen:
			m.Wrong[t.Paths[0]] = wrongMatch{Since: now}
		case len(fix) < matchMost:
			m.Wrong[t.Paths[0]] = wrongMatch{Since: was.Since, Fixed: true}
			fix = append(fix, func() error {
				return j.call(ctx, http.MethodPost, "/Items/RemoteSearch/Apply/"+its.ID+"?replaceAllImages=true", map[string]any{"Name": t.Name, "ProviderIds": t.IDs}, nil)
			})
		}
	}
	data, _ := json.Marshal(m)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), lockedfile.Write(path, data, 0o600)); err != nil {
		return err // not kept, it would be done again and again
	}
	var err error
	for _, f := range fix {
		err = errors.Join(err, f())
	}
	return err
}
