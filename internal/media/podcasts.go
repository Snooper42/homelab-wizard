package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Podcasts: keeps Audiobookshelf's podcasts getting their new episodes, untouched, for weeks.
//
// Audiobookshelf 2.38's own check (PodcastManager.runEpisodeCheck, read from its code and proven on a running copy,
// Dec 3, 2026) looks only for episodes dated after the newest one it holds, and takes at most 3
// (maxNewEpisodesToDownload) a check. So these never come: the rest of a burst of more than 3, an episode dated
// before the newest held (back-dated, or added to the feed late), one with no date, one whose download failed once a
// newer one landed, and those out while the feed failed on a podcast with nothing yet. After 24 failed checks in a
// row it turns the podcast's auto-download off for good.
//
// Library reads the feed through Audiobookshelf (its own parser, from where it fetches), asks it to download each
// episode the podcast should have and hasn't, and turns auto-download back on where Audiobookshelf turned it off
// because the feed failed. "Should have": out since the podcast was added, and since Library first looked, or in the
// two weeks before that look (an episode someone removed before then isn't brought back), never one it once held
// (removed since, by a person or by the podcast's keep-the-newest limit).

const (
	podFirstLookBack = 14 * 24 * time.Hour // at the first look, the gaps of the last two weeks are filled
	podRetryAfter    = time.Hour           // an episode asked for is asked again an hour later, if it still isn't there
	podTries         = 3                   // then it "won't download", asked again once a day
	podDaily         = 24 * time.Hour
	podFeedDown      = 6 * time.Hour  // a feed failing this long is said
	podPutBackWithin = 48 * time.Hour // auto-download off within two days of a failed feed: Audiobookshelf's doing
	podMaxAsk        = 10             // episodes asked for, a podcast, a run
	podMaxAnswer     = 64 << 20       // the most any answer is read to
	podPage          = 100            // podcasts a page of Audiobookshelf's list
)

// podNow is the clock; tests replace it.
var podNow = time.Now

// podTry is how often an episode was asked for, and when last.
type podTry struct {
	N  int     `json:"n"`
	At float64 `json:"at"`
}

// podState is what Library remembers of one podcast (~/.homelab-media/podcasts.json, times in seconds).
type podState struct {
	Title         string            `json:"title,omitempty"`
	First         *float64          `json:"first,omitempty"`
	Had           []string          `json:"had"`
	FeedFailedAt  float64           `json:"feed_failed_at,omitempty"`
	FeedDownSince *float64          `json:"feed_down_since,omitempty"`
	Auto          bool              `json:"auto"`
	Undated       []string          `json:"undated,omitempty"`
	Tries         map[string]podTry `json:"tries,omitempty"`
}

type podRecord struct {
	Podcasts map[string]*podState `json:"podcasts"`
	At       float64              `json:"at,omitempty"`
}

// podEpisode is an episode, in a feed or held: Audiobookshelf matches one to the other by its guid or its file's address.
type podEpisode struct {
	Title     string `json:"title"`
	GUID      string `json:"guid"`
	Enclosure struct {
		URL string `json:"url"`
	} `json:"enclosure"`
	PublishedAt float64 `json:"publishedAt"` // milliseconds; 0 for none
	raw         json.RawMessage
}

// UnmarshalJSON keeps the episode as it came: it goes back to Audiobookshelf whole.
func (e *podEpisode) UnmarshalJSON(data []byte) error {
	type plain podEpisode
	if err := json.Unmarshal(data, (*plain)(e)); err != nil {
		return err
	}
	e.raw = bytes.Clone(data)
	return nil
}

func (e podEpisode) MarshalJSON() ([]byte, error) { return e.raw, nil }

