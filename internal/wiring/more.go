package wiring

// The links after the indexers and the download client: where each *arr app
// keeps its library, Bazarr's subtitles for Sonarr and Radarr, and Seerr's
// requests going to Sonarr and Radarr. Each is read first and only added (or
// corrected) when it is missing, like the others.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// libraries is the folder each app keeps its library in: the media drive's
// folder, mounted at the same path in each container (compose/media-automation.yaml).
var libraries = []struct{ id, path, name string }{
	{"sonarr", "/tv", "TV"}, {"radarr", "/movies", "Movies"}, {"lidarr", "/music", "Music"},
}

// rootFolder makes path the app's root folder, once.
func (w *Wirer) rootFolder(ctx context.Context, id, path, name string) (string, string, error) {
	key, err := w.ready(ctx, id)
	if err != nil {
		return "", "", err
	}
	var have []resource
	if err := w.call(ctx, id, key, http.MethodGet, "rootfolder", nil, &have); err != nil {
		return "", "", err
	}
	for _, r := range have {
		if strings.TrimRight(fmt.Sprint(r["path"]), "/") == path {
			return "already", "", nil
		}
	}
	body := resource{"path": path}
	if id == "lidarr" {
		// Lidarr's root folder carries the defaults for the artists added to it.
		quality, err := w.firstID(ctx, id, key, "qualityprofile")
		if err != nil {
			return "", "", err
		}
		metadata, err := w.firstID(ctx, id, key, "metadataprofile")
		if err != nil {
			return "", "", err
		}
		body = resource{"name": name, "path": path, "defaultQualityProfileId": quality, "defaultMetadataProfileId": metadata,
			"defaultMonitorOption": "all", "defaultNewItemMonitorOption": "all", "defaultTags": []int{}}
	}
	if err := w.call(ctx, id, key, http.MethodPost, "rootfolder", body, nil); err != nil {
		// A folder the app cannot use is the media drive's, not the link's:
		// a next step for the person, not a failure.
		var se *statusError
		if errors.As(err, &se) && se.code == http.StatusBadRequest {
			return "manual", fmt.Sprintf("connect the media drive (MEDIA_ROOT) so its %s folder is there for %s to write to, then connect again (%s)", strings.TrimPrefix(path, "/"), w.name(id), err), nil
		}
		return "", "", err
	}
	return "done", "", nil
}

// firstID is the ID of the app's first resource of kind (a quality profile).
func (w *Wirer) firstID(ctx context.Context, id, key, kind string) (int, error) {
	var list []resource
	if err := w.call(ctx, id, key, http.MethodGet, kind, nil, &list); err != nil {
		return 0, err
	}
	if len(list) == 0 {
		return 0, fmt.Errorf("%s has no %s yet", w.name(id), kind)
	}
	n, _ := list[0]["id"].(float64)
	return int(n), nil
}

// hostPort splits an app's address from other containers ("http://sonarr:8989").
func hostPort(internal string) (string, int) {
	u, err := url.Parse(internal)
	if err != nil {
		return "", 0
	}
	port, _ := strconv.Atoi(u.Port())
	return u.Hostname(), port
}

// answerMost is the most of an app's answer that is read.
const answerMost = 64 << 20

