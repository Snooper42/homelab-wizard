package requests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// carrySoon hands on what was just asked, without keeping the asker waiting. A test does without.
var carrySoon = func(root string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	Carry(ctx, root, findApps(ctx, root), time.Now())
	stale(root)
}

// todo is the keys of what is still to be handed on.
func todo(k kept, now time.Time) (out []string) {
	for key, it := range k.Items {
		switch {
		case now.Before(it.Next):
		case !it.Gone.IsZero():
			if !it.Dropped || !it.Quiet {
				out = append(out, key)
			}
		case it.Err != "":
		case it.Sent.IsZero() || !it.Look.IsZero():
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return
}

// carryAtOnce is how many are handed on in one go; the rest follow within a minute.
const carryAtOnce = 20

// Carry hands on what was asked, removed or to be looked for now. What can't be is tried again: nothing is lost by an
// app that is down. Two at once do no harm: Seerr takes a film once, and what is removed twice is removed.
func Carry(ctx context.Context, root string, a apps, now time.Time) {
	carrying.Lock()
	defer carrying.Unlock()
	for i, key := range todo(load(root), now) {
		if i == carryAtOnce || ctx.Err() != nil {
			return
		}
		was, ok := load(root).Items[key] // as it is now: one before it took a while
		if !ok {
			continue
		}
		it := was
		err := carryOne(ctx, root, a, &it, now)
		if errors.Is(err, errRests) {
			if reflect.DeepEqual(it, was) {
				continue // not a try: what it needs is only not up now
			}
			err = nil // part of it is done
		}
		if err != nil {
			it.Tries++
			it.Next = now.Add(min(time.Minute<<min(it.Tries-1, 10), time.Hour)).UTC()
		} else {
			it.Tries, it.Next = 0, time.Time{}
		}
		_ = update(root, func(k *kept) {
			cur, ok := k.Items[key]
			if !ok {
				return
			}
			if !cur.At.Equal(was.At) || !cur.Gone.Equal(was.Gone) {
				// Removed, or asked again, meanwhile: only what Seerr knows is kept of this try.
				if cur.Sent.IsZero() && was.Gone.IsZero() && cur.At.Equal(was.At) {
					cur.Sent = it.Sent
					k.Items[key] = cur
				}
				return
			}
			if !cur.Look.Equal(was.Look) {
				it.Look = cur.Look
			}
			k.Items[key] = it
		})
	}
}

// errRests: the app it needs is stopped, or resting.
var errRests = errors.New("not up now")

func carryOne(ctx context.Context, root string, a apps, it *item, now time.Time) error {
	if !it.Gone.IsZero() {
		return takeBack(ctx, a, it)
	}
	if it.Sent.IsZero() {
		if !a.seerr.ready() {
			return errRests
		}
		if err := hand(ctx, a.seerr, it, now); err != nil || it.Err != "" {
			return err
		}
	}
	if it.Look.IsZero() {
		return nil
	}
	return lookNow(ctx, root, a, it)
}

// hand is where a request goes: Seerr. Whatever takes its place takes it here.
func hand(ctx context.Context, seerr app, it *item, now time.Time) error {
	body := map[string]any{"mediaType": "movie", "mediaId": it.ID}
	if it.Kind == Show {
		body["mediaType"], body["seasons"] = "tv", "all"
	}
	code, err := seerr.ask(ctx, http.MethodPost, "/api/v1/request", body, nil)
	switch {
	case code == http.StatusAccepted: // no season left that isn't here or asked for
		it.Err = Nothing
		return nil
	case err == nil, code == http.StatusConflict: // 409: asked for already
		it.Sent = now.UTC()
		return nil
	case code == http.StatusForbidden: // blocked in Seerr, or past its limit
		it.Err = Refused
		return nil
	}
	return err
}

// takeBack has Seerr forget it, and Radarr or Sonarr stop looking. No file is deleted by either.
func takeBack(ctx context.Context, a apps, it *item) error {
	if !it.Dropped {
		if it.Sent.IsZero() { // never handed on
			it.Dropped, it.Quiet = true, true
			return nil
		}
		if !a.seerr.ready() {
			return errRests
		}
		list, err := readSeen(ctx, a.seerr)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(list, func(s seen) bool { return s.key() == it.key() }); i >= 0 {
			if it.Arr == 0 {
				it.Arr = list[i].Arr
			}
			if len(it.Seasons) == 0 {
				it.Seasons = list[i].Seasons
			}
			for _, n := range list[i].Numbers {
				if code, err := a.seerr.ask(ctx, http.MethodDelete, "/api/v1/request/"+strconv.Itoa(n), nil, nil); err != nil && code != http.StatusNotFound {
					return err
				}
			}
		}
		it.Dropped = true
	}
	if it.Quiet {
		return nil
	}
	if it.Arr == 0 { // Radarr or Sonarr never had it
		it.Quiet = true
		return nil
	}
	quiet, arr := quietFilm, a.radarr
	if it.Kind == Show {
		quiet, arr = quietShow, a.sonarr
	}
	if !arr.ready() {
		return errRests
	}
	if err := quiet(ctx, arr, it); err != nil {
		return err
	}
	it.Quiet = true
	return nil
}

// quietFilm has Radarr look for it no more; one that is here is left as it is.
func quietFilm(ctx context.Context, radarr app, it *item) error {
	var m struct {
		TMDB    int  `json:"tmdbId"`
		HasFile bool `json:"hasFile"`
	}
	code, err := radarr.ask(ctx, http.MethodGet, "/api/v3/movie/"+strconv.Itoa(it.Arr), nil, &m)
	if code == http.StatusNotFound || err == nil && (m.HasFile || m.TMDB != it.ID) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = radarr.ask(ctx, http.MethodPut, "/api/v3/movie/editor", map[string]any{"movieIds": []int{it.Arr}, "monitored": false}, nil)
	return err
}

// quietShow has Sonarr look no more for the seasons that were asked for. The episodes here stay as they were.
func quietShow(ctx context.Context, sonarr app, it *item) error {
	one := "/api/v3/series/" + strconv.Itoa(it.Arr)
	var show map[string]any
	code, err := sonarr.ask(ctx, http.MethodGet, one, nil, &show)
	if code == http.StatusNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if id, ok := show["tmdbId"].(float64); ok && id != 0 && int(id) != it.ID {
		return nil
	}
	var eps []struct {
		ID        int  `json:"id"`
		Season    int  `json:"seasonNumber"`
		HasFile   bool `json:"hasFile"`
		Monitored bool `json:"monitored"`
	}
	if _, err := sonarr.ask(ctx, http.MethodGet, fmt.Sprintf("/api/v3/episode?seriesId=%d", it.Arr), nil, &eps); err != nil {
		return err
	}
	var here, missing []int
	for _, e := range eps {
		if !e.Monitored || !slices.Contains(it.Seasons, e.Season) {
			continue
		}
		if e.HasFile {
			here = append(here, e.ID)
		} else {
			missing = append(missing, e.ID)
		}
	}
	seasons, _ := show["seasons"].([]any)
	for _, s := range seasons {
		if s, ok := s.(map[string]any); ok {
			if n, ok := s["seasonNumber"].(float64); ok && slices.Contains(it.Seasons, int(n)) {
				s["monitored"] = false // or its next episodes would come
			}
		}
	}
	if _, err := sonarr.ask(ctx, http.MethodPut, one, show, nil); err != nil {
		return err
	}
	for _, set := range []struct {
		ids []int
		on  bool
	}{{missing, false}, {here, true}} { // a season turned off takes its episodes with it
		if len(set.ids) == 0 {
			continue
		}
		if _, err := sonarr.ask(ctx, http.MethodPut, "/api/v3/episode/monitor", map[string]any{"episodeIds": set.ids, "monitored": set.on}, nil); err != nil {
			return err
		}
	}
	return nil
}

// lookNow has the best versions look for it in their next round, or Radarr or Sonarr where they are off.
func lookNow(ctx context.Context, root string, a apps, it *item) error {
	k := load(root)
	i := slices.IndexFunc(k.Seen, func(s seen) bool { return s.key() == it.key() })
	if i < 0 || k.Seen[i].Arr == 0 {
		return errRests // not handed over to Radarr or Sonarr yet
	}
	s := k.Seen[i]
	best := wiring.BestPath(root)
	if wiring.LoadBest(best).On {
		keys := []string{"film-" + strconv.Itoa(s.Arr)}
		if it.Kind == Show {
			keys = nil
			for _, n := range s.Seasons {
				keys = append(keys, fmt.Sprintf("season-%d-%d", s.Arr, n))
			}
		}
		if err := wiring.AskFor(best, keys...); err != nil {
			return err
		}
		it.Look = time.Time{}
		return nil
	}
	arr, body := a.radarr, []map[string]any{{"name": "MoviesSearch", "movieIds": []int{s.Arr}}}
	if it.Kind == Show {
		arr, body = a.sonarr, nil
		for _, n := range s.Seasons {
			body = append(body, map[string]any{"name": "SeasonSearch", "seriesId": s.Arr, "seasonNumber": n})
		}
	}
	if !arr.ready() {
		return errRests
	}
	for _, b := range body {
		if _, err := arr.ask(ctx, http.MethodPost, "/api/v3/command", b, nil); err != nil {
			return err
		}
	}
	it.Look = time.Time{}
	return nil
}
