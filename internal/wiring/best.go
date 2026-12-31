package wiring

// The best version for what's wanted: a film or episodes asked for in
// Seerr and not there yet get the best release TorBox has ready, sent to
// Decypharr by name, so nothing this picks (a 60 GB Remux, often) can reach
// a download client that keeps files. FileLinks files it once it's there.
// With none ready the app searches its own way, and it's looked for again,
// less often each time. (The owner, Dec 22: "every movie requested to also
// be the best possible version", in minutes; the same for TV.)

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/bestlinks"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

const (
	bestAtOnce = 5                  // titles looked for in one round
	bestAnHour = 50                 // releases sent an hour: TorBox takes about 60 new ones
	badFor     = 7 * 24 * time.Hour // a release that filled nothing is left alone this long
	neverMax   = 3                  // times one is sent that never comes, before another is taken instead
	comingIn   = 3 * time.Hour      // with nothing at all filed in this long, no release is to blame
)

// bestWaits is how long until a title is looked for again, by the looks so
// far: a release often turns up in the first hour; the last one repeats.
var bestWaits = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, 6 * time.Hour, 24 * time.Hour}

// bestFiling is how long a title is left alone once something was sent for
// it: being filed takes a few minutes, and a second release would be a waste.
const bestFiling = 10 * time.Minute

// A look that ended in an error says nothing of the title: it doesn't push
// the next one hours away.
const (
	failedLooks = 5         // as far as such looks count toward bestWaits
	limitedWait = time.Hour // with a search site resting, before a title nothing was found for is looked for again
	refusedMost = 3         // releases Decypharr may turn down in one look
	restAfter   = 5 * time.Minute
)

// ownSearch is after which looks the app searches its own way.
var ownSearch = map[int]bool{2: true, 5: true, 9: true}

// bestRound is which rules the record was kept under. Under 0 a release was
// set aside when Decypharr had it and the homelab didn't see it come.
const bestRound = 1

// Best is what's kept between rounds (BestPath).
type Best struct {
	On     bool                 `json:"on"`
	Round  int                  `json:"round,omitempty"`  // bestRound
	Seerr  bool                 `json:"seerr,omitempty"`  // Seerr was told to leave the search to the homelab (SeerrWaits)
	Titles map[string]BestTry   `json:"titles,omitempty"` // by "film-7", "season-3-2"
	Bad    map[string]time.Time `json:"bad,omitempty"`    // releases that filled nothing, by infohash
	Sent   []time.Time          `json:"sent,omitempty"`   // this hour's
	Swaps  map[string]Swap      `json:"swaps,omitempty"`  // what each release sent is for, by infohash, until it's filed
	Looked map[string]Look      `json:"looked,omitempty"` // the library's titles looked at for something better
	Done   []BestDone           `json:"done,omitempty"`   // the last ones filed, the newest first
	// Refused is when Decypharr last couldn't take a release; Rest is until
	// when nothing is sent, as it took none of several.
	Refused map[string]time.Time `json:"refused,omitempty"`
	Rest    time.Time            `json:"rest,omitzero"`
	// Unreleased is what is asked for and can't be had by anybody yet.
	Unreleased []BestUnreleased `json:"unreleased,omitempty"`
	// Drive is the shows with episodes on the drive that could be links, Bin
	// Sonarr's recycle bin, both as of DriveAt; Space is the last Free up space.
	Drive   []SpaceShow `json:"drive,omitempty"`
	DriveAt time.Time   `json:"driveAt,omitzero"`
	Bin     *SpaceBin   `json:"bin,omitempty"`
	Space   *Space      `json:"space,omitempty"`
	// Read is when Radarr and Sonarr last said what's missing: while they rest, what is known of it is kept (unread).
	Read map[string]time.Time `json:"read,omitempty"`
	// Seeking is the last round that left something a look soon can still find (Seeks); zero when none did.
	Seeking time.Time `json:"seeking,omitzero"`
}