// send is one request to an app that is not an *arr (Bazarr, Seerr), its
// path after the app's address, decoding the reply into out.
func (w *Wirer) send(ctx context.Context, id, method, path string, header map[string]string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(w.Apps[id].URL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	client := w.HTTP
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// Decypharr's list has every song of each album it holds: a hundred albums are more than a megabyte.
	data, rerr := io.ReadAll(io.LimitReader(resp.Body, answerMost))
	if resp.StatusCode/100 != 2 {
		var about struct {
			Result refusedValue `json:"result"`
		}
		_ = json.Unmarshal(data, &about)
		return &statusError{refusal(w.name(id), resp.Status, data), resp.StatusCode, about.Result}
	}
	if out == nil {
		return nil
	}
	if rerr != nil || json.Unmarshal(data, out) != nil {
		return fmt.Errorf("%s's answer couldn't be read", w.name(id))
	}
	return nil
}

// refusal is an app's answer to a request it turned down, in its own
// words: Seerr's message, an *arr's validation errors, else its text (cut
// at 200 characters), else the status.
func refusal(name, status string, data []byte) string {
	var said []string
	var one struct {
		Message any `json:"message"`
	}
	var many []struct {
		ErrorMessage string `json:"errorMessage"`
	}
	switch {
	case json.Unmarshal(data, &one) == nil && one.Message != nil:
		switch m := one.Message.(type) {
		case string:
			said = append(said, m)
		case []any:
			for _, x := range m {
				said = append(said, fmt.Sprint(x))
			}
		}
	case json.Unmarshal(data, &many) == nil:
		for _, e := range many {
			if e.ErrorMessage != "" {
				said = append(said, e.ErrorMessage)
			}
		}
	}
	msg := strings.Join(said, "; ")
	if msg == "" {
		msg = needleRefusal(data)
	}
	if msg == "" {
		msg = bookRefusal(data)
	}
	if msg == "" {
		msg = strings.TrimSpace(string(data))
		if len(msg) > 200 {
			msg = msg[:200] + "…"
		}
	}
	if msg == "" {
		msg = status
	}
	return name + " refused it: " + msg
}

type statusError struct {
	msg  string
	code int
	over refusedValue
}

// refusedValue is the setting Kapowarr turned down, as it repeats it: to
// tell which one it was, never to show.
type refusedValue struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

func (e *statusError) Error() string { return e.msg }

// --- Bazarr ---

// bazarrKey reads Bazarr's API key from its config.yaml (in /config/config),
// as apiKey does.
func (w *Wirer) bazarrKey() (string, error) {
	data, err := lockedfile.ReadIn(w.Apps["bazarr"].ConfigDir, filepath.Join("config", "config.yaml"))
	if err != nil {
		return "", w.elsewhere("bazarr", err)
	}
	var c struct {
		Auth struct {
			APIKey string `yaml:"apikey"`
		} `yaml:"auth"`
	}
	if yaml.Unmarshal(data, &c) != nil {
		return "", nil
	}
	return c.Auth.APIKey, nil
}

// bazarrSettings waits for Bazarr's key and reads its settings.
func (w *Wirer) bazarrSettings(ctx context.Context) (string, map[string]map[string]any, error) {
	deadline := time.Now().Add(w.Wait)
	last := fmt.Errorf("no API key in %s yet", filepath.Join(w.Apps["bazarr"].ConfigDir, "config", "config.yaml"))
	for {
		key, err := w.bazarrKey()
		if err != nil {
			return "", nil, err
		}
		if key != "" {
			var s map[string]map[string]any
			err := w.send(ctx, "bazarr", http.MethodGet, "/api/system/settings", map[string]string{"X-API-KEY": key}, nil, &s)
			if err == nil {
				return key, s, nil
			}
			last = err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return "", nil, fmt.Errorf("Bazarr did not answer within %s (%v)", w.Wait, last)
		}
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-time.After(min(left, 2*time.Second)):
		}
	}
}

// bazarr turns on Sonarr and Radarr in Bazarr, at their service names, with
// their keys. The paths are the same in all three apps, so no path mapping.
func (w *Wirer) bazarr(ctx context.Context, arr string) (string, string, error) {
	akey, err := w.ready(ctx, arr)
	if err != nil {
		return "", "", err
	}
	bkey, s, err := w.bazarrSettings(ctx)
	if err != nil {
		return "", "", err
	}
	host, port := hostPort(w.Apps[arr].Internal)
	want := map[string]any{"ip": host, "port": port, "apikey": akey}
	var wrong []string
	if s["general"]["use_"+arr] != true {
		wrong = append(wrong, "use_"+arr)
	}
	for _, k := range []string{"apikey", "ip", "port"} {
		if fmt.Sprint(s[arr][k]) != fmt.Sprint(want[k]) {
			wrong = append(wrong, k)
		}
	}
	if len(wrong) == 0 {
		return "already", "", nil
	}
	form := url.Values{}
	form.Set("settings-general-use_"+arr, "true")
	for k, v := range want {
		form.Set("settings-"+arr+"-"+k, fmt.Sprint(v))
	}
	header := map[string]string{"X-API-KEY": bkey, "Content-Type": "application/x-www-form-urlencoded"}
	if err := w.send(ctx, "bazarr", http.MethodPost, "/api/system/settings", header, []byte(form.Encode()), nil); err != nil {
		return "", "", err
	}
	if fmt.Sprint(s[arr]["apikey"]) == "" || s[arr]["apikey"] == nil {
		return "done", "", nil // the first time
	}
	sort.Strings(wrong)
	return "done", "corrected " + strings.Join(wrong, ", "), nil
}