func (e podEpisode) keys() []string {
	var out []string
	for _, k := range []string{e.GUID, e.Enclosure.URL} {
		if k != "" {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

type podItem struct {
	RelPath string  `json:"relPath"`
	AddedAt float64 `json:"addedAt"`
	Media   struct {
		Metadata struct {
			Title   string `json:"title"`
			FeedURL string `json:"feedUrl"`
		} `json:"metadata"`
		Auto     bool         `json:"autoDownloadEpisodes"`
		Keep     int          `json:"maxEpisodesToKeep"`
		Episodes []podEpisode `json:"episodes"`
	} `json:"media"`
}

// podShelf is Audiobookshelf's API, as read from 2.38. Its key goes in a header, never in an error.
type podShelf struct {
	base, key string
	client    *http.Client
}

func newPodShelf(base, key string) podShelf {
	return podShelf{base: strings.TrimRight(base, "/"), key: key, client: &http.Client{Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Audiobookshelf's key stays with it: sent elsewhere, the answer isn't its own.
			if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
				return errors.New("it sends elsewhere")
			}
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return nil
		}}}
}

// call asks for path and reads the answer into out (nil: whatever it says).
func (s podShelf) call(ctx context.Context, method, path string, body, out any) error {
	where, _, _ := strings.Cut(s.base+path, "?")
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := s.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("can't reach %s (%w)", where, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("%s %s answered %d", method, where, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, podMaxAnswer+1))
	if err != nil {
		return fmt.Errorf("can't reach %s (%w)", where, err)
	}
	if len(data) > podMaxAnswer {
		return fmt.Errorf("%s %s answered too large a reply (over %d MB)", method, where, podMaxAnswer>>20)
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s %s answered something else than expected", method, where)
	}
	return nil
}

// podcasts are the ids of every podcast, in each podcast library.
func (s podShelf) podcasts(ctx context.Context) ([]string, error) {
	var libs struct {
		Libraries []struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
		} `json:"libraries"`
	}
	if err := s.call(ctx, http.MethodGet, "/api/libraries", nil, &libs); err != nil {
		return nil, err
	}
	var out []string
	for _, lib := range libs.Libraries {
		if lib.MediaType != "podcast" {
			continue
		}
		for page := 0; ; page++ {
			var r struct {
				Results []struct {
					ID string `json:"id"`
				} `json:"results"`
			}
			if err := s.call(ctx, http.MethodGet, fmt.Sprintf("/api/libraries/%s/items?limit=%d&page=%d", url.PathEscape(lib.ID), podPage, page), nil, &r); err != nil {
				return nil, err
			}
			for _, i := range r.Results {
				out = append(out, i.ID)
			}
			if len(r.Results) < podPage {
				break
			}
		}
	}
	return out, nil
}

// feed is the podcast's feed as Audiobookshelf reads it; nil where it can't.
func (s podShelf) feed(ctx context.Context, address string) []podEpisode {
	var r struct {
		Podcast struct {
			Episodes []podEpisode `json:"episodes"`
		} `json:"podcast"`
	}
	if s.call(ctx, http.MethodPost, "/api/podcasts/feed", map[string]string{"rssFeed": address}, &r) != nil {
		return nil
	}
	return r.Podcast.Episodes
}

// queued are the keys of the episodes it is downloading already; none where it can't say.
func (s podShelf) queued(ctx context.Context, id string) []string {
	var r struct {
		Downloads []struct {
			URL  string `json:"url"`
			GUID string `json:"guid"`
		} `json:"downloads"`
	}
	if s.call(ctx, http.MethodGet, "/api/podcasts/"+url.PathEscape(id)+"/downloads", nil, &r) != nil {
		return nil
	}
	var out []string
	for _, d := range r.Downloads {
		out = append(out, d.URL, d.GUID)
	}
	return out
}

// podLook is what a look at one podcast came to.
type podLook struct {
	Title   string
	Asked   []string
	PutBack bool
	Why     string
}

func anyIn(keys, set []string) bool {
	return slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(set, k) })
}

