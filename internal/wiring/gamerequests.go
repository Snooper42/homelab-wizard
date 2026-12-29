package wiring

// ROMarrNG finds and downloads the games people ask for on SeerrNG's page. A
// finished game goes in a folder of its own in downloads, by console, which
// Library files into Games like any download: it can't write there itself. It
// clears the download away once it has the game.
//
// Its API (0.16.2): X-Api-Key with the key in .env; what it keeps secret comes
// back masked. SeerrNG asks with a key of its own (ROMARRNG_SEERR_KEY), good
// for requests alone.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

const (
	gameArr = "romarrng"

	// RomarrInbox is where ROMarrNG puts a finished game, in its console's
	// folder; RomarrRaw is its downloads' category in qBittorrent.
	RomarrInbox = "romarrng"
	RomarrRaw   = "romarrng-downloads"

	// What an ordinary person may do in SeerrNG once games are on: ask for one
	// (REQUEST), approved by itself (AUTO_APPROVE), with books as before.
	gamePermissions = bookPermissions + 32 + 128

	gameNoSites = "Prowlarr has no sites yet: add some there, then connect again"
)

func (w *Wirer) gameSteps() []step {
	if !w.has(gameArr) {
		return nil
	}
	out := []step{
		{"ROMarrNG knows the games of each console", w.romarrLists},
		{"ROMarrNG leaves finished downloads for Library", w.romarrFolder},
	}
	if w.has("prowlarr") {
		out = append(out, step{"ROMarrNG searches through Prowlarr", w.romarrProwlarr})
	}
	if w.has("qbittorrent") {
		out = append(out, step{"qBittorrent is the download client for ROMarrNG", w.romarrQbit})
	}
	if w.has(bookPage) {
		out = append(out, step{"SeerrNG sends game requests to ROMarrNG", w.gamePageAsks})
	}
	return out
}

