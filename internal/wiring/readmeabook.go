package wiring

// ReadMeABook takes audiobook requests: a title is searched in Audible's
// catalog, found through Prowlarr, and downloaded by qBittorrent. It copies
// a finished book, tagged, into a folder of its own in downloads
// (DOWNLOADS_ROOT/readmeabook-audiobooks), which Library files into
// Audiobooks like any download; it can't write there itself. Audiobookshelf
// tells it what the household has.
//
// Its API (v1.4, src/app/api): the first account and every setting go in one
// call to /api/setup/complete, once; after that each setting is an admin's,
// under /api/admin/settings, with a token from /api/auth/admin/login sent as
// a Bearer token. A key it keeps comes back masked.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	// BookInbox is where it puts a finished audiobook, which the inbox
	// files: Library reads "audiobook" in the path as one. BookRaw is
	// qBittorrent's folder for its downloads, which the inbox leaves to it.
	BookInbox = "readmeabook-audiobooks"
	BookRaw   = "readmeabook-downloads"

	bookID        = "readmeabook"
	bookInboxPath = "/downloads/" + BookInbox
	bookRawPath   = "/downloads/" + BookRaw
	// One folder a book, straight in its folder: the inbox takes each as
	// one download. Author and title are in the files' tags too.
	bookFolders = "{primaryAuthor} - {title} {asin}"
	// The id qBittorrent is saved under: fixed, so a later run finds it.
	bookClientID = "0d9c1f4e-6a1b-4c1e-9f0a-5c3e2b7d1b01"
	// Its copy is made, so the download may go once qBittorrent has shared
	// it for a second (it stops at once, qbitPrefs): 0 would keep it forever.
	bookShareMinutes = 0.01

	bookSignInHelp = "its first account was made by hand: put that account's password in Settings (READMEABOOK_PASSWORD, and READMEABOOK_USER if it isn't admin), then connect again"
)

// errBookNoSession: the steps after the first need its sign-in.
var errBookNoSession = errors.New("ReadMeABook couldn't be signed in to (see its first link)")

// bookSteps are ReadMeABook's links.
func (w *Wirer) bookSteps() []step {
	if !w.has(bookID) {
		return nil
	}
	out := []step{
		{"ReadMeABook signs in with the login in Sign-in details", w.bookAccount},
	}
	if w.has("audiobookshelf", "prowlarr", "qbittorrent") {
		out = append(out,
			step{"ReadMeABook files into its folder in downloads", w.bookFolder},
			step{"ReadMeABook knows the audiobooks you have", w.bookShelf},
			step{"ReadMeABook searches through Prowlarr", w.bookProwlarr},
			step{"ReadMeABook fetches books with qBittorrent", w.bookQbit})
	}
	return out
}

func (w *Wirer) bookUser() string {
	if u := strings.TrimSpace(w.Env["READMEABOOK_USER"]); u != "" {
		return u
	}
	return "admin"
}

// bookAccount makes ReadMeABook's first account with the login in .env and
// sets it up whole (its API takes both in one call, once), or signs in.
func (w *Wirer) bookAccount(ctx context.Context) (string, string, error) {
	var missing []string
	for _, a := range []struct{ id, name string }{{"audiobookshelf", "Audiobookshelf"}, {"prowlarr", "Prowlarr"}, {"qbittorrent", "qBittorrent"}} {
		if !w.has(a.id) {
			missing = append(missing, a.name)
		}
	}
	if len(missing) > 0 {
		return "manual", "it needs " + strings.Join(missing, ", ") + " running: start or install them, then connect again", nil
	}
	if err := w.bookUp(ctx); err != nil {
		return "", "", err
	}
	password := w.Env["READMEABOOK_PASSWORD"]
	if password == "" {
		return "manual", "no ReadMeABook password in Sign-in details (READMEABOOK_PASSWORD): install ReadMeABook again to make one", nil
	}
	var st struct {
		SetupComplete bool `json:"setupComplete"`
	}
	if err := w.bookSend(ctx, "", http.MethodGet, "/api/setup/status", nil, &st); err != nil {
		return "", "", err
	}
	var got struct {
		AccessToken string `json:"accessToken"`
	}
	if !st.SetupComplete {
		body, manual, err := w.bookSetup(ctx, password)
		if err != nil || manual != "" {
			return "manual", manual, err
		}
		if err := w.bookSend(ctx, "", http.MethodPost, "/api/setup/complete", body, &got); err != nil {
			return "", "", err
		}
		if got.AccessToken == "" {
			return "", "", errors.New("ReadMeABook was set up but gave no sign-in")
		}
		w.bookToken = got.AccessToken
		return "done", "", nil
	}
	err := w.bookSend(ctx, "", http.MethodPost, "/api/auth/admin/login", map[string]string{"username": w.bookUser(), "password": password}, &got)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusUnauthorized {
		return "manual", bookSignInHelp, nil
	}
	if err != nil {
		return "", "", err
	}
	if got.AccessToken == "" {
		return "", "", errors.New("ReadMeABook signed in but gave no sign-in token")
	}
	w.bookToken = got.AccessToken
	return "already", "", nil
}