// look is one podcast: what it's missing and asks for, what's put back, and how it's keeping up.
func (s podShelf) look(ctx context.Context, id string, st *podState, now float64, apply bool) (podLook, error) {
	var it podItem
	if err := s.call(ctx, http.MethodGet, "/api/items/"+url.PathEscape(id)+"?expanded=1", nil, &it); err != nil {
		return podLook{}, err
	}
	m := it.Media
	st.Title = or(m.Metadata.Title, or(it.RelPath, id))
	out := podLook{Title: st.Title}
	first := st.First == nil
	if first {
		st.First = &now
	}
	for _, ep := range m.Episodes {
		st.Had = append(st.Had, ep.keys()...)
	}
	slices.Sort(st.Had)
	st.Had = slices.Compact(st.Had)
	if m.Metadata.FeedURL == "" {
		return out, nil
	}
	feed := s.feed(ctx, m.Metadata.FeedURL)
	if err := ctx.Err(); err != nil { // stopped: not the feed's doing
		return podLook{}, err
	}
	if feed == nil {
		if st.FeedDownSince == nil {
			st.FeedDownSince = &now
		}
		st.FeedFailedAt = now
	} else {
		st.FeedDownSince = nil
	}

	// Auto-download: on while it was on; off where Audiobookshelf turned it off after its feed failed. Off with the
	// feed answering all along is the person's choice, kept.
	switch {
	case m.Auto:
		st.Auto = true
	case st.Auto && now-st.FeedFailedAt <= podPutBackWithin.Seconds():
		out.PutBack = true
		if apply {
			if err := s.call(ctx, http.MethodPatch, "/api/items/"+url.PathEscape(id)+"/media", map[string]bool{"autoDownloadEpisodes": true}, nil); err != nil {
				return podLook{}, err
			}
		}
	default:
		st.Auto = false
	}

	if feed == nil {
		if now-*st.FeedDownSince >= podFeedDown.Seconds() {
			out.Why = "Feed not answering"
		}
		return out, nil
	}
	if first {
		for _, ep := range feed {
			if ep.PublishedAt == 0 {
				st.Undated = append(st.Undated, ep.keys()...)
			}
		}
	}
	want, stuck := st.missing(feed, m.Keep, s.queued(ctx, id), math.Max(it.AddedAt/1000, *st.First-podFirstLookBack.Seconds()), now)
	if len(want) > 0 && apply {
		if err := s.call(ctx, http.MethodPost, "/api/podcasts/"+url.PathEscape(id)+"/download-episodes", want, nil); err != nil {
			return podLook{}, err
		}
	}
	for _, ep := range want {
		k := ep.keys()[0]
		if apply {
			if st.Tries == nil {
				st.Tries = map[string]podTry{}
			}
			st.Tries[k] = podTry{N: st.Tries[k].N + 1, At: now}
		}
		out.Asked = append(out.Asked, or(ep.Title, k))
	}
	for k := range st.Tries { // arrived since: no longer tried
		if slices.Contains(st.Had, k) {
			delete(st.Tries, k)
		}
	}
	if stuck > 0 {
		out.Why = podCount(stuck, "episode") + " won't download"
	}
	return out, nil
}

// missing are the feed's episodes to ask for now, and how many won't download.
func (st *podState) missing(feed []podEpisode, keep int, busy []string, since, now float64) (want []podEpisode, stuck int) {
	if keep > 0 && keep < len(feed) {
		feed = feed[:keep] // the newest it keeps
	}
	for _, ep := range feed {
		k := ep.keys()
		if len(k) == 0 || anyIn(k, st.Had) || anyIn(k, busy) {
			continue
		}
		if at := ep.PublishedAt / 1000; at != 0 && at < since || at == 0 && anyIn(k, st.Undated) {
			continue
		}
		t := st.Tries[k[0]]
		if t.N >= podTries {
			stuck++
			if now-t.At < podDaily.Seconds() {
				continue
			}
		} else if t.N > 0 && now-t.At < podRetryAfter.Seconds() {
			continue
		}
		if len(want) < podMaxAsk {
			want = append(want, ep)
		}
	}
	return want, stuck
}