// BestDone is a title that got its best version.
type BestDone struct {
	App     string    `json:"app"`
	Name    string    `json:"name"`
	Season  *int      `json:"season,omitempty"` // a show's; 0 is its specials
	Quality string    `json:"quality,omitempty"`
	Better  bool      `json:"better,omitempty"` // in place of a link the library had
	At      time.Time `json:"at"`
	ID      int       `json:"id,omitempty"` // Radarr's or Sonarr's number
}

// BestUnreleased is a film not out at home yet, or a show with nothing aired.
type BestUnreleased struct {
	App  string `json:"app"`
	Name string `json:"name"`
	// Out is when it is to come; zero with no date yet.
	Out time.Time `json:"out,omitzero"`
	ID  int       `json:"id,omitempty"` // Radarr's or Sonarr's number
}

// bestDone is how many of Done are kept.
const bestDone = 20

// Arrived notes which of the releases sent are filed now, and is whether
// any was.
func (b *Best) Arrived(f Filed) bool {
	var got []BestDone
	for h, s := range b.Swaps {
		at, ok := f.Done[strings.ToUpper(h)]
		if !ok || s.Said || s.Name == "" || at.Before(s.At) {
			continue
		}
		s.Said = true
		b.Swaps[h] = s
		d := BestDone{App: s.App, Name: s.Name, Better: s.Better, At: at, ID: s.ID}
		if s.App == "sonarr" {
			d.Season = &s.Season
		}
		var q bestlinks.Quality
		if json.Unmarshal(s.Quality, &q) == nil {
			d.Quality = q.Name
		}
		got = append(got, d)
	}
	if len(got) == 0 {
		return false
	}
	b.Done = append(got, b.Done...)
	sort.SliceStable(b.Done, func(i, j int) bool { return b.Done[i].At.After(b.Done[j].At) })
	b.Done = b.Done[:min(len(b.Done), bestDone)]
	return true
}

// BestTry is one title's looks so far.
type BestTry struct {
	App    string    `json:"app,omitempty"`
	Name   string    `json:"name,omitempty"`
	Season int       `json:"season,omitempty"`
	Looks  int       `json:"looks"`
	Next   time.Time `json:"next"`
	Sent   []string  `json:"sent,omitempty"`   // the last look's releases
	Never  int       `json:"never,omitempty"`  // looks in a row whose releases never came
	Turned int       `json:"turned,omitempty"` // looks in a row whose releases Decypharr didn't take
	Why    string    `json:"why,omitempty"`    // what kept the last look from sending one (Why…)
	More   bool      `json:"more,omitempty"`   // it was refused, and TorBox has another copy not tried yet
	// Missing is what it lacked when last read. Since is when a copy was first sent for that, or refused, at most a day
	// ago: it keeps the apps up only so long (sentFor).
	Missing []int     `json:"missing,omitempty"`
	Since   time.Time `json:"since,omitzero"`
}

// Why a look sent nothing, as BestWaiting says it (a versioned contract).
const (
	WhyNone     = "none"      // no site has a copy that is really it
	WhyNotReady = "not-ready" // there is one, and TorBox doesn't have it
	WhyRefused  = "refused"   // TorBox, or Decypharr before it, took none
	WhyResting  = "resting"   // a search site is resting, so not all were asked
	WhyNoAnswer = "no-answer" // an app or TorBox didn't answer
	WhyDriveLow = "drive-low" // not ready on TorBox, and no room for the whole file (Best.DriveLow)
)

// BestPath is where it's kept.
func BestPath(root string) string { return filepath.Join(root, "data", "links-best.json") }

// LoadBest reads it; none yet is off.
func LoadBest(p string) Best {
	var b Best
	if data, err := lockedfile.Read(p); err == nil {
		_ = json.Unmarshal(data, &b)
	}
	if b.Round < bestRound { // set aside wrongly: all are free to be sent again, now
		b.Round, b.Bad, b.Titles = bestRound, nil, nil
		for k, l := range b.Looked {
			if l.Sent || l.Misses > 0 {
				delete(b.Looked, k)
			}
		}
	}
	if b.Titles == nil {
		b.Titles = map[string]BestTry{}
	}
	if b.Bad == nil {
		b.Bad = map[string]time.Time{}
	}
	if b.Swaps == nil {
		b.Swaps = map[string]Swap{}
	}
	if b.Looked == nil {
		b.Looked = map[string]Look{}
	}
	if b.Refused == nil {
		b.Refused = map[string]time.Time{}
	}
	if b.Read == nil {
		b.Read = map[string]time.Time{}
	}
	return b
}