// bookSetup is its first setup, whole. What it can't do without is said
// (manual), as its call takes all of it or nothing.
func (w *Wirer) bookSetup(ctx context.Context, password string) (body map[string]any, manual string, err error) {
	if w.Env["QBITTORRENT_PASSWORD"] == "" {
		return nil, qbitSignInHelp, nil
	}
	library, manual, err := w.bookLibrary(ctx)
	if err != nil || manual != "" {
		return nil, manual, err
	}
	key, sites, err := w.bookSites(ctx)
	if err != nil {
		return nil, "", err
	}
	if len(sites) == 0 {
		return nil, bookNoSites, nil
	}
	if err := w.bookFoldersThere(); err != nil {
		return nil, "", err
	}
	paths := bookPaths()
	return map[string]any{
		"backendMode":    "audiobookshelf",
		"audibleRegion":  "us",
		"admin":          map[string]string{"username": w.bookUser(), "password": password},
		"authMethod":     "manual",
		"registration":   map[string]bool{"require_admin_approval": true},
		"audiobookshelf": map[string]any{"server_url": w.Apps["audiobookshelf"].Internal, "api_token": w.Env["AUDIOBOOKSHELF_API_KEY"], "library_id": library, "trigger_scan_after_import": false},
		"prowlarr":       map[string]any{"url": w.Apps["prowlarr"].Internal, "api_key": key, "indexers": sites},
		"downloadClient": []any{w.bookClient()},
		"paths": map[string]any{"download_dir": paths["downloadDir"], "media_dir": paths["mediaDir"], "metadata_tagging_enabled": true,
			"chapter_merging_enabled": false, "plex_format_coercion_enabled": true},
	}, "", nil
}

const bookNoSites = "Prowlarr has no site to search yet: add one in Prowlarr, then connect again"

// bookUp waits until ReadMeABook answers; one that never does is remembered
// for the run.
func (w *Wirer) bookUp(ctx context.Context) error {
	if err, ok := w.notUp[bookID]; ok {
		return err
	}
	deadline := time.Now().Add(w.Wait)
	for {
		err := w.bookSend(ctx, "", http.MethodGet, "/api/health", nil, nil)
		if err == nil {
			return nil
		}
		left := time.Until(deadline)
		if left <= 0 {
			err = fmt.Errorf("ReadMeABook did not answer within %s (%v)", w.Wait, err)
			if w.notUp != nil {
				w.notUp[bookID] = err
			}
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(left, 2*time.Second)):
		}
	}
}

// bookLibrary is the id of Audiobookshelf's audiobook library: the one that
// has /audiobooks, else its first of books.
func (w *Wirer) bookLibrary(ctx context.Context) (id, manual string, err error) {
	key := w.Env["AUDIOBOOKSHELF_API_KEY"]
	if key == "" {
		return "", "no Audiobookshelf key in Settings (AUDIOBOOKSHELF_API_KEY): make one in Audiobookshelf under Settings, API Keys, save it, then connect again", nil
	}
	var got struct {
		Libraries []struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
			Folders   []struct {
				FullPath string `json:"fullPath"`
			} `json:"folders"`
		} `json:"libraries"`
	}
	err = w.send(ctx, "audiobookshelf", http.MethodGet, "/api/libraries", map[string]string{"Authorization": "Bearer " + key}, nil, &got)
	var se *statusError
	if errors.As(err, &se) && (se.code == http.StatusUnauthorized || se.code == http.StatusForbidden) {
		return "", "Audiobookshelf refused its key (AUDIOBOOKSHELF_API_KEY): make a new one under Settings, API Keys, save it, then connect again", nil
	}
	if err != nil {
		return "", "", err
	}
	for _, l := range got.Libraries {
		if l.MediaType != "book" {
			continue
		}
		if id == "" {
			id = l.ID
		}
		for _, f := range l.Folders {
			if strings.HasPrefix(f.FullPath+"/", "/audiobooks/") {
				return l.ID, "", nil
			}
		}
	}
	if id == "" {
		return "", "Audiobookshelf has no audiobook library yet: add one there with the folder /audiobooks, then connect again", nil
	}
	return id, "", nil
}