func podCount(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// PodcastsPath is where Library keeps what it knows of the podcasts.
func PodcastsPath(home string) string { return filepath.Join(home, ".homelab-media", "podcasts.json") }

// loadPodcasts reads the record; a damaged one is kept beside it, and said.
func loadPodcasts(path string) (rec podRecord, damaged bool, err error) {
	rec.Podcasts = map[string]*podState{}
	data, err := lockedfile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if json.Unmarshal(data, &rec) != nil {
		return podRecord{Podcasts: map[string]*podState{}}, true, os.Rename(path, strings.TrimSuffix(path, ".json")+".damaged.json")
	}
	if rec.Podcasts == nil {
		rec.Podcasts = map[string]*podState{}
	}
	return rec, false, nil
}

// podcasts is "podcasts status" (changes nothing) and "podcasts tend" (asks Audiobookshelf for what's missing, and
// puts back what it switched off).
func podcasts(ctx context.Context, j Job, say func(map[string]any)) error {
	line := func(typ, format string, a ...any) {
		say(map[string]any{"type": typ, "text": fmt.Sprintf(format, a...)})
	}
	servers, _ := j.Settings["servers"].(map[string]any)
	conf, _ := servers["audiobookshelf"].(map[string]any)
	base, _ := conf["url"].(string)
	key := j.key("AUDIOBOOKSHELF_API_KEY")
	if base == "" || key == "" {
		line("info", "Audiobookshelf isn't set up here, or has no API key (AUDIOBOOKSHELF_API_KEY): nothing to look at.")
		say(map[string]any{"type": "result", "action": j.Action, "ok": true, "media": "podcasts", "podcasts": 0, "skipped": true})
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := PodcastsPath(home)
	rec, damaged, err := loadPodcasts(path)
	if err != nil {
		return err
	}
	if damaged {
		line("warn", "Library's record of your podcasts was damaged; starting a fresh one (the old one is kept beside it).")
	}
	shelf, apply := newPodShelf(base, key), j.Action == "tend"
	now := float64(podNow().UnixMilli()) / 1000
	ids, err := shelf.podcasts(ctx)
	if err != nil {
		return fmt.Errorf("Audiobookshelf isn't answering at %s (%w): start it from Home, then try again.", base, err)
	}
	type fetched struct {
		Title    string   `json:"title"`
		Episodes []string `json:"episodes"`
	}
	type late struct {
		Title string `json:"title"`
		Why   string `json:"why"`
	}
	seen, got, back, behind := map[string]*podState{}, []fetched{}, []string{}, []late{}
	for _, id := range ids {
		st := rec.Podcasts[id]
		if st == nil {
			st = &podState{}
		}
		r, err := shelf.look(ctx, id, st, now, apply)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// What it knew stays when a look fails, or an episode someone removed would be brought back.
		if st.First != nil {
			seen[id] = st
		}
		if err != nil {
			line("warn", "Couldn't look at a podcast: %v", err)
			continue
		}
		if len(r.Asked) > 0 {
			got = append(got, fetched{r.Title, r.Asked})
			line("info", "%s: %s %s", r.Title, map[bool]string{true: "asked for", false: "would ask for"}[apply], podCount(len(r.Asked), "episode"))
		}
		if r.PutBack {
			back = append(back, r.Title)
			line("info", "%s: %s", r.Title, map[bool]string{true: "auto-download back on", false: "would turn auto-download back on"}[apply])
		}
		if r.Why != "" {
			behind = append(behind, late{r.Title, r.Why})
			line("warn", "%s: %s", r.Title, strings.ToLower(r.Why))
		}
	}
	if apply {
		// A podcast removed from Audiobookshelf leaves the record.
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		data, err := json.MarshalIndent(podRecord{Podcasts: seen, At: now}, "", " ")
		if err != nil {
			return err
		}
		if err := lockedfile.Write(path, data, 0o644); err != nil {
			return err
		}
	}
	if len(got)+len(back)+len(behind) == 0 {
		line("info", "%s, all keeping up.", podCount(len(ids), "podcast"))
	}
	say(map[string]any{"type": "result", "action": j.Action, "ok": true, "media": "podcasts", "podcasts": len(ids),
		"fetched": got, "put_back": back, "behind": behind})
	return nil
}
