package wiring

// Decypharr streams from TorBox: Sonarr and Radarr send it a release as
// they would qBittorrent, and it writes a link file (.strm) instead of
// downloading. Wiring registers each in Decypharr (its sign-in accepts an
// app's own address and key only once it knows the app), makes Decypharr
// their first download client, ahead of qBittorrent, and keeps the
// address in its link files that of the household.
//
// The apps file the links themselves: they import .strm files (Sonarr and
// Radarr skip the sample check for them), once a remote path mapping says
// where Decypharr's are, and they leave Decypharr's entry in place, which
// the filed link plays through.
//
// Its API (v2.7, pkg/server): GET /api/config and POST /api/config, which
// lays what is sent over its settings; arrs and app_url apply without a
// restart. A new app_url rewrites every link file, so it is sent only when
// it differs.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
)

// decypharrCategory is the category each app's grabs carry, as Decypharr
// knows the apps (compose: DECYPHARR_CATEGORIES__*), by the name of the
// field in the app's download-client template.
var decypharrCategory = map[string]struct{ field, value string }{
	"sonarr": {"tvCategory", "sonarr"},
	"radarr": {"movieCategory", "radarr"},
}

// decypharrApps are the apps that send Decypharr their grabs.
var decypharrApps = []string{"sonarr", "radarr"}

// isDecypharr is Decypharr's entry among an app's download clients: a
// QBittorrent client at Decypharr, or one named for it (added by hand).
func isDecypharr(r resource) bool {
	if r["implementation"] != "QBittorrent" {
		return false
	}
	name, _ := r["name"].(string)
	host, _ := fieldValue(r, "host").(string)
	return strings.EqualFold(host, "decypharr") || strings.Contains(strings.ToLower(name), "decypharr")
}

// isQbit is qBittorrent's entry: a QBittorrent client that isn't Decypharr.
func isQbit(r resource) bool { return r["implementation"] == "QBittorrent" && !isDecypharr(r) }

// errDecypharrNoSignIn: .env has no DECYPHARR_API_TOKEN for its API.
var errDecypharrNoSignIn = errors.New("no Decypharr sign-in token in Sign-in details")

// decypharrSteps are Decypharr's links, after qBittorrent's.
func (w *Wirer) decypharrSteps() []step {
	if !w.has("decypharr") {
		return nil
	}
	var out []step
	if addr := w.Apps["decypharr"].Household; addr != "" {
		out = append(out, step{"Decypharr's links open at " + addr, w.decypharrAppURL})
	}
	for _, id := range decypharrApps {
		id := id
		if w.has(id) {
			out = append(out, step{"Decypharr is the first download client for " + w.name(id), func(ctx context.Context) (string, string, error) {
				return w.decypharrClient(ctx, id)
			}})
		}
	}
	if w.has("sonarr") || w.has("radarr") {
		out = append(out, step{"Decypharr checks its links each week", w.decypharrRepair})
	}
	if w.has("bazarr") {
		out = append(out, step{"Bazarr leaves link files unopened", w.bazarrLinkFiles})
	}
	return out
}

// linkCheck is when Decypharr checks its links (cron, in the household's
// time zone): Sunday at 05:00, after the night's backup and updates.
const linkCheck = "0 5 * * 0"