// bookSites are Prowlarr's torrent sites that are on, as ReadMeABook keeps
// them, and Prowlarr's key. Usenet's are left out: it downloads with
// qBittorrent alone.
func (w *Wirer) bookSites(ctx context.Context) (key string, sites []map[string]any, err error) {
	if key, err = w.ready(ctx, "prowlarr"); err != nil {
		return "", nil, err
	}
	var got []struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Protocol string `json:"protocol"`
		Enable   bool   `json:"enable"`
	}
	if err := w.send(ctx, "prowlarr", http.MethodGet, "/api/v1/indexer", map[string]string{"X-Api-Key": key}, nil, &got); err != nil {
		return "", nil, err
	}
	for _, s := range got {
		if s.Enable && s.Protocol == "torrent" {
			sites = append(sites, map[string]any{"id": s.ID, "name": s.Name, "protocol": s.Protocol, "enabled": true,
				"priority": 10, "rssEnabled": true, "seedingTimeMinutes": bookShareMinutes})
		}
	}
	return key, sites, nil
}

func (w *Wirer) bookClient() map[string]any {
	user := w.Env["QBITTORRENT_USER"]
	if user == "" {
		user = "admin"
	}
	return map[string]any{"id": bookClientID, "type": "qbittorrent", "name": "qBittorrent", "enabled": true,
		"url": w.Apps["qbittorrent"].Internal, "username": user, "password": w.Env["QBITTORRENT_PASSWORD"], "category": bookID}
}

// bookPaths are the folders and how a book's own is named.
func bookPaths() map[string]any {
	return map[string]any{"downloadDir": bookRawPath, "mediaDir": bookInboxPath, "audiobookPathTemplate": bookFolders, "metadataTaggingEnabled": true}
}

func (w *Wirer) bookFoldersThere() error {
	for _, n := range []string{BookInbox, BookRaw} {
		if err := w.needleFolder(n); err != nil {
			return err
		}
	}
	return nil
}

// bookSettings are its settings as it gives them back, keys masked.
func (w *Wirer) bookSettings(ctx context.Context) (map[string]any, error) {
	var cur map[string]any
	return cur, w.bookCall(ctx, http.MethodGet, "/api/admin/settings", nil, &cur)
}

func section(cur map[string]any, name string) map[string]any {
	m, _ := cur[name].(map[string]any)
	return m
}

// bookFolder keeps its two folders, and one folder a book. What else is set
// there (chapters merged, file names) stays as the household has it: a save
// takes them all, and gives those left out their own defaults.
func (w *Wirer) bookFolder(ctx context.Context) (string, string, error) {
	if err := w.bookFoldersThere(); err != nil {
		return "", "", err
	}
	cur, err := w.bookSettings(ctx)
	if err != nil {
		return "", "", err
	}
	save, changed := map[string]any{}, false
	for _, k := range []string{"ebookPathTemplate", "chapterMergingEnabled", "plexFormatCoercionEnabled", "fileRenameEnabled", "fileRenameTemplate"} {
		if v, ok := section(cur, "paths")[k]; ok && v != nil {
			save[k] = v
		}
	}
	for k, v := range bookPaths() {
		save[k] = v
		changed = changed || section(cur, "paths")[k] != v
	}
	// It copies: a link would be the same file, tagged under qBittorrent.
	if p, ok := section(cur, "paths")["filePlacement"]; ok && p != "copy" {
		save["filePlacement"], changed = "copy", true
	}
	if !changed {
		return "already", "", nil
	}
	return "done", "", w.bookCall(ctx, http.MethodPut, "/api/admin/settings/paths", save, nil)
}

// bookShelf has it read what the household has from Audiobookshelf.
func (w *Wirer) bookShelf(ctx context.Context) (string, string, error) {
	if w.bookToken == "" {
		return "", "", errBookNoSession
	}
	library, manual, err := w.bookLibrary(ctx)
	if err != nil || manual != "" {
		return "manual", manual, err
	}
	cur, err := w.bookSettings(ctx)
	if err != nil {
		return "", "", err
	}
	s := section(cur, "audiobookshelf")
	if s["serverUrl"] == w.Apps["audiobookshelf"].Internal && s["libraryId"] == library &&
		w.bookCall(ctx, http.MethodGet, "/api/admin/settings/audiobookshelf/libraries", nil, nil) == nil {
		return "already", "", nil
	}
	save := map[string]any{"serverUrl": w.Apps["audiobookshelf"].Internal, "apiToken": w.Env["AUDIOBOOKSHELF_API_KEY"], "libraryId": library,
		"triggerScanAfterImport": s["triggerScanAfterImport"] == true}
	return "done", "", w.bookCall(ctx, http.MethodPut, "/api/admin/settings/audiobookshelf", save, nil)
}

