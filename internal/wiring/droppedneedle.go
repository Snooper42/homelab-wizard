package wiring

// DroppedNeedle takes music requests and fetches them from slskd, and from
// Usenet through SABnzbd and Prowlarr. It always moves what it fetches into
// a library folder of its own, renamed: here that is a folder in downloads
// (DOWNLOADS_ROOT/droppedneedle), which Library files into Music like any
// download (the owner, Dec 18). Music is mounted read only, so it knows
// what the household owns and can never write there.
//
// Its API (v3.4, server/openapi/openapi.json): every setting is an admin's,
// under /api/v3/settings, with a session token from /api/v3/auth/setup (the
// first account) or /api/v3/auth/login, sent as a Bearer token. A key it
// keeps comes back masked, and a masked key sent back keeps the stored one.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// NeedleInbox is DroppedNeedle's own folder in downloads, which the
	// inbox files; NeedleUsenet is SABnzbd's folder for its downloads, and
	// NeedleSoulseek slskd's, both of which the inbox leaves to it.
	NeedleInbox    = "droppedneedle"
	NeedleUsenet   = "droppedneedle-usenet"
	NeedleSoulseek = "soulseek"

	// Where its container sees them (compose: DOWNLOADS_ROOT at /data,
	// Music at /music, read only).
	needleInboxPath = "/data/" + NeedleInbox
	needleMusicPath = "/music"
	needleSabMount  = "/data"
	needleSabCat    = "droppedneedle"

	// The ids its two library folders are saved under: fixed, so a later
	// run finds the ones it made.
	needleInboxID = "0d9c1f4e-6a1b-4c1e-9f0a-5c3e2b7d1a01"
	needleMusicID = "0d9c1f4e-6a1b-4c1e-9f0a-5c3e2b7d1a02"
)

// needleSteps are DroppedNeedle's links, after the download clients'.
func (w *Wirer) needleSteps() []step {
	if !w.has("droppedneedle") {
		return nil
	}
	out := []step{
		{"DroppedNeedle signs in with the login in Sign-in details", w.needleAccount},
		{"DroppedNeedle files into its folder in downloads, and only reads Music", w.needleLibrary},
		{"DroppedNeedle never upgrades, and fetches what Library keeps", w.needlePolicy},
	}
	if w.has("slskd") {
		out = append(out, step{"DroppedNeedle asks slskd for songs", w.needleSlskd})
	}
	if w.has("sabnzbd", "prowlarr") {
		out = append(out, step{"DroppedNeedle searches Usenet through Prowlarr", w.needleProwlarr})
		out = append(out, step{"DroppedNeedle sends Usenet downloads to SABnzbd", w.needleSab})
	}
	if w.has("navidrome") && w.Env["NAVIDROME_ADMIN_USER"] != "" && w.Env["NAVIDROME_ADMIN_PASSWORD"] != "" {
		out = append(out, step{"DroppedNeedle plays through Navidrome", w.needleNavidrome})
	}
	return out
}

// needleUser is the login's user name.
func (w *Wirer) needleUser() string {
	if u := strings.TrimSpace(w.Env["DROPPEDNEEDLE_USER"]); u != "" {
		return u
	}
	return "admin"
}

const needleSignInHelp = "its first account was made by hand: put that account's password in Settings (DROPPEDNEEDLE_PASSWORD, and DROPPEDNEEDLE_USER if it isn't admin), then connect again"

// errNeedleNoSession: the steps after the first need its sign-in.
var errNeedleNoSession = errors.New("DroppedNeedle couldn't be signed in to (see its first link)")

// needleAccount makes DroppedNeedle's first account with the login in .env,
// or signs in with it. One made by hand keeps its own: its password goes in
// .env.
func (w *Wirer) needleAccount(ctx context.Context) (string, string, error) {
	if err := w.needleUp(ctx); err != nil {
		return "", "", err
	}
	password := w.Env["DROPPEDNEEDLE_PASSWORD"]
	if password == "" {
		return "manual", "no DroppedNeedle password in Sign-in details (DROPPEDNEEDLE_PASSWORD): install DroppedNeedle again to make one", nil
	}
	var st struct {
		SetupRequired bool `json:"setup_required"`
		CodeRequired  bool `json:"code_required"`
	}
	if err := w.needleSend(ctx, "", http.MethodGet, "/api/v3/auth/setup/status", nil, &st); err != nil {
		return "", "", err
	}
	creds := map[string]string{"username": w.needleUser(), "password": password, "transport": "bearer"}
	var got struct {
		Token string `json:"token"`
	}
	if st.SetupRequired {
		if st.CodeRequired {
			// A v2 backup it kept asks for the code from its log, which
			// only someone reading the log should type.
			return "manual", "it asks for the code in its log: open its page and make the first account with the login in Sign-in details", nil
		}
		if err := w.needleSend(ctx, "", http.MethodPost, "/api/v3/auth/setup", creds, &got); err != nil {
			return "", "", err
		}
		if got.Token == "" {
			return "", "", errors.New("DroppedNeedle made the account but gave no sign-in")
		}
		w.needleToken = got.Token
		return "done", "", nil
	}
	err := w.needleSend(ctx, "", http.MethodPost, "/api/v3/auth/login", creds, &got)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusUnauthorized {
		return "manual", needleSignInHelp, nil
	}
	if err != nil {
		return "", "", err
	}
	if got.Token == "" {
		return "", "", errors.New("DroppedNeedle signed in but gave no sign-in token")
	}
	w.needleToken = got.Token
	return "already", "", nil
}