// romarr is one call to its API; the first of a run waits for it to answer.
func (w *Wirer) romarr(ctx context.Context, method, path string, body, out any) error {
	key := strings.TrimSpace(w.Env["ROMARRNG_API_KEY"])
	if key == "" {
		return errors.New("no key for ROMarrNG in Settings (ROMARRNG_API_KEY): install it again to make one")
	}
	if err, ok := w.notUp[gameArr]; ok {
		return err
	}
	header := map[string]string{"X-Api-Key": key, "Content-Type": "application/json"}
	if w.keys[gameArr] == "" {
		deadline := time.Now().Add(w.Wait)
		for {
			err := w.send(ctx, gameArr, http.MethodGet, "/api/v1/config", header, nil, nil)
			if err == nil {
				break
			}
			var se *statusError
			if errors.As(err, &se) || time.Now().After(deadline) {
				if w.notUp != nil {
					w.notUp[gameArr] = err
				}
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
		if w.keys != nil {
			w.keys[gameArr] = key
		}
	}
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	return w.send(ctx, gameArr, method, path, header, data, out)
}

// romarrLists fetches the lists of games and has it read them. Many games come
// compressed, which no list can check: those are taken too.
func (w *Wirer) romarrLists(ctx context.Context) (string, string, error) {
	want := map[string]any{"dat_path": "/config/dats", "import_require_verified": false, "retain_downloads_after_import": false}
	var cfg map[string]any
	if err := w.romarr(ctx, http.MethodGet, "/api/v1/config", nil, &cfg); err != nil {
		return "", "", err
	}
	fetched, err := w.gameListsIn(ctx, w.Apps[gameArr].ConfigDir)
	if err != nil {
		return "", "", err
	}
	same := fetched == 0
	for k, v := range want {
		same = same && cfg[k] == v
	}
	if same {
		return "already", "", nil
	}
	return "done", "", w.romarr(ctx, http.MethodPut, "/api/v1/config", want, nil)
}

// romarrItems are its libraries, indexers or download clients.
func (w *Wirer) romarrItems(ctx context.Context, list string) ([]map[string]any, error) {
	var got struct {
		Items []map[string]any `json:"items"`
	}
	err := w.romarr(ctx, http.MethodGet, "/api/v1/"+list, nil, &got)
	return got.Items, err
}

func (w *Wirer) romarrFolder(ctx context.Context) (string, string, error) {
	if err := w.needleFolder(RomarrInbox); err != nil {
		return "", "", err
	}
	const path = "/downloads/" + RomarrInbox
	have, err := w.romarrItems(ctx, "library")
	if err != nil {
		return "", "", err
	}
	for _, l := range have {
		if strings.TrimRight(fmt.Sprint(l["path"]), "/") == path {
			return "already", "", nil
		}
	}
	return "done", "", w.romarr(ctx, http.MethodPost, "/api/v1/library",
		map[string]any{"type": "folder", "name": "Library", "path": path, "layout": "flat", "enable": true}, nil)
}

func (w *Wirer) romarrProwlarr(ctx context.Context) (string, string, error) {
	key, err := w.ready(ctx, "prowlarr")
	if err != nil {
		return "", "", err
	}
	have, err := w.romarrItems(ctx, "indexer")
	if err != nil {
		return "", "", err
	}
	at := w.Apps["prowlarr"].Internal
	for _, i := range have {
		if i["type"] == "prowlarr" && strings.TrimRight(fmt.Sprint(i["url"]), "/") == strings.TrimRight(at, "/") {
			return "already", "", nil
		}
	}
	var sites []resource
	if err := w.call(ctx, "prowlarr", key, http.MethodGet, "indexer", nil, &sites); err != nil {
		return "", "", err
	}
	if len(sites) == 0 {
		return "manual", gameNoSites, nil
	}
	return "done", "", w.romarr(ctx, http.MethodPost, "/api/v1/indexer",
		map[string]any{"type": "prowlarr", "name": "Prowlarr", "enable": true, "url": at, "api_key": key}, nil)
}

func (w *Wirer) romarrQbit(ctx context.Context) (string, string, error) {
	if w.Env["QBITTORRENT_PASSWORD"] == "" {
		return "manual", qbitSignInHelp, nil
	}
	have, err := w.romarrItems(ctx, "downloadclient")
	if err != nil {
		return "", "", err
	}
	for _, c := range have {
		if c["category"] == RomarrRaw && c["ok"] == true {
			return "already", "", nil
		}
	}
	host, port := hostPort(w.Apps["qbittorrent"].Internal)
	user, _ := w.bookClient()["username"].(string)
	want := map[string]any{"type": "qbittorrent", "name": "qBittorrent", "enable": true, "host": host, "port": port,
		"username": user, "password": w.Env["QBITTORRENT_PASSWORD"], "category": RomarrRaw}
	for _, c := range have {
		if c["category"] == RomarrRaw { // its password or address changed since
			return "done", "", w.romarr(ctx, http.MethodPut, fmt.Sprintf("/api/v1/downloadclient/%v", c["id"]), want, nil)
		}
	}
	return "done", "", w.romarr(ctx, http.MethodPost, "/api/v1/downloadclient", want, nil)
}

// gamePageKey is the key SeerrNG saved for ROMarrNG, from its settings file.
func (w *Wirer) gamePageKey() string {
	data, err := lockedfile.ReadIn(w.Apps[bookPage].ConfigDir, "settings.json")
	if err != nil {
		return ""
	}
	var saved struct {
		Software struct {
			Romarr struct {
				APIKey string `json:"apiKey"`
			} `json:"romarr"`
		} `json:"softwareAcquisition"`
	}
	_ = json.Unmarshal(data, &saved)
	return saved.Software.Romarr.APIKey
}

// gamePageAsks has SeerrNG hand game requests to ROMarrNG, and shows games on
// its page the first time: what the household turns off after that stays off.
func (w *Wirer) gamePageAsks(ctx context.Context) (string, string, error) {
	skey, initialized, err := w.seerrKeyOf(bookPage)
	if err != nil {
		return "", "", err
	}
	if !initialized || skey == "" {
		return "manual", w.signInByHand(bookPage), nil
	}
	ask := strings.TrimSpace(w.Env["ROMARRNG_SEERR_KEY"])
	if ask == "" {
		return "manual", "no key for it in Settings (ROMARRNG_SEERR_KEY): install ROMarrNG again to make one", nil
	}
	if err := w.romarr(ctx, http.MethodGet, "/api/v1/config", nil, nil); err != nil {
		return "", "", err
	}
	header := map[string]string{"X-Api-Key": skey, "Content-Type": "application/json"}
	page := func(method, path string, body, out any) error {
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		return w.send(ctx, bookPage, method, "/api/v1"+path, header, data, out)
	}
	var cur struct {
		Romarr struct {
			Hostname string  `json:"hostname"`
			Port     float64 `json:"port"`
		} `json:"romarr"`
		Provider string            `json:"emulationCatalogProvider"`
		Groups   map[string]string `json:"emulationSystemGroups"`
	}
	if err := page(http.MethodGet, "/settings/software-acquisition", nil, &cur); err != nil {
		return "", "", err
	}
	host, port := hostPort(w.Apps[gameArr].Internal)
	first := cur.Romarr.Hostname == ""
	groups, missing := map[string]string{}, false
	for k, v := range cur.Groups {
		groups[k] = v
	}
	for _, c := range GameConsoles() {
		if groups[c] == "" {
			groups[c], missing = "retro", true
		}
	}
	if !missing && cur.Romarr.Hostname == host && int(cur.Romarr.Port) == port && cur.Provider == "romarr-dat" && w.gamePageKey() == ask {
		return "already", "", nil
	}
	if err := page(http.MethodPut, "/settings/software-acquisition", map[string]any{
		"romarr":                   map[string]any{"hostname": host, "port": port, "useSsl": false, "baseUrl": "", "apiKey": ask},
		"emulationCatalogProvider": "romarr-dat", "emulationSystemGroups": groups}, nil); err != nil {
		return "", "", err
	}
	if first {
		if err := w.showGames(page); err != nil {
			return "", "", err
		}
	}
	return "done", "", nil
}

// showGames turns games on for everyone: on the page, for people who join
// later, and for those already there whose rights are as Connect apps set them.
func (w *Wirer) showGames(page func(method, path string, body, out any) error) error {
	var main struct {
		Title   string          `json:"applicationTitle"`
		Rights  int64           `json:"defaultPermissions"`
		Enabled map[string]bool `json:"enabledMediaCategories"`
		Default map[string]bool `json:"defaultEnabledMediaCategories"`
	}
	if err := page(http.MethodGet, "/settings/main", nil, &main); err != nil {
		return err
	}
	if _, ok := main.Enabled["retro"]; !ok {
		return errors.New("SeerrNG has no games to turn on: its settings have changed")
	}
	if main.Default == nil {
		main.Default = map[string]bool{}
	}
	main.Enabled["retro"], main.Default["retro"] = true, true
	body := map[string]any{"enabledMediaCategories": main.Enabled, "defaultEnabledMediaCategories": main.Default}
	if main.Title == "Books" {
		body["applicationTitle"] = "Requests"
	}
	if main.Rights == bookPermissions {
		body["defaultPermissions"] = gamePermissions
	}
	if err := page(http.MethodPost, "/settings/main", body, nil); err != nil {
		return err
	}
	var people struct {
		Results []struct {
			ID          int   `json:"id"`
			Permissions int64 `json:"permissions"`
		} `json:"results"`
	}
	if err := page(http.MethodGet, "/user?take=100", nil, &people); err != nil {
		return err
	}
	var ids []int
	for _, p := range people.Results {
		if p.Permissions == bookPermissions {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return page(http.MethodPut, "/user", map[string]any{"ids": ids, "permissions": gamePermissions}, nil)
}