// bookProwlarr has it search the sites Prowlarr has now. One the household
// took out in ReadMeABook and Prowlarr still has comes back; how each is
// set there stays.
func (w *Wirer) bookProwlarr(ctx context.Context) (string, string, error) {
	if w.bookToken == "" {
		return "", "", errBookNoSession
	}
	key, sites, err := w.bookSites(ctx)
	if err != nil {
		return "", "", err
	}
	if len(sites) == 0 {
		return "manual", bookNoSites, nil
	}
	cur, err := w.bookSettings(ctx)
	if err != nil {
		return "", "", err
	}
	const path = "/api/admin/settings/prowlarr/indexers"
	var has struct {
		Indexers []map[string]any `json:"indexers"`
	}
	state := "already"
	if section(cur, "prowlarr")["url"] != w.Apps["prowlarr"].Internal || w.bookCall(ctx, http.MethodGet, path, nil, &has) != nil {
		if err := w.bookCall(ctx, http.MethodPut, "/api/admin/settings/prowlarr", map[string]string{"url": w.Apps["prowlarr"].Internal, "apiKey": key}, nil); err != nil {
			return "", "", err
		}
		if err := w.bookCall(ctx, http.MethodGet, path, nil, &has); err != nil {
			return "", "", err
		}
		state = "done"
	}
	on := map[string]map[string]any{}
	for _, i := range has.Indexers {
		if i["isAdded"] == true {
			on[fmt.Sprint(i["id"])] = i
		}
	}
	var names []string
	for n, s := range sites {
		if mine, ok := on[fmt.Sprint(s["id"])]; ok {
			sites[n] = mine
			continue
		}
		names = append(names, fmt.Sprint(s["name"]))
	}
	if len(names) == 0 && len(on) == len(sites) {
		return state, "", nil
	}
	if err := w.bookCall(ctx, http.MethodPut, path, map[string]any{"indexers": sites}, nil); err != nil {
		return "", "", err
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "done", "", nil
	}
	return "done", "added " + strings.Join(names, ", "), nil
}

// bookQbit has it download with qBittorrent, under a category of its own.
func (w *Wirer) bookQbit(ctx context.Context) (string, string, error) {
	if w.bookToken == "" {
		return "", "", errBookNoSession
	}
	if w.Env["QBITTORRENT_PASSWORD"] == "" {
		return "manual", qbitSignInHelp, nil
	}
	const path = "/api/admin/settings/download-clients"
	var got struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := w.bookCall(ctx, http.MethodGet, path, nil, &got); err != nil {
		return "", "", err
	}
	want := w.bookClient()
	for _, c := range got.Clients {
		if c["type"] != "qbittorrent" {
			if c["type"] == "transmission" || c["type"] == "deluge" {
				return "manual", fmt.Sprintf("it downloads with %v, set by hand: remove that in ReadMeABook, then connect again", c["name"]), nil
			}
			continue
		}
		id, _ := c["id"].(string)
		if id == "" {
			return "", "", errors.New("ReadMeABook lists qBittorrent without an id")
		}
		test := map[string]any{"clientId": id, "type": "qbittorrent", "url": want["url"], "username": want["username"], "password": want["password"]}
		if c["url"] == want["url"] && c["username"] == want["username"] && c["enabled"] == true {
			// Sent without a password, its test uses the one it keeps.
			delete(test, "password")
			var t struct {
				Success bool `json:"success"`
			}
			if w.bookCall(ctx, http.MethodPost, path+"/test", test, &t) == nil && t.Success {
				return "already", "", nil
			}
		}
		return "done", "", w.bookCall(ctx, http.MethodPut, path+"/"+id, map[string]any{"enabled": true, "url": want["url"], "username": want["username"], "password": want["password"]}, nil)
	}
	return "done", "", w.bookCall(ctx, http.MethodPost, path, want, nil)
}

// bookCall is one admin request, with the run's sign-in.
func (w *Wirer) bookCall(ctx context.Context, method, path string, body, out any) error {
	if w.bookToken == "" {
		return errBookNoSession
	}
	return w.bookSend(ctx, w.bookToken, method, path, body, out)
}

// bookSend is one request to ReadMeABook, signed in when token is set.
func (w *Wirer) bookSend(ctx context.Context, token, method, path string, body, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	header := map[string]string{"Content-Type": "application/json", "Accept": "application/json"}
	if token != "" {
		header["Authorization"] = "Bearer " + token
	}
	return w.send(ctx, bookID, method, path, header, data, out)
}

// bookRefusal reads ReadMeABook's own refusal, {"error": "why"}.
func bookRefusal(data []byte) string {
	var e struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil {
		if s, ok := e.Error.(string); ok {
			return s
		}
	}
	return ""
}
