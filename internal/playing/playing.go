// Package playing says how many people watch or listen now, so that nobody's film is cut off by a Stop: a count, never
// who or what.
package playing

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// errNoKey is an app whose sign-in the homelab doesn't have.
var errNoKey = errors.New("the homelab has no sign-in for it")

// asks are the apps that can say it. Decypharr's films play through Jellyfin (Infuse's too), and stop with either.
var asks = map[string]func(ctx context.Context, env map[string]string) (int, error){
	"jellyfin": jellyfin, "decypharr": jellyfin, "navidrome": navidrome,
}

// Knows is whether an app can say who plays from it.
func Knows(app string) bool { return asks[app] != nil }

// Count is how many play something from an app now; known is false when it can't be asked.
func Count(ctx context.Context, env map[string]string, app string) (n int, known bool) {
	ask := asks[app]
	if ask == nil {
		return 0, false
	}
	n, err := ask(ctx, env)
	return n, err == nil
}

// jellyfin counts the devices with something open, paused too: a Stop ends that as well.
func jellyfin(ctx context.Context, env map[string]string) (n int, err error) {
	key := strings.TrimSpace(env["JELLYFIN_API_KEY"])
	if key == "" {
		return 0, errNoKey
	}
	var sessions []struct {
		NowPlayingItem *struct{} `json:"NowPlayingItem"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost:"+cmp.Or(env["JELLYFIN_PORT"], "8096")+"/Sessions", nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+key+`"`)
	if err := answer(req, &sessions); err != nil {
		return 0, err
	}
	for _, s := range sessions {
		if s.NowPlayingItem != nil {
			n++
		}
	}
	return n, nil
}

// navidrome counts the players that said in the last few minutes that a song plays (Subsonic's getNowPlaying). Its
// sign-in goes in the request's body, which no log keeps.
func navidrome(ctx context.Context, env map[string]string) (n int, err error) {
	user, password := env["NAVIDROME_ADMIN_USER"], env["NAVIDROME_ADMIN_PASSWORD"]
	if user == "" || password == "" {
		return 0, errNoKey
	}
	form := url.Values{"u": {user}, "p": {password}, "v": {"1.16.1"}, "c": {"homelab"}, "f": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost:"+cmp.Or(env["NAVIDROME_PORT"], "4533")+"/rest/getNowPlaying.view", strings.NewReader(form.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		R struct {
			Status     string `json:"status"`
			NowPlaying struct {
				Entry []struct {
					MinutesAgo int `json:"minutesAgo"`
				} `json:"entry"`
			} `json:"nowPlaying"`
		} `json:"subsonic-response"`
	}
	if err := answer(req, &out); err != nil {
		return 0, err
	}
	if out.R.Status != "ok" {
		return 0, errors.New("Navidrome refused it")
	}
	for _, e := range out.R.NowPlaying.Entry {
		if e.MinutesAgo < 10 {
			n++
		}
	}
	return n, nil
}

func answer(req *http.Request, out any) error {
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req) // #nosec G704 -- this computer's own app
	if err != nil {
		return errors.New("it didn't answer") // never the error itself, which holds the address
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
