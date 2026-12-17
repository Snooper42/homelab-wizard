package links

// The weekly check of Decypharr's links, the homelab's own rather than
// Decypharr's repair: Decypharr v2.7 loads TorBox's list once per start and
// counts anything missing from it as gone, so it would wrongly flag every
// release added since it started, and every one of them if TorBox ever
// answered with an empty list (pkg/debrid/providers/torbox CheckFile).
//
// Here TorBox's list is read fresh each run (bypass_cache), and a release
// counts as gone only when TorBox lists the account's releases yet not that
// one, or lists it as no longer there. The guard: nothing is fetched again
// when TorBox lists nothing, or when more look gone than an outage would
// explain (Guard); and never more than Max in one run. Fetching again is
// Decypharr's own (POST /api/arr/reacquire): the app deletes the link,
// blocklists the release and searches for another. Connect apps keeps the
// apps from unmonitoring what they delete.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// TorBoxAPI is TorBox's API (Decypharr's own Host for it).
const TorBoxAPI = "https://api.torbox.app/v1"

// Max is the most releases one check has fetched again.
const Max = 5

// Report is the last check, kept in CheckPath and shown on Decypharr's page.
type Report struct {
	CheckedAt time.Time `json:"checkedAt"`
	Links     int       `json:"links"`     // releases Decypharr keeps
	Playing   int       `json:"playing"`   // TorBox still has them
	Broken    int       `json:"broken"`    // TorBox no longer has them
	Refetched int       `json:"refetched"` // asked to be fetched again this run
	// Held says why none was fetched again (the guard), in words; "" when
	// nothing held it back.
	Held string `json:"held,omitempty"`
}

// CheckPath is where the last check is kept.
func CheckPath(root string) string { return filepath.Join(root, "data", "links-check.json") }

// LoadReport reads the last check; none yet is nil.
func LoadReport(path string) *Report {
	data, err := lockedfile.Read(path)
	if err != nil {
		return nil
	}
	var r Report
	if json.Unmarshal(data, &r) != nil || r.CheckedAt.IsZero() {
		return nil
	}
	return &r
}

// SaveReport keeps the check, replaced whole.
func SaveReport(path string, r Report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(r, "", "  ")
	return lockedfile.Write(path, data, 0o600)
}

// Checker asks Decypharr and TorBox. Neither key leaves the requests.
type Checker struct {
	HTTP      *http.Client
	Decypharr string // its address from this machine
	Token     string // DECYPHARR_API_TOKEN
	TorBox    string // TorBoxAPI, or a test's
	TorBoxKey string // TORBOX_API_KEY
	Max       int    // 0 is Max
	Now       func() time.Time
}

type entry struct {
	InfoHash   string `json:"info_hash"`
	Name       string `json:"name"`
	Protocol   string `json:"protocol"`
	IsComplete bool   `json:"is_complete"`
	Files      map[string]struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	} `json:"files"`
}

// Guard is how many releases may look gone at once before the check holds
// back, taking it for TorBox being in trouble: a tenth of them, and at
// least five.
func Guard(links int) int { return max(5, links/10) }

// Check compares Decypharr's releases with TorBox's list; with apply, it
// has Decypharr fetch again up to Max of those TorBox no longer has.
func (c Checker) Check(ctx context.Context, apply bool) (Report, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	r := Report{CheckedAt: now()}
	if c.Token == "" {
		return r, ErrNoToken
	}
	if c.TorBoxKey == "" {
		return r, errors.New("no TorBox key in Sign-in details")
	}
	entries, err := c.entries(ctx)
	if err != nil {
		return r, err
	}
	have, err := c.torbox(ctx)
	if err != nil {
		return r, err
	}
	var gone []entry
	for _, e := range entries {
		r.Links++
		if present, ok := have[strings.ToLower(e.InfoHash)]; ok && present {
			r.Playing++
			continue
		}
		gone = append(gone, e)
	}
	r.Broken = len(gone)
	switch {
	case r.Broken == 0:
		return r, nil
	case len(have) == 0:
		r.Held = "TorBox listed nothing"
		return r, nil
	case r.Broken > Guard(r.Links):
		r.Held = fmt.Sprintf("%d at once: TorBox may be in trouble", r.Broken)
		return r, nil
	case !apply:
		return r, nil
	}
	limit := c.Max
	if limit <= 0 {
		limit = Max
	}
	sort.Slice(gone, func(i, j int) bool { return gone[i].Name < gone[j].Name })
	for _, e := range gone {
		if r.Refetched >= limit {
			break
		}
		asked := false
		names := make([]string, 0, len(e.Files))
		for name := range e.Files {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			f := e.Files[name]
			if f.Deleted || f.ID == "" {
				continue
			}
			body := map[string]string{"entryId": e.InfoHash, "fileId": f.ID, "cause": "repair"}
			if err := c.decypharr(ctx, http.MethodPost, "/api/arr/reacquire", body, nil); err == nil {
				asked = true
			}
		}
		if asked {
			r.Refetched++
		}
	}
	return r, nil
}

// entries are Decypharr's finished torrent releases, a hundred a page.
func (c Checker) entries(ctx context.Context) ([]entry, error) {
	var out []entry
	for page := 1; page <= 1000; page++ {
		var res struct {
			Torrents []entry `json:"torrents"`
			Total    int     `json:"total"`
		}
		if err := c.decypharr(ctx, http.MethodGet, fmt.Sprintf("/api/torrents?limit=100&page=%d", page), nil, &res); err != nil {
			return nil, err
		}
		for _, e := range res.Torrents {
			if e.IsComplete && e.InfoHash != "" && (e.Protocol == "" || e.Protocol == "torrent") {
				out = append(out, e)
			}
		}
		if len(res.Torrents) == 0 || page*100 >= res.Total {
			break
		}
	}
	return out, nil
}

// torbox is TorBox's list, fresh: each release's hash, and whether TorBox
// still has its files.
func (c Checker) torbox(ctx context.Context) (map[string]bool, error) {
	base := c.TorBox
	if base == "" {
		base = TorBoxAPI
	}
	have := map[string]bool{}
	for offset := 0; offset < 1_000_000; {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/torrents/mylist?bypass_cache=true&offset=%d", strings.TrimRight(base, "/"), offset), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.TorBoxKey)
		var res struct {
			Success bool `json:"success"`
			Data    []struct {
				Hash            string `json:"hash"`
				DownloadPresent bool   `json:"download_present"`
			} `json:"data"`
		}
		if err := c.do(req, "TorBox", &res); err != nil {
			return nil, err
		}
		if !res.Success {
			return nil, errors.New("TorBox didn't list the releases")
		}
		if len(res.Data) == 0 {
			break
		}
		for _, t := range res.Data {
			have[strings.ToLower(t.Hash)] = t.DownloadPresent
		}
		offset += len(res.Data)
	}
	return have, nil
}

func (c Checker) decypharr(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		rd = strings.NewReader(string(data))
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Decypharr, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.do(req, "Decypharr", out)
}

// do sends req and decodes the answer, saying who failed in words and never
// what was sent.
func (c Checker) do(req *http.Request, who string, out any) error {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	resp, err := client.Do(req) // #nosec G704 -- the address is the homelab's own Decypharr (its compose port) or TorBox's API (TorBoxAPI), never one a request brought
	if err != nil {
		return fmt.Errorf("%s isn't answering", who)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%s turned down its key in Sign-in details", who)
	case resp.StatusCode/100 != 2:
		return fmt.Errorf("%s answered %s", who, resp.Status)
	case out == nil:
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s's answer wasn't readable", who)
	}
	return nil
}