// SaveBest keeps it, replaced whole.
func SaveBest(p string, b Best) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(b, "", "  ")
	return lockedfile.Write(p, data, 0o600)
}

// BestReport is one round, in counts.
type BestReport struct {
	Wanted   int        // titles missing now
	Looked   int        // of them, looked for this round
	Sent     []SentLink // releases sent
	Bettered int        // of the library's titles, looked at for something better
	Later    int        // left for another round: TorBox takes only so many an hour
}

// SentLink is a release sent, and the film (radarr) or show (sonarr) it is for.
type SentLink struct {
	App  string
	ID   int
	Hash string
}

// wanted is a film, or a season's missing episodes.
type wanted struct {
	app, key string
	name     string // the film's or the show's
	better   bool   // the library has it, as a link
	lost     bool   // and TorBox dropped that link
	drive    bool   // the library has it, as a file on the drive to free (dueSpace)
	missed   bool   // what was sent for it last time never arrived
	id       int    // the film or the show
	season   int
	ids      map[int]int // what's to fill or better: the film's id, or the episodes', with the grade there now
}

// BestLinks looks for the best version of what's wanted and due, keeping
// its looks in b (the caller saves it). ready says which releases TorBox
// has; top is the highest resolution to take.
func (w *Wirer) BestLinks(ctx context.Context, b *Best, ready func(context.Context, []string) (map[string]bool, error), top int, now time.Time) (BestReport, error) {
	var r BestReport
	if !b.On || !w.has("decypharr") {
		return r, nil
	}
	want, err := w.wanted(ctx, b, now)
	if err != nil {
		return r, err
	}
	r.Wanted = len(want)
	b.tidy(want, now)
	b.note(want)
	sort.SliceStable(want, func(i, j int) bool { return b.Titles[want[i].key].Looks < b.Titles[want[j].key].Looks })
	if now.Before(b.Rest) {
		r.Later = len(want)
		return r, nil
	}
	client := map[string]int{}
	defer func() { b.seek(want, client, now) }()
	for _, t := range want {
		try := b.Titles[t.key]
		if now.Before(try.Next) {
			continue
		}
		if r.Looked >= bestAtOnce || len(b.Sent) >= bestAnHour {
			r.Later++
			continue
		}
		if _, ok := client[t.app]; !ok {
			if client[t.app], err = w.linkClient(ctx, t.app); err != nil {
				return r, err
			}
		}
		if client[t.app] == 0 {
			continue // Connect apps hasn't given it Decypharr: nothing is sent elsewhere
		}
		never := len(try.Sent) > 0
		for _, h := range try.Sent { // sent last time, and it's still missing
			if w.came(h) {
				b.Bad[h] = now
				never = false
			}
		}
		if !never {
			try.Never = 0
		} else if try.Never++; try.Never >= neverMax && w.filedLately(now) {
			for _, h := range try.Sent { // others come, this one doesn't
				b.Bad[h] = now
			}
			try.Never = 0
		}
		r.Looked++
		sent, there, err := w.sendBest(ctx, t, b, client[t.app], ready, top, now)
		if err != nil && ctx.Err() != nil {
			return r, err
		}
		if try.Looks++; err != nil {
			try.Looks = max(try.Looks-1, min(try.Looks, failedLooks))
		}
		if errors.Is(err, errRefused) {
			try.Turned++
		} else {
			try.Turned = 0
		}
		try.App, try.Name, try.Season = t.app, t.name, t.season
		try.Next, try.Sent = now.Add(bestWaits[min(try.Looks, len(bestWaits))-1]), sent
		try.Why, try.More = "", false
		if len(sent) > 0 {
			try.Next = now.Add(bestFiling)
			if try.Never >= neverMax { // nothing comes at all: not the best one's fault, so no worse one is sent
				try.Next = now.Add(30 * time.Minute)
			}
		} else if err != nil {
			if try.Why = WhyNoAnswer; errors.Is(err, errRefused) {
				try.Why = WhyRefused
				try.More = errors.Is(err, errMore) && w.filedLately(now) // nothing comes at all: no copy is to blame
			}
			if try.More {
				try.Next = now.Add(min(restAfter, try.Next.Sub(now)))
			} else if soon := now.Add(bestWaits[failedLooks-1]); try.Next.After(soon) {
				try.Next = soon
			}
		} else {
			if try.Why = WhyNone; there {
				try.Why = WhyNotReady
			}
			if w.limited(ctx, t.app) { // not every site was asked
				if !there {
					try.Why = WhyResting
				}
				if soon := now.Add(limitedWait); try.Next.After(soon) {
					try.Next = soon
				}
			}
		}
		if (len(sent) > 0 || try.More) && now.Sub(try.Since) >= dayApart {
			try.Since = now
		}
		b.Titles[t.key] = try
		for _, h := range sent {
			r.Sent = append(r.Sent, SentLink{t.app, t.id, h})
		}
		if err != nil {
			return r, err
		}
		if len(sent) == 0 && ownSearch[try.Looks] {
			if err := w.searchOwnWay(ctx, t); err != nil {
				return r, err
			}
		}
	}
	if r.Looked > 0 { // what's missing goes first
		return r, nil
	}
	return r, w.betterOne(ctx, b, &r, ready, top, now)
}