// needleUp waits until DroppedNeedle answers (its /health, which needs no
// sign-in); one that never does is remembered for the run.
func (w *Wirer) needleUp(ctx context.Context) error {
	const id = "droppedneedle"
	if err, ok := w.notUp[id]; ok {
		return err
	}
	deadline := time.Now().Add(w.Wait)
	for {
		err := w.needleSend(ctx, "", http.MethodGet, "/health", nil, nil)
		if err == nil {
			return nil
		}
		left := time.Until(deadline)
		if left <= 0 {
			err = fmt.Errorf("DroppedNeedle did not answer within %s (%v)", w.Wait, err)
			if w.notUp != nil {
				w.notUp[id] = err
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

// needleCall is one admin request, with the run's sign-in.
func (w *Wirer) needleCall(ctx context.Context, method, path string, body, out any) error {
	if w.needleToken == "" {
		return errNeedleNoSession
	}
	return w.needleSend(ctx, w.needleToken, method, path, body, out)
}

// needleSend is one request to DroppedNeedle, signed in when token is set.
// Its refusals say why in {"error": {"code", "message"}}.
func (w *Wirer) needleSend(ctx context.Context, token, method, path string, body, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	header := map[string]string{"Content-Type": "application/json", "Accept": "application/json"}
	if token != "" {
		header["Authorization"] = "Bearer " + token
	}
	return w.send(ctx, "droppedneedle", method, path, header, data, out)
}

// needleLibrary sets its library folders: its folder in downloads first,
// where it files what it fetches (it files into the first folder it may
// identify by itself), then Music, read only, which it only reads. Its own
// tag writing on import is off: Library tags what it files.
func (w *Wirer) needleLibrary(ctx context.Context) (string, string, error) {
	if err := w.needleFolder(NeedleInbox); err != nil {
		return "", "", err
	}
	var cur resource
	if err := w.needleCall(ctx, http.MethodGet, "/api/v3/settings/library", nil, &cur); err != nil {
		return "", "", err
	}
	revision, _ := cur["policy_revision"].(string)
	settings := needleLibraryKeep(cur)
	before, _ := json.Marshal(settings)

	var roots []any
	inbox := map[string]any{"id": needleInboxID, "label": "Downloads for Library", "path": needleInboxPath, "policy": "automatic", "rules": []any{}}
	music := map[string]any{"id": needleMusicID, "label": "Music", "path": needleMusicPath, "policy": "local_metadata", "rules": []any{}}
	if list, ok := settings["library_roots"].([]any); ok {
		for _, r := range list {
			root, _ := r.(map[string]any)
			switch root["path"] {
			case needleInboxPath:
				root["policy"] = "automatic"
				inbox = root
			case needleMusicPath:
				music = root // how it identifies Music is the household's to change
			default:
				roots = append(roots, r)
			}
		}
	}
	settings["library_roots"] = append([]any{inbox, music}, roots...)
	settings["enabled"] = true
	settings["import_write_tags"] = false
	settings["import_embed_artwork"] = false
	settings["import_external_cover"] = false
	after, _ := json.Marshal(settings)
	if bytes.Equal(before, after) {
		return "already", "", nil
	}
	save := map[string]any{"settings": settings, "expected_policy_revision": revision}
	if err := w.needleCall(ctx, http.MethodPut, "/api/v3/settings/library", save, nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}

// needleLibraryKeys are LibrarySettings' own fields: the GET adds what it
// worked out (its revision, a naming example), which a save refuses.
var needleLibraryKeys = []string{"acoustid_api_key", "acoustid_user_key", "enabled", "import_embed_artwork", "import_external_cover",
	"import_move_sidecars", "import_write_tags", "library_roots", "naming_script", "staging_path"}

func needleLibraryKeep(cur resource) map[string]any {
	out := map[string]any{}
	for _, k := range needleLibraryKeys {
		if v, ok := cur[k]; ok {
			out[k] = v
		}
	}
	return out
}

// needleFolder makes one of its folders in downloads, only inside a
// downloads folder that is there: never on a drive that isn't plugged in.
func (w *Wirer) needleFolder(name string) error {
	root := strings.TrimSpace(w.Env["DOWNLOADS_ROOT"])
	if root == "" {
		return nil // the compose file's own default: the container makes nothing, nor do we
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return fmt.Errorf("the downloads folder (%s) isn't there: plug in the media drive, then connect again", root)
	}
	return os.MkdirAll(filepath.Join(root, name), 0o755)
}

// needleRecipe is what it fetches, best first: what Library keeps. Library
// stores new lossless music as 256k AAC (TIDY_SHRINK_LOSSLESS, on unless
// false), so MP3 at 256k or more comes first and lossless last; with
// lossless kept, lossless first.
func (w *Wirer) needleRecipe() []any {
	mp3 := []any{
		map[string]any{"format": "mp3", "quality": "320_plus"},
		map[string]any{"format": "mp3", "quality": "256_319"},
	}
	flac := map[string]any{"format": "flac", "quality": "cd"}
	if strings.EqualFold(strings.TrimSpace(w.Env["TIDY_SHRINK_LOSSLESS"]), "false") {
		return append([]any{flac}, mp3...)
	}
	return append(mp3, flac)
}

// needlePolicy keeps its upgrades off (an upgrade replaces a file it filed,
// which Library has filed since) and its quality list Library's.
func (w *Wirer) needlePolicy(ctx context.Context) (string, string, error) {
	var cur resource
	if err := w.needleCall(ctx, http.MethodGet, "/api/v3/settings/download-clients/policy", nil, &cur); err != nil {
		return "", "", err
	}
	// The view adds its verdict on the list, which a save refuses.
	delete(cur, "quality_recipe_status")
	delete(cur, "quality_recipe_error")
	want := w.needleRecipe()
	same := cur["upgrade_allowed"] == false && cur["background_upgrade_scan_enabled"] == false && needleSameRecipe(cur["quality_recipe"], want)
	if same {
		return "already", "", nil
	}
	cur["upgrade_allowed"] = false
	cur["background_upgrade_scan_enabled"] = false
	cur["quality_recipe"] = want
	if err := w.needleCall(ctx, http.MethodPut, "/api/v3/settings/download-clients/policy", cur, nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}

// needleSameRecipe is whether its list is want, in order, by format and
// quality.
func needleSameRecipe(have any, want []any) bool {
	list, ok := have.([]any)
	if !ok || len(list) != len(want) {
		return false
	}
	for i, h := range list {
		hm, _ := h.(map[string]any)
		wm := want[i].(map[string]any)
		if hm["format"] != wm["format"] || hm["quality"] != wm["quality"] {
			return false
		}
	}
	return true
}

// needleConnect saves one of its connections (slskd, SABnzbd, Prowlarr) at
// path, unless the saved one is already on want's address and its test
// passes with the key it keeps.
func (w *Wirer) needleConnect(ctx context.Context, path, test string, want map[string]any, urlField string) (string, string, error) {
	var cur resource
	if err := w.needleCall(ctx, http.MethodGet, path, nil, &cur); err != nil {
		return "", "", err
	}
	same := cur["enabled"] == true && strings.TrimRight(fmt.Sprint(cur[urlField]), "/") == strings.TrimRight(fmt.Sprint(want[urlField]), "/")
	for k, v := range want {
		if k != "api_key" && k != urlField && k != "enabled" && fmt.Sprint(cur[k]) != fmt.Sprint(v) {
			same = false
		}
	}
	if same && test != "" {
		var t struct {
			Valid bool `json:"valid"`
		}
		if err := w.needleCall(ctx, http.MethodPost, test, cur, &t); err == nil && t.Valid {
			return "already", "", nil
		}
	}
	if err := w.needleCall(ctx, http.MethodPut, path, want, nil); err != nil {
		return "", "", err
	}
	if test != "" {
		var t struct {
			Valid   bool   `json:"valid"`
			Message string `json:"message"`
		}
		if err := w.needleCall(ctx, http.MethodPost, test, want, &t); err != nil {
			return "", "", err
		}
		if !t.Valid {
			return "", "", fmt.Errorf("saved, but DroppedNeedle's test failed: %s", cmpOr(t.Message, "no reason given"))
		}
	}
	return "done", "", nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// needleSlskd connects slskd, at Gluetun (slskd has no network of its
// own), with the key slskd starts with (SLSKD_API_KEY). Where slskd's
// finished songs are is the container's (SLSKD_DOWNLOADS_PATH).
func (w *Wirer) needleSlskd(ctx context.Context) (string, string, error) {
	key := w.Env["SLSKD_API_KEY"]
	if key == "" {
		return "manual", "no slskd key in Settings (SLSKD_API_KEY): install slskd again to make one, then connect again", nil
	}
	want := map[string]any{"enabled": true, "url": w.Apps["slskd"].Internal, "api_key": key, "downloads_subpath": "", "slskd_incomplete_mount": ""}
	return w.needleConnect(ctx, "/api/v3/settings/download-client/config", "/api/v3/settings/download-client/test", want, "url")
}

// needleProwlarr has it search Usenet through Prowlarr's indexers.
func (w *Wirer) needleProwlarr(ctx context.Context) (string, string, error) {
	key, err := w.ready(ctx, "prowlarr")
	if err != nil {
		return "", "", err
	}
	want := map[string]any{"enabled": true, "url": w.Apps["prowlarr"].Internal, "api_key": key}
	state, detail, err := w.needleConnect(ctx, "/api/v3/settings/prowlarr/config", "/api/v3/settings/prowlarr/test", want, "url")
	if err != nil {
		return "", "", err
	}
	var b struct {
		Backend string `json:"backend"`
	}
	if err := w.needleCall(ctx, http.MethodGet, "/api/v3/settings/indexers/search-backend", nil, &b); err != nil {
		return "", "", err
	}
	if b.Backend != "prowlarr" {
		if err := w.needleCall(ctx, http.MethodPut, "/api/v3/settings/indexers/search-backend", map[string]string{"backend": "prowlarr"}, nil); err != nil {
			return "", "", err
		}
		state = "done"
	}
	return state, detail, nil
}

// needleSab has SABnzbd file its downloads under a category of its own,
// in a folder the inbox leaves to it (NeedleUsenet), and connects it.
func (w *Wirer) needleSab(ctx context.Context) (string, string, error) {
	key, err := w.sabReady(ctx)
	if err != nil {
		return "", "", err
	}
	if err := w.needleFolder(NeedleUsenet); err != nil {
		return "", "", err
	}
	cats, err := w.sabConfig(ctx, key, "categories")
	if err != nil {
		return "", "", err
	}
	made := false
	if c, ok := cats[needleSabCat].(map[string]any); !ok || fmt.Sprint(c["dir"]) != NeedleUsenet {
		if err := w.sabSet(ctx, key, url.Values{"section": {"categories"}, "keyword": {needleSabCat}, "dir": {NeedleUsenet}}); err != nil {
			return "", "", err
		}
		made = true
	}
	want := map[string]any{"enabled": true, "url": w.Apps["sabnzbd"].Internal, "api_key": key, "category": needleSabCat, "priority": 0, "downloads_mount": needleSabMount}
	state, detail, err := w.needleConnect(ctx, "/api/v3/settings/download-clients/sabnzbd", "/api/v3/settings/download-clients/sabnzbd/test", want, "url")
	if err == nil && made {
		state = "done"
	}
	return state, detail, err
}

// needleNavidrome lets it play the household's music through Navidrome,
// with Navidrome's admin from .env. Its playlist export stays off: it
// would write into Music.
func (w *Wirer) needleNavidrome(ctx context.Context) (string, string, error) {
	var cur resource
	if err := w.needleCall(ctx, http.MethodGet, "/api/v3/settings/navidrome", nil, &cur); err != nil {
		return "", "", err
	}
	addr := w.Apps["navidrome"].Internal
	user := w.Env["NAVIDROME_ADMIN_USER"]
	if cur["enabled"] == true && strings.TrimRight(fmt.Sprint(cur["navidrome_url"]), "/") == addr && cur["username"] == user && cur["playlist_sync_enabled"] == false {
		return "already", "", nil
	}
	want := map[string]any{"enabled": true, "navidrome_url": addr, "username": user, "password": w.Env["NAVIDROME_ADMIN_PASSWORD"], "playlist_sync_enabled": false}
	for _, k := range []string{"playlist_sync_path", "playlist_sync_scope", "playlist_sync_remove_deleted"} {
		if v, ok := cur[k]; ok {
			want[k] = v
		}
	}
	if err := w.needleCall(ctx, http.MethodPut, "/api/v3/settings/navidrome", want, nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}

// needleRefusal reads DroppedNeedle's own refusal, {"error": {"message"}}.
func needleRefusal(data []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil {
		return e.Error.Message
	}
	return ""
}