// bazarrQuiet turns off Bazarr's usage reports to Google Analytics, on
// unless told not to. The compose file can't: Bazarr reads no variable for it.
func (w *Wirer) bazarrQuiet(ctx context.Context) (string, string, error) {
	bkey, s, err := w.bazarrSettings(ctx)
	if err != nil {
		return "", "", err
	}
	if s["analytics"]["enabled"] == false {
		return "already", "", nil
	}
	header := map[string]string{"X-API-KEY": bkey, "Content-Type": "application/x-www-form-urlencoded"}
	if err := w.send(ctx, "bazarr", http.MethodPost, "/api/system/settings", header, []byte("settings-analytics-enabled=false"), nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}

// --- Seerr ---

// errSeerrNotSetUp: Seerr has no administrator until someone signs in to it
// with Jellyfin, so its key cannot act yet.
var errSeerrNotSetUp = errors.New("Seerr is not set up yet")

const seerrSignIn = "open Seerr" + seerrByHand

const seerrByHand = " and sign in with Jellyfin (server host.docker.internal, port 8096, a Jellyfin administrator), then connect again"

// seerrKey reads Seerr's API key from settings.json, and whether its
// first-run setup (the Jellyfin sign-in) is done.
func (w *Wirer) seerrKey() (string, bool, error) { return w.seerrKeyOf("seerr") }

// signInByHand is what to do in Seerr, or SeerrNG, when Connect apps can't.
func (w *Wirer) signInByHand(app string) string { return "open " + w.name(app) + seerrByHand }

func (w *Wirer) seerrKeyOf(app string) (string, bool, error) {
	data, err := lockedfile.ReadIn(w.Apps[app].ConfigDir, "settings.json")
	if err != nil {
		return "", false, w.elsewhere(app, err)
	}
	var s struct {
		Main struct {
			APIKey string `json:"apiKey"`
		} `json:"main"`
		Public struct {
			Initialized bool `json:"initialized"`
		} `json:"public"`
	}
	if json.Unmarshal(data, &s) != nil {
		return "", false, nil
	}
	return s.Main.APIKey, s.Public.Initialized, nil
}

// profile is the quality profile Seerr asks for: Connect apps' own
// (QualityProfile, arr item 7), else HD-1080p when the app has it (Sonarr
// and Radarr make it on first start), else the first.
func (w *Wirer) profile(ctx context.Context, id, key string) (int, string, error) {
	var list []resource
	if err := w.call(ctx, id, key, http.MethodGet, "qualityprofile", nil, &list); err != nil {
		return 0, "", err
	}
	if len(list) == 0 {
		return 0, "", fmt.Errorf("%s has no quality profile yet", w.name(id))
	}
	pick := list[0]
	for _, p := range list {
		if p["name"] == "HD-1080p" && pick["name"] != QualityProfile {
			pick = p
		}
		if p["name"] == QualityProfile {
			pick = p
		}
	}
	n, _ := pick["id"].(float64)
	return int(n), fmt.Sprint(pick["name"]), nil
}

// seerr sends Seerr's requests to Sonarr or Radarr: the app's address, key,
// a quality profile, and its library folder, as the default server.
func (w *Wirer) seerr(ctx context.Context, arr, folder string) (string, string, error) {
	skey, initialized, err := w.seerrKey()
	if err != nil {
		return "", "", err
	}
	if !initialized || skey == "" {
		return "manual", seerrSignIn, nil
	}
	akey, err := w.ready(ctx, arr)
	if err != nil {
		return "", "", err
	}
	header := map[string]string{"X-Api-Key": skey, "Content-Type": "application/json"}
	path := "/api/v1/settings/" + arr
	var have []resource
	if err := w.send(ctx, "seerr", http.MethodGet, path, header, nil, &have); err != nil {
		var se *statusError
		if errors.As(err, &se) && (se.code == http.StatusForbidden || se.code == http.StatusUnauthorized) {
			return "manual", seerrSignIn, nil
		}
		return "", "", err
	}
	host, port := hostPort(w.Apps[arr].Internal)
	pid, pname, err := w.profile(ctx, arr, akey)
	if err != nil {
		return "", "", err
	}
	for _, cur := range have {
		if cur["is4k"] == true {
			continue
		}
		var wrong []string
		want := map[string]any{"hostname": host, "port": port, "apiKey": akey}
		if pname == QualityProfile { // the answer to "What do you mostly watch on?" decides
			want["activeProfileId"], want["activeProfileName"] = pid, pname
			if arr == "sonarr" {
				want["activeAnimeProfileId"], want["activeAnimeProfileName"] = pid, pname
			}
		}
		for k, v := range want {
			if fmt.Sprint(cur[k]) != fmt.Sprint(v) {
				wrong = append(wrong, k)
				cur[k] = v
			}
		}
		if len(wrong) == 0 {
			return "already", "", nil
		}
		// The id is in the path; Seerr refuses it in the body (read-only
		// in its OpenAPI spec: "request/body/id is read-only").
		id := cur["id"]
		delete(cur, "id")
		body, _ := json.Marshal(cur)
		if err := w.send(ctx, "seerr", http.MethodPut, fmt.Sprintf("%s/%v", path, id), header, body, nil); err != nil {
			return "", "", err
		}
		sort.Strings(wrong)
		return "done", "corrected " + strings.Join(wrong, ", "), nil
	}
	server := resource{
		"name": w.name(arr), "hostname": host, "port": port, "apiKey": akey, "useSsl": false, "baseUrl": "",
		"activeProfileId": pid, "activeProfileName": pname, "activeDirectory": folder,
		"tags": []int{}, "is4k": false, "isDefault": true, "syncEnabled": true, "preventSearch": false,
		"tagRequests": false, "overrideRule": []int{},
	}
	if arr == "sonarr" {
		server["seriesType"], server["animeSeriesType"] = "standard", "anime"
		server["activeAnimeProfileId"], server["activeAnimeProfileName"], server["activeAnimeDirectory"] = pid, pname, folder
		server["animeTags"], server["enableSeasonFolders"], server["monitorNewItems"] = []int{}, true, "all"
	} else {
		server["minimumAvailability"] = "released"
	}
	body, _ := json.Marshal(server)
	if err := w.send(ctx, "seerr", http.MethodPost, path, header, body, nil); err != nil {
		return "", "", err
	}
	return "done", "requests use " + pname + ", into " + folder, nil
}