// came is whether a release sent was there to be filed; with no record of
// filing it's taken to have been.
func (w *Wirer) came(hash string) bool {
	return w.Filed == nil || w.Filed.Followed([]SentLink{{Hash: hash}})
}

// filedLately is whether anything sent is getting through.
func (w *Wirer) filedLately(now time.Time) bool {
	if w.Filed == nil {
		return true
	}
	for _, at := range w.Filed.Done {
		if now.Sub(at) < comingIn {
			return true
		}
	}
	return false
}

// tidy forgets what's no longer wanted, and what has run out.
func (b *Best) tidy(want []wanted, now time.Time) {
	here := map[string]bool{}
	for _, t := range want {
		here[t.key] = true
	}
	for k := range b.Titles {
		if !here[k] && !b.unread(appOf(k), now) {
			delete(b.Titles, k)
		}
	}
	for h, at := range b.Bad {
		if now.Sub(at) > badFor {
			delete(b.Bad, h)
		}
	}
	var hour []time.Time
	for _, at := range b.Sent {
		if now.Sub(at) < time.Hour {
			hour = append(hour, at)
		}
	}
	b.Sent = hour
	for h, at := range b.Refused {
		if now.Sub(at) > 3*dayApart { // the library's next look is a day later
			delete(b.Refused, h)
		}
	}
	for h, s := range b.Swaps {
		if now.Sub(s.At) > 24*time.Hour && (!s.Drive || now.Sub(s.At) > spaceSwaps) {
			delete(b.Swaps, h)
		}
	}
}

