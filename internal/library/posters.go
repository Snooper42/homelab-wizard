// Films' and shows' posters from Jellyfin, for Movies' and TV's tables: Jellyfin keeps them in its own data, not
// beside the media, so a folder with no poster file asks Jellyfin. Only read: one list of its films and shows (kept
// an hour), then each poster when its row shows. The API key goes in a header, never in a log, an error or the page.

package library

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// jellyfinAt is Jellyfin's address and API key here ("" when Settings has no key). A test sets its own.
var jellyfinAt = func(root string) (string, string) {
	env := core.Env(root)
	key := strings.TrimSpace(env["JELLYFIN_API_KEY"])
	if key == "" {
		return "", ""
	}
	port := strings.TrimSpace(env["JELLYFIN_PORT"])
	if port == "" {
		port = "8096"
	}
	return "http://127.0.0.1:" + port, key
}

var posterClient = &http.Client{Timeout: 8 * time.Second}

type posterList struct {
	at  time.Time
	ids map[string]string // a film's or show's folder name (lower case) → Jellyfin's item ID
}

var posters = struct {
	sync.Mutex
	by       map[string]posterList
	fetching map[string]bool
}{by: map[string]posterList{}, fetching: map[string]bool{}}

// knownPosters is what posterIDs last found, without waiting: a list out of date is fetched again in the
// background, for the next page. The table never waits on Jellyfin.
func knownPosters(root string) map[string]string {
	base, _ := jellyfinAt(root)
	if base == "" {
		return nil
	}
	posters.Lock()
	p, ok := posters.by[base]
	stale := !ok || time.Since(p.at) >= time.Hour || len(p.ids) == 0 && time.Since(p.at) >= time.Minute
	if stale && !posters.fetching[base] {
		posters.fetching[base] = true
		go func() {
			posterIDs(root)
			posters.Lock()
			delete(posters.fetching, base)
			posters.Unlock()
		}()
	}
	posters.Unlock()
	return p.ids
}

// posterIDs is Jellyfin's films and shows by folder name, from memory for an hour (a minute when it didn't answer).
func posterIDs(root string) map[string]string {
	base, key := jellyfinAt(root)
	if base == "" {
		return nil
	}
	posters.Lock()
	p, ok := posters.by[base]
	posters.Unlock()
	if ok && (time.Since(p.at) < time.Hour && len(p.ids) > 0 || time.Since(p.at) < time.Minute) {
		return p.ids
	}
	ids := map[string]string{}
	q := url.Values{"Recursive": {"true"}, "IncludeItemTypes": {"Movie,Series"}, "Fields": {"Path"}, "ImageTypes": {"Primary"}}
	var body struct {
		Items []struct {
			ID   string `json:"Id"`
			Path string `json:"Path"`
			Type string `json:"Type"`
		} `json:"Items"`
	}
	if get(base+"/Items?"+q.Encode(), key, 32<<20, &body) == nil {
		for _, it := range body.Items {
			// A film's Path is its video, a show's its folder: either way, the folder's own name.
			p := strings.ReplaceAll(it.Path, "\\", "/")
			if it.Type == "Movie" && path.Ext(p) != "" {
				p = path.Dir(p)
			}
			if name := strings.ToLower(path.Base(p)); name != "" && name != "." && name != "/" {
				ids[name] = it.ID
			}
		}
	}
	posters.Lock()
	posters.by[base] = posterList{at: time.Now(), ids: ids}
	posters.Unlock()
	return ids
}

// posterOf is a film's or show's poster from Jellyfin (its folder's name), nil when Jellyfin has none.
func posterOf(root, folder string) []byte {
	id := posterIDs(root)[strings.ToLower(folder)]
	if id == "" {
		return nil
	}
	base, key := jellyfinAt(root)
	var img []byte
	if get(base+"/Items/"+url.PathEscape(id)+"/Images/Primary?maxHeight=480&quality=85", key, artMaxBytes, &img) != nil {
		return nil
	}
	return img
}

// get asks Jellyfin, the key in its header; into a []byte as it came, else as JSON. Errors never carry the key.
func get(u, key string, limit int64, into any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Emby-Token", key)
	res, err := posterClient.Do(req) // #nosec G107 G704 -- Jellyfin on this computer (127.0.0.1), its port from .env
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return io.ErrUnexpectedEOF
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return io.ErrShortBuffer
	}
	if out, ok := into.(*[]byte); ok {
		*out = b
		return nil
	}
	return json.Unmarshal(b, into)
}
