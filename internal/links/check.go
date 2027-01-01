package links

// The weekly check of Decypharr's links, the homelab's own rather than
// Decypharr's repair: Decypharr v2.7 loads TorBox's list once per start and
// counts anything missing from it as gone, so it would wrongly flag every
// release added since it started, and every one of them if TorBox ever
// answered with an empty list (pkg/debrid/providers/torbox CheckFile).
//
// The links checked are the library's own: each .strm file in Sonarr's and
// Radarr's folders (Library), with the release it plays (the infohash in its
// /stream/ address). Decypharr's own list keeps only what it hasn't let go
// (on the owner's Mac, 1 release against 1,481 links), so it can't be the
// list. TorBox's list is read fresh each run (bypass_cache), and a link
// counts as broken only when TorBox lists the account's releases yet not
// its release, or lists it as no longer there. The guard: nothing is
// fetched again when TorBox lists nothing, or when more look gone than an
// outage would explain (Guard); and never more than Max releases in one
// run. Fetching again is the apps' (Refetch): the link deleted, the episode
// or film searched again; Connect apps keeps them from unmonitoring it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
	Links     int       `json:"links"`     // the library's link files
	Playing   int       `json:"playing"`   // TorBox still has them
	Broken    int       `json:"broken"`    // TorBox no longer has them
	Refetched int       `json:"refetched"` // asked to be fetched again this run
	// Held says why none was fetched again (the guard), in words; "" when
	// nothing held it back.
	Held string `json:"held,omitempty"`
	// Gone is the paths of the links TorBox no longer has, when they are
	// left to homelab links best to renew (Checker.Renew).
	Gone []string `json:"gone,omitempty"`
}

// Renewing is whether the links gone at this check are being renewed
// still: homelab links best sends up to renewAnHour an hour, so that many
// hours, and one more. What it couldn't find by then is broken again.
func (r *Report) Renewing(now time.Time) bool {
	if r == nil || len(r.Gone) == 0 {
		return false
	}
	need := time.Hour + time.Duration(len(r.Gone))*time.Hour/renewAnHour
	return now.Before(r.CheckedAt.Add(min(need, 23*time.Hour)))
}

// renewAnHour is how many releases homelab links best sends in an hour for
// the library (wiring's betterAnHour).
const renewAnHour = 30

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

// LinkFile is one link in the library: its path as Sonarr or Radarr knows
// it (/tv/…, /movies/…) and the release it plays.
type LinkFile struct {
	Path string
	Hash string // lower case
	Name string // the file's, in the release
}

// Checker asks TorBox about the library's links. Its key never leaves the
// request.
type Checker struct {
	HTTP      *http.Client
	Library   []LinkFile // the library's links (ReadLibrary)
	TorBox    string     // TorBoxAPI, or a test's
	TorBoxKey string     // TORBOX_API_KEY
	// Refetch has the apps delete these links and search again; it says
	// how many it asked for. Nil fetches none again.
	Refetch func(ctx context.Context, files []LinkFile) (int, error)
	Max     int // releases; 0 is Max
	// Renew leaves every link gone to homelab links best (Report.Gone),
	// which swaps each only once another plays: nothing is deleted, so no
	// guard on how many, only on TorBox listing nothing.
	Renew bool
	Now   func() time.Time
}

// Guard is how many releases may look gone at once before the check holds
// back, taking it for TorBox being in trouble: a tenth of them, and at
// least five.
func Guard(links int) int { return max(5, links/10) }

// Check compares the library's links with TorBox's list; with apply, it
// has the apps fetch again the links of up to Max releases TorBox no longer
// has. Links counts link files (a season pack's episodes each count).
func (c Checker) Check(ctx context.Context, apply bool) (Report, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	r := Report{CheckedAt: now()}
	if c.TorBoxKey == "" {
		return r, errors.New("no TorBox key in Sign-in details")
	}
	have, err := c.torbox(ctx)
	if err != nil {
		return r, err
	}
	gone := map[string][]LinkFile{}
	for _, f := range c.Library {
		r.Links++
		if present, ok := have[f.Hash]; ok && present {
			r.Playing++
			continue
		}
		gone[f.Hash] = append(gone[f.Hash], f)
	}
	r.Broken = r.Links - r.Playing
	switch {
	case r.Broken == 0:
		return r, nil
	case len(have) == 0:
		r.Held = "TorBox listed nothing"
		return r, nil
	case c.Renew:
		for _, files := range gone {
			for _, f := range files {
				r.Gone = append(r.Gone, f.Path)
			}
		}
		sort.Strings(r.Gone)
		return r, nil
	case r.Broken > Guard(r.Links):
		r.Held = fmt.Sprintf("%d at once: TorBox may be in trouble", r.Broken)
		return r, nil
	case !apply || c.Refetch == nil:
		return r, nil
	}
	limit := c.Max
	if limit <= 0 {
		limit = Max
	}
	hashes := make([]string, 0, len(gone))
	for h := range gone {
		hashes = append(hashes, h)
	}
	sort.Strings(hashes)
	var files []LinkFile
	for i, h := range hashes {
		if i >= limit {
			break
		}
		files = append(files, gone[h]...)
	}
	n, err := c.Refetch(ctx, files)
	r.Refetched = n
	return r, err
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

// ErrKey is an answer that turned the key down.
var ErrKey = errors.New("the key was turned down")

type refused string

func (r refused) Error() string        { return string(r) + " turned down its key in Sign-in details" }
func (r refused) Is(target error) bool { return target == ErrKey }

// do sends req and decodes the answer, saying who failed in words and never
// what was sent.
func (c Checker) do(req *http.Request, who string, out any) error {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	resp, err := client.Do(req) // #nosec G704 -- the address is TorBox's API (TorBoxAPI), never one a request brought
	if err != nil {
		return fmt.Errorf("%s isn't answering", who)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return refused(who)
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

// streamRe is a link's /stream/<infohash>/ address (Decypharr's strm
// package: /stream/{infohash}/{fileID}/{name}?s=…).
var streamRe = regexp.MustCompile(`/stream/([0-9a-fA-F]{32,64})/`)

// ParseLibrary reads ReadLibraryScript's output, a link a line ("<path>\t
// <its first line>"), into the library's links; a line that isn't a
// Decypharr link (another .strm, a file macOS left) is passed over. The
// links' addresses are read here and kept nowhere.
func ParseLibrary(out []byte) []LinkFile {
	var files []LinkFile
	for _, line := range strings.Split(string(out), "\n") {
		p, body, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(filepath.Base(p), "._") {
			continue
		}
		if m := streamRe.FindStringSubmatch(body); m != nil {
			f := LinkFile{Path: p, Hash: strings.ToLower(m[1])}
			if u, err := url.Parse(strings.TrimSpace(body)); err == nil {
				f.Name = path.Base(u.Path)
			}
			files = append(files, f)
		}
	}
	return files
}

// ReadLibraryScript prints each .strm file's path and first line, under
// the folders given (the library's, mounted read-only in a throwaway
// container: macOS keeps the homelab's own jobs off an external drive, not
// Docker), passing over the ._ files macOS leaves, and a path that would
// read as more than one line.
const ReadLibraryScript = `find "$@" -type f -name '*.strm' ! -name '._*' ! -path '*
*' ! -path '*	*' -exec awk 'FNR==1{print FILENAME "\t" $0}' {} +`