// wanted is the films and seasons monitored, out, and missing; those not out
// yet are kept in b.Unreleased, for the app to say so.
func (w *Wirer) wanted(ctx context.Context, b *Best, now time.Time) ([]wanted, error) {
	var out []wanted
	var unreleased []BestUnreleased
	if w.has("radarr") {
		key, err := w.ready(ctx, "radarr")
		if err != nil {
			return nil, err
		}
		var movies []struct {
			ID          int    `json:"id"`
			Title       string `json:"title"`
			Monitored   bool   `json:"monitored"`
			HasFile     bool   `json:"hasFile"`
			IsAvailable bool   `json:"isAvailable"`

			Digital  time.Time `json:"digitalRelease"`
			Physical time.Time `json:"physicalRelease"`
		}
		if err := w.call(ctx, "radarr", key, http.MethodGet, "movie", nil, &movies); err != nil {
			return nil, err
		}
		b.Read["radarr"] = now
		for _, m := range movies {
			if m.Monitored && !m.HasFile && m.IsAvailable {
				out = append(out, wanted{app: "radarr", key: "film-" + strconv.Itoa(m.ID), name: m.Title, id: m.ID, ids: map[int]int{m.ID: 0}})
			} else if m.Monitored && !m.HasFile {
				unreleased = append(unreleased, BestUnreleased{"radarr", m.Title, firstAfter(now, m.Digital, m.Physical), m.ID})
			}
		}
	}
	if w.has("sonarr") {
		key, err := w.ready(ctx, "sonarr")
		if err != nil {
			return nil, err
		}
		var shows []struct {
			ID        int       `json:"id"`
			Title     string    `json:"title"`
			Monitored bool      `json:"monitored"`
			Last      time.Time `json:"previousAiring"`
			Next      time.Time `json:"nextAiring"`
		}
		if err := w.call(ctx, "sonarr", key, http.MethodGet, "series", nil, &shows); err != nil {
			return nil, err
		}
		for _, s := range shows {
			if s.Monitored && s.Last.IsZero() && !s.Next.IsZero() {
				unreleased = append(unreleased, BestUnreleased{"sonarr", s.Title, s.Next, s.ID})
			}
		}
		seasons := map[string]int{} // where in out
		for page, got := 1, 0; page <= 100; page++ {
			var res struct {
				Total   int `json:"totalRecords"`
				Records []struct {
					ID       int `json:"id"`
					SeriesID int `json:"seriesId"`
					Season   int `json:"seasonNumber"`
					Series   struct {
						Title string `json:"title"`
					} `json:"series"`
				} `json:"records"`
			}
			q := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {"500"}, "monitored": {"true"}, "includeSeries": {"true"}}
			if err := w.call(ctx, "sonarr", key, http.MethodGet, "wanted/missing?"+q.Encode(), nil, &res); err != nil {
				return nil, err
			}
			for _, e := range res.Records {
				k := fmt.Sprintf("season-%d-%d", e.SeriesID, e.Season)
				i, ok := seasons[k]
				if !ok {
					i = len(out)
					seasons[k] = i
					out = append(out, wanted{app: "sonarr", key: k, name: e.Series.Title, id: e.SeriesID, season: e.Season, ids: map[int]int{}})
				}
				out[i].ids[e.ID] = 0
			}
			if got += len(res.Records); len(res.Records) == 0 || got >= res.Total {
				break
			}
		}
		b.Read["sonarr"] = now
	}
	for _, u := range b.Unreleased {
		if b.unread(u.App, now) {
			unreleased = append(unreleased, u)
		}
	}
	sort.SliceStable(unreleased, func(i, j int) bool { // the soonest first, those with no date last
		x, y := unreleased[i].Out, unreleased[j].Out
		return !x.IsZero() && (y.IsZero() || x.Before(y))
	})
	b.Unreleased = unreleased
	return out, nil
}

// firstAfter is the first of the times still to come; zero with none.
func firstAfter(now time.Time, times ...time.Time) (first time.Time) {
	for _, t := range times {
		if t.After(now) && (first.IsZero() || t.Before(first)) {
			first = t
		}
	}
	return first
}

// linkClient is the app's own number for Decypharr, its client that is on;
// 0 with none.
func (w *Wirer) linkClient(ctx context.Context, id string) (int, error) {
	key, err := w.ready(ctx, id)
	if err != nil {
		return 0, err
	}
	var clients []resource
	if err := w.call(ctx, id, key, http.MethodGet, "downloadclient", nil, &clients); err != nil {
		return 0, err
	}
	for _, c := range clients {
		if n, ok := c["id"].(float64); ok && isDecypharr(c) && c["enable"] == true {
			return int(n), nil
		}
	}
	return 0, nil
}