// decypharrRepair turns on Decypharr's own weekly check of its links: it
// asks TorBox about each release it keeps (source managed), and has Sonarr
// or Radarr fetch again one TorBox no longer has (auto repair). TorBox
// drops a release nobody has played for 30 days, so without it a filed
// link stops playing. A schedule or source already chosen is kept.
//
// PUT /api/repair/config replaces the whole repair section, so what was
// read is sent back with only these changed.
func (w *Wirer) decypharrRepair(ctx context.Context) (string, string, error) {
	if err, ok := w.notUp["decypharr"]; ok {
		return "", "", err
	}
	var rc map[string]any
	if err := w.decypharrConfig(ctx, nil); err != nil {
		return w.decypharrManual(err)
	}
	if err := w.decypharrCall(ctx, http.MethodGet, "/api/repair/config", nil, &rc); err != nil {
		return "", "", err
	}
	if rc == nil {
		rc = map[string]any{}
	}
	changed := false
	set := func(k string, v any) {
		if rc[k] != v {
			rc[k], changed = v, true
		}
	}
	set("enabled", true)
	set("auto_repair", true)
	if s, _ := rc["source"].(string); s == "" {
		set("source", "managed")
	}
	if s, _ := rc["schedule"].(string); strings.TrimSpace(s) == "" {
		set("schedule", linkCheck)
	}
	if !changed {
		return "already", "", nil
	}
	if err := w.decypharrCall(ctx, http.MethodPut, "/api/repair/config", rc, nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}

// decypharrCall is one request to Decypharr's API with its sign-in token.
func (w *Wirer) decypharrCall(ctx context.Context, method, path string, body, out any) error {
	token := w.Env["DECYPHARR_API_TOKEN"]
	if token == "" {
		return errDecypharrNoSignIn
	}
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	header := map[string]string{"Authorization": "Bearer " + token, "Content-Type": "application/json"}
	return w.send(ctx, "decypharr", method, path, header, data, out)
}

// decypharrConfig waits for Decypharr's API and reads its settings, once a
// run: one that is down costs one wait. A refused token isn't waited on.
func (w *Wirer) decypharrConfig(ctx context.Context, out any) error {
	if err, ok := w.notUp["decypharr"]; ok {
		return err
	}
	deadline := time.Now().Add(w.Wait)
	for {
		err := w.decypharrCall(ctx, http.MethodGet, "/api/config", nil, out)
		var se *statusError
		switch {
		case err == nil:
			return nil
		case errors.Is(err, errDecypharrNoSignIn):
			return err
		case errors.As(err, &se) && se.code == http.StatusUnauthorized:
			return errors.New("Decypharr turned down the sign-in token in Sign-in details")
		}
		left := time.Until(deadline)
		if left <= 0 {
			err = fmt.Errorf("Decypharr did not answer within %s (%v)", w.Wait, err)
			if w.notUp != nil {
				w.notUp["decypharr"] = err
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

// decypharrAppURL keeps the address in Decypharr's link files the
// household's: a domain or tailnet set up since, or changed, moves them.
func (w *Wirer) decypharrAppURL(ctx context.Context) (string, string, error) {
	want := w.Apps["decypharr"].Household
	var cfg struct {
		AppURL string `json:"app_url"`
	}
	if err := w.decypharrConfig(ctx, &cfg); err != nil {
		return w.decypharrManual(err)
	}
	if strings.TrimRight(cfg.AppURL, "/") == strings.TrimRight(want, "/") {
		return "already", "", nil
	}
	if err := w.decypharrCall(ctx, http.MethodPost, "/api/config", map[string]any{"app_url": want}, nil); err != nil {
		return "", "", err
	}
	if cfg.AppURL == "" {
		return "done", "", nil
	}
	return "done", "was " + cfg.AppURL, nil
}

// decypharrManual is a Decypharr link that waits on a person: no token,
// or one Decypharr turned down.
func (w *Wirer) decypharrManual(err error) (string, string, error) {
	if strings.Contains(err.Error(), "sign-in token") {
		return "manual", err.Error(), nil
	}
	return "", "", err
}

// arrFields are each of Decypharr's arrs' settings (config.Arr), sent back
// whole: Decypharr lays a list over the one it has, entry by entry, so a
// field left out could keep another entry's value.
var arrFields = map[string]any{"name": "", "host": "", "token": "", "skip_repair": false, "download_uncached": nil, "selected_debrid": "", "source": ""}

// decypharrKnows registers the app in Decypharr by its category, at its
// address and with its key, fetching what TorBox doesn't have ready, and
// names link folders where the app looks for them (FolderNaming).
// Decypharr's other entries are sent back as they are.
func (w *Wirer) decypharrKnows(ctx context.Context, id, key string) (bool, error) {
	var cfg struct {
		Arrs   []map[string]any `json:"arrs"`
		Naming string           `json:"folder_naming"`
	}
	if err := w.decypharrConfig(ctx, &cfg); err != nil {
		return false, err
	}
	update := map[string]any{}
	if cfg.Naming != decypharrconf.FolderNaming {
		update["folder_naming"] = decypharrconf.FolderNaming
	}
	name := decypharrCategory[id].value
	want := map[string]any{"name": name, "host": w.Apps[id].Internal, "token": key, "download_uncached": true, "source": "manual"}
	found, changed := false, false
	for _, a := range cfg.Arrs {
		for f, def := range arrFields {
			if _, ok := a[f]; !ok {
				a[f] = def
			}
		}
		if a["name"] != name {
			continue
		}
		found = true
		for f, v := range want {
			if fmt.Sprint(a[f]) != fmt.Sprint(v) {
				a[f], changed = v, true
			}
		}
	}
	if !found {
		entry := map[string]any{}
		for f, def := range arrFields {
			entry[f] = def
		}
		for f, v := range want {
			entry[f] = v
		}
		cfg.Arrs, changed = append(cfg.Arrs, entry), true
	}
	if changed {
		update["arrs"] = cfg.Arrs
	}
	if len(update) == 0 {
		return false, nil
	}
	return true, w.decypharrCall(ctx, http.MethodPost, "/api/config", update, nil)
}

// decypharrClient makes Decypharr the app's download client, signing in
// with the app's own address and key, then ranks qBittorrent after it.
func (w *Wirer) decypharrClient(ctx context.Context, id string) (string, string, error) {
	key, err := w.ready(ctx, id)
	if err != nil {
		return "", "", err
	}
	registered, err := w.decypharrKnows(ctx, id, key)
	if err != nil {
		return w.decypharrManual(err)
	}
	w.decypharrFolder(id)
	cat := decypharrCategory[id]
	want := map[string]any{"host": "decypharr", "port": decypharrconf.Port, "username": w.Apps[id].Internal, "password": key, cat.field: cat.value}
	state, detail, err := w.ensureWhere(ctx, id, key, "downloadclient", isDecypharr, want, func() (resource, error) {
		r, err := w.fromSchema(ctx, id, key, "downloadclient", "QBittorrent", want)
		if err == nil {
			r["name"], r["enable"], r["priority"] = "Decypharr", true, float64(1)
			r["removeCompletedDownloads"] = false
		}
		return r, err
	})
	if err != nil {
		return "", "", err
	}
	kept, err := w.decypharrKeepsGrabs(ctx, id, key)
	if err != nil {
		return "", "", err
	}
	mapped, err := w.linkFolderMapping(ctx, id, key)
	if err != nil {
		return "", "", err
	}
	second, err := w.qbitSecond(ctx, id, key)
	if err != nil {
		return "", "", err
	}
	if state == "already" && (registered || kept || mapped || second) {
		state = "done"
	}
	var said []string
	if detail != "" {
		said = append(said, detail)
	}
	if second {
		said = append(said, "qBittorrent second")
	}
	return state, strings.Join(said, "; "), nil
}

// decypharrKeepsGrabs turns off the app's removing of a finished grab from
// Decypharr: the link filed in the library plays through Decypharr's entry
// for it, so removing the entry would stop it playing.
func (w *Wirer) decypharrKeepsGrabs(ctx context.Context, id, key string) (bool, error) {
	dx, err := w.existingWhere(ctx, id, key, "downloadclient", isDecypharr)
	if err != nil || dx == nil || dx["removeCompletedDownloads"] == false {
		return false, err
	}
	dx["removeCompletedDownloads"] = false
	return true, w.call(ctx, id, key, http.MethodPut, fmt.Sprintf("downloadclient/%v", dx["id"]), dx, nil)
}

// linkFolderMapping tells the app where Decypharr's links really are: a
// finished grab it names /downloads/<category>/<name> is in
// /downloads/strm/<name> (decypharrconf.FolderNaming), so the app's own
// import files the link.
func (w *Wirer) linkFolderMapping(ctx context.Context, id, key string) (bool, error) {
	remote := "/downloads/" + decypharrCategory[id].value + "/"
	local := strings.TrimSuffix(decypharrconf.StrmDir, "/") + "/"
	var list []resource
	if err := w.call(ctx, id, key, http.MethodGet, "remotepathmapping", nil, &list); err != nil {
		return false, err
	}
	for _, m := range list {
		if !strings.EqualFold(fmt.Sprint(m["host"]), "decypharr") || strings.TrimSuffix(fmt.Sprint(m["remotePath"]), "/") != strings.TrimSuffix(remote, "/") {
			continue
		}
		if strings.TrimSuffix(fmt.Sprint(m["localPath"]), "/") == strings.TrimSuffix(local, "/") {
			return false, nil
		}
		m["localPath"] = local
		return true, w.call(ctx, id, key, http.MethodPut, fmt.Sprintf("remotepathmapping/%v", m["id"]), m, nil)
	}
	return true, w.call(ctx, id, key, http.MethodPost, "remotepathmapping", map[string]any{"host": "decypharr", "remotePath": remote, "localPath": local}, nil)
}

// qbitSecond ranks the app's qBittorrent client after Decypharr's (a
// higher number), so torrents go to Decypharr and qBittorrent takes one
// only when Decypharr can't. A rank already after it is left.
func (w *Wirer) qbitSecond(ctx context.Context, id, key string) (bool, error) {
	dx, err := w.existingWhere(ctx, id, key, "downloadclient", isDecypharr)
	if err != nil || dx == nil {
		return false, err
	}
	qb, err := w.existingWhere(ctx, id, key, "downloadclient", isQbit)
	if err != nil || qb == nil {
		return false, err
	}
	first, _ := dx["priority"].(float64)
	if first < 1 {
		first = 1
	}
	if p, _ := qb["priority"].(float64); p > first {
		return false, nil
	}
	qb["priority"] = first + 1
	return true, w.call(ctx, id, key, http.MethodPut, fmt.Sprintf("downloadclient/%v", qb["id"]), qb, nil)
}

// decypharrFolder makes the folder Decypharr names as the app's downloads
// (/downloads/<category>), which the app checks exists. Only inside a
// downloads folder that is there: never on a drive that isn't plugged in.
func (w *Wirer) decypharrFolder(id string) {
	root := strings.TrimSpace(w.Env["DOWNLOADS_ROOT"])
	if root == "" {
		return
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return
	}
	_ = os.MkdirAll(filepath.Join(root, decypharrCategory[id].value), 0o755)
}

// bazarrLinkFiles stops Bazarr opening link files: each would stream from
// TorBox to look for subtitles inside it.
func (w *Wirer) bazarrLinkFiles(ctx context.Context) (string, string, error) {
	bkey, s, err := w.bazarrSettings(ctx)
	if err != nil {
		return "", "", err
	}
	if s["general"]["enable_strm_support"] == true && s["general"]["use_embedded_subs"] == false {
		return "already", "", nil
	}
	form := "settings-general-enable_strm_support=true&settings-general-use_embedded_subs=false"
	header := map[string]string{"X-API-KEY": bkey, "Content-Type": "application/x-www-form-urlencoded"}
	if err := w.send(ctx, "bazarr", http.MethodPost, "/api/system/settings", header, []byte(form), nil); err != nil {
		return "", "", err
	}
	return "done", "", nil
}