// sendBest searches for one title and sends the best TorBox has ready. there
// is whether, with none sent, a copy was found all the same.
func (w *Wirer) sendBest(ctx context.Context, t wanted, b *Best, client int, ready func(context.Context, []string) (map[string]bool, error), top int, now time.Time) (sent []string, there bool, err error) {
	key, err := w.ready(ctx, t.app)
	if err != nil {
		return nil, false, err
	}
	search := "release?movieId=" + strconv.Itoa(t.id)
	if t.app == "sonarr" {
		search = fmt.Sprintf("release?seriesId=%d&seasonNumber=%d", t.id, t.season)
	}
	var rels []bestlinks.Release
	if err := w.call(ctx, t.app, key, http.MethodGet, search, nil, &rels); err != nil {
		return nil, false, err
	}
	if t.app == "sonarr" {
		if err := w.claim(ctx, key, t, rels); err != nil {
			return nil, false, err
		}
	}
	hashes := bestlinks.Hashes(rels)
	if len(hashes) == 0 {
		return nil, false, nil
	}
	have, err := ready(ctx, hashes)
	if err != nil {
		return nil, false, err
	}
	found := map[string]bool{}
	for _, h := range hashes {
		_, bad := b.Bad[h]
		found[h] = !bad
	}
	there = len(bestlinks.Choose(rels, found, t.ids, top)) > 0
	for h := range b.Bad {
		delete(have, h)
	}
	var refused []string
	left := maps.Clone(t.ids)
	for next := true; next; {
		next = false
		for _, p := range bestlinks.Choose(rels, have, left, top) {
			if len(b.Sent) >= bestAnHour {
				return sent, there, nil
			}
			if s, ok := b.Swaps[p.Hash]; ok && p.Release.Pack && s.alsoFor(t, now) {
				s.IDs = append(slices.Clone(s.IDs), p.Covers...)
				b.Swaps[p.Hash] = s
				for _, id := range p.Covers {
					delete(left, id)
				}
				sent = append(sent, p.Hash)
				continue
			}
			b.Sent = append(b.Sent, now)
			err := w.call(ctx, t.app, key, http.MethodPost, "release", grabOf(p, t, client), nil)
			if err == nil {
				for _, h := range refused { // it takes others, so those are no good
					b.Bad[h] = now
					delete(b.Refused, h)
				}
				refused = nil
				for _, id := range p.Covers {
					delete(left, id)
				}
				sent = append(sent, p.Hash)
				b.Swaps[p.Hash] = Swap{App: t.app, Name: t.name, Better: t.better, Drive: t.drive, ID: t.id, Season: t.season, IDs: p.Covers, Quality: p.Release.Quality.Raw, At: now}
				continue
			}
			var se *statusError
			if !errors.As(err, &se) {
				return sent, there, err
			}
			if se.code < http.StatusInternalServerError && se.code != http.StatusConflict {
				if se.code != http.StatusNotFound { // 404: the app started again since the search
					b.Bad[p.Hash] = now
				}
				delete(have, p.Hash)
				continue
			}
			// Decypharr or TorBox takes none now, or not this one. The first time it's tried again later; from the second
			// time another is tried in its place, and if that one goes through, this one was to blame.
			_, before := b.Refused[p.Hash]
			b.Refused[p.Hash] = now
			refused = append(refused, p.Hash)
			lately := 0
			for _, at := range b.Refused {
				if now.Sub(at) < 10*time.Minute {
					lately++
				}
			}
			if lately >= refusedMost {
				b.Rest = now.Add(restAfter)
			}
			if !before || len(refused) >= refusedMost {
				if len(bestlinks.Choose(rels, b.untried(have), left, top)) > 0 {
					err = fmt.Errorf("%w: %w", errMore, err)
				}
				return sent, there, fmt.Errorf("%w: %w", errRefused, err)
			}
			delete(have, p.Hash)
			if new := b.untried(have); len(bestlinks.Choose(rels, new, left, top)) > 0 {
				have = new // or the same few would be tried for good, and those after them never
			}
			next = true
			break
		}
	}
	if len(refused) > 0 {
		return sent, there, errRefused
	}
	return sent, there, nil
}

// errRefused is a release Decypharr, or TorBox behind it, didn't take.
var errRefused = errors.New("Decypharr didn't take it")

// errMore is with it when there is another copy to try.
var errMore = errors.New("another is tried next")

// untried is have without what was refused lately.
func (b *Best) untried(have map[string]bool) map[string]bool {
	out := map[string]bool{}
	for h, ok := range have {
		if _, was := b.Refused[h]; ok && !was {
			out[h] = true
		}
	}
	return out
}

// grabOf is what sends a release: to Decypharr, never where the app would
// choose, and for a claimed one (bestlinks.Claim) what it holds.
func grabOf(p bestlinks.Pick, t wanted, client int) map[string]any {
	body := map[string]any{"guid": p.Release.GUID, "indexerId": p.Release.IndexerID, "downloadClientId": client}
	if p.Release.Claimed {
		var ids []int
		for _, e := range p.Release.Episodes {
			ids = append(ids, e.ID)
		}
		body["shouldOverride"], body["seriesId"], body["episodeIds"], body["quality"] = true, t.id, ids, p.Release.Quality.Raw
		body["languages"] = []any{map[string]any{"id": 1, "name": "English"}}
		if len(p.Release.Languages) > 2 { // more than [] : it refuses none
			body["languages"] = p.Release.Languages
		}
	}
	return body
}

// claim is bestlinks.Claim and bestlinks.Packs for a season; the show's
// episodes are only read when there is a release to place.
func (w *Wirer) claim(ctx context.Context, key string, t wanted, rels []bestlinks.Release) error {
	if !slices.ContainsFunc(rels, func(r bestlinks.Release) bool { return len(r.Episodes) == 0 && r.Season == t.season || r.Show == t.id }) {
		return nil
	}
	var episodes []episode
	if err := w.call(ctx, "sonarr", key, http.MethodGet, fmt.Sprintf("episode?seriesId=%d", t.id), nil, &episodes); err != nil {
		return err
	}
	numbers, began := map[int]int{}, 0
	for _, e := range episodes {
		if y := e.Aired.Year(); e.Season > 0 && y > 1 && (began == 0 || y < began) {
			began = y
		}
		if e.Season == t.season {
			numbers[e.Number] = e.ID
		}
	}
	bestlinks.Claim(rels, t.name, began, t.season, numbers)
	bestlinks.Packs(rels, t.id, t.season, slices.Sorted(maps.Values(numbers)))
	return nil
}

// limited is whether a search site is resting after too many questions (or
// an error) in the last hours, so a search now doesn't ask it. One out for
// longer is another check of the app's, and isn't waited for.
func (w *Wirer) limited(ctx context.Context, app string) bool {
	key, err := w.ready(ctx, app)
	if err != nil {
		return false
	}
	var health []struct {
		Source string `json:"source"`
	}
	return w.call(ctx, app, key, http.MethodGet, "health", nil, &health) == nil &&
		slices.ContainsFunc(health, func(h struct {
			Source string `json:"source"`
		}) bool {
			return h.Source == "IndexerStatusCheck"
		})
}

// searchOwnWay has the app search as its profile says: TorBox then
// downloads a release it hasn't got.
func (w *Wirer) searchOwnWay(ctx context.Context, t wanted) error {
	key, err := w.ready(ctx, t.app)
	if err != nil {
		return err
	}
	body := map[string]any{"name": "MoviesSearch", "movieIds": []int{t.id}}
	if t.app == "sonarr" {
		body = map[string]any{"name": "EpisodeSearch", "episodeIds": slices.Sorted(maps.Keys(t.ids))}
	}
	return w.call(ctx, t.app, key, http.MethodPost, "command", body, nil)
}

// SeerrWaits sets whether Seerr leaves the search to the homelab
// (preventSearch): with it on, the app's own quick pick never gets in
// before the best one. Any other setting of Seerr's stays as it is. b.Seerr
// says it was done here: only that is undone, and while Seerr can't be
// reached it is kept, to undo later, or no request would be searched for.
func (w *Wirer) SeerrWaits(ctx context.Context, b *Best, wait bool) error {
	if !wait && !b.Seerr {
		return nil
	}
	key, initialized, err := w.seerrKey()
	if err != nil {
		return err
	}
	if !w.has("seerr") || !initialized || key == "" {
		return nil
	}
	header := map[string]string{"X-Api-Key": key, "Content-Type": "application/json"}
	for _, arr := range linkApps {
		path := "/api/v1/settings/" + arr
		var servers []resource
		if err := w.send(ctx, "seerr", http.MethodGet, path, header, nil, &servers); err != nil {
			return err
		}
		for _, s := range servers {
			if s["is4k"] == true || (s["preventSearch"] == true) == wait {
				continue
			}
			id := s["id"]
			delete(s, "id") // Seerr refuses it in the body
			s["preventSearch"] = wait
			body, _ := json.Marshal(s)
			b.Seerr = b.Seerr || wait
			if err := w.send(ctx, "seerr", http.MethodPut, fmt.Sprintf("%s/%v", path, id), header, body, nil); err != nil {
				return err
			}
		}
	}
	b.Seerr = b.Seerr && wait
	return nil
}

// LibraryPath is a film's or a show's folder, as its app sees it; empty when the app doesn't know which it is.
func (w *Wirer) LibraryPath(ctx context.Context, l SentLink) (string, error) {
	id, err := w.titleOf(ctx, l)
	if err != nil || id == 0 {
		return "", err
	}
	key, err := w.ready(ctx, l.App)
	if err != nil {
		return "", err
	}
	kind := map[string]string{"radarr": "movie", "sonarr": "series"}[l.App]
	var res struct {
		Path string `json:"path"`
	}
	err = w.call(ctx, l.App, key, http.MethodGet, kind+"/"+strconv.Itoa(id), nil, &res)
	return res.Path, err
}

// LibraryTitle is a film or a show an app has files of: where, and its numbers at the film and TV databases.
type LibraryTitle struct {
	Name  string
	Paths []string // as its app sees them: the folder, and a film's file
	IDs   map[string]string
}

// LibraryTitles are the films or shows Radarr or Sonarr has files of; none when the app isn't running.
func (w *Wirer) LibraryTitles(ctx context.Context, app string) ([]LibraryTitle, error) {
	kind := map[string]string{"radarr": "movie", "sonarr": "series"}[app]
	if _, up := w.Apps[app]; !up || kind == "" {
		return nil, nil
	}
	key, err := w.ready(ctx, app)
	if err != nil {
		return nil, err
	}
	var all []struct {
		Title     string
		Path      string
		TmdbID    int
		TvdbID    int
		HasFile   bool
		MovieFile struct{ Path string }
		Stats     struct{ EpisodeFileCount int } `json:"statistics"`
	}
	if err := w.call(ctx, app, key, http.MethodGet, kind, nil, &all); err != nil {
		return nil, err
	}
	var out []LibraryTitle
	for _, t := range all {
		if t.Path == "" || !t.HasFile && t.Stats.EpisodeFileCount == 0 {
			continue
		}
		l := LibraryTitle{Name: t.Title, Paths: []string{t.Path}, IDs: map[string]string{}}
		if t.MovieFile.Path != "" {
			l.Paths = append(l.Paths, t.MovieFile.Path)
		}
		if t.TmdbID > 0 {
			l.IDs["Tmdb"] = strconv.Itoa(t.TmdbID)
		}
		if t.TvdbID > 0 {
			l.IDs["Tvdb"] = strconv.Itoa(t.TvdbID)
		}
		if len(l.IDs) > 0 {
			out = append(out, l)
		}
	}
	return out, nil
}

// Followed is whether each of these releases was asked to be filed, or is.
func (f Filed) Followed(sent []SentLink) bool {
	for _, l := range sent {
		id := strings.ToUpper(l.Hash)
		if _, done := f.Done[id]; !done && f.Tries[id].Count == 0 {
			return false
		}
	}
	return true
}
