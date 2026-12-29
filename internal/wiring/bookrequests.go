package wiring

// SeerrNG is the page where the household asks for books and audiobooks (a
// fork of Seerr, which keeps films and shows), and ChaptarrNG finds and
// downloads them (a fork of Readarr). What it finishes goes in two folders of
// its own in downloads, which Library files into Books and Audiobooks: it has
// no way to write there itself.
//
// SeerrNG asks with a key of its own (CHAPTARRNG_SEERR_KEY), which ChaptarrNG
// gives no right to delete, nor to its settings.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

const (
	bookPage = "seerrng"
	bookArr  = "chaptarrng"

	// ChaptarrInbox and ChaptarrSpoken are where ChaptarrNG puts a finished
	// book and audiobook; ChaptarrRaw is qBittorrent's folder for its
	// downloads (its category's name), which the inbox leaves to it.
	ChaptarrInbox  = "chaptarrng-books"
	ChaptarrSpoken = "chaptarrng-audiobooks"
	ChaptarrRaw    = "chaptarrng-downloads"

	// An ordinary person's rights in SeerrNG: ask for a book or an audiobook,
	// approved by itself (REQUEST_BOOK and AUTO_APPROVE_BOOK).
	bookPermissions = 51539607552

	bookKeyHelp = "it needs your free Hardcover key to find books: hardcover.app, Account settings, Hardcover API. Save it in Settings (HARDCOVER_API_KEY)"
)

// bookFormats are the two kinds, as ChaptarrNG numbers their folders and
// profiles and SeerrNG names them.
var bookFormats = []struct {
	kind, name, dir string
	folderType      float64 // ChaptarrNG's
}{
	{"ebook", "Books", ChaptarrInbox, 2},
	{"audiobook", "Audiobooks", ChaptarrSpoken, 1},
}

func (w *Wirer) bookRequestSteps() []step {
	var out []step
	if w.has(bookArr) {
		out = append(out,
			step{"ChaptarrNG finds books with your Hardcover key", w.chaptarrBooks},
			step{"ChaptarrNG leaves finished downloads for Library", w.chaptarrFolders})
		if w.has("prowlarr") {
			out = append(out, step{"Prowlarr sends indexers to ChaptarrNG", func(ctx context.Context) (string, string, error) {
				return w.prowlarrApp(ctx, bookArr, "Readarr")
			}})
		}
		if w.has("qbittorrent") {
			out = append(out, step{"qBittorrent is the download client for ChaptarrNG", func(ctx context.Context) (string, string, error) {
				return w.downloadClient(ctx, bookArr)
			}})
		}
		if gb := ImportMinimumGB(w.Env); gb > 0 {
			out = append(out, step{fmt.Sprintf("ChaptarrNG stops importing with under %d GB free on the drive", gb), func(ctx context.Context) (string, string, error) {
				return w.importMinimum(ctx, bookArr)
			}})
		}
	}
	if w.has(bookPage) {
		out = append(out, step{"SeerrNG signs in to Jellyfin", w.bookPageSetup})
	}
	if w.has(bookPage, bookArr) {
		out = append(out, step{"SeerrNG sends requests to ChaptarrNG", w.bookPageAsks})
	}
	return out
}

// chaptarrBooks has it look books up in Hardcover alone: the others it knows
// name the same book differently, and SeerrNG asks by Hardcover's number.
func (w *Wirer) chaptarrBooks(ctx context.Context) (string, string, error) {
	key, err := w.ready(ctx, bookArr)
	if err != nil {
		return "", "", err
	}
	var cfg resource
	if err := w.call(ctx, bookArr, key, http.MethodGet, "config/metadataprovider", nil, &cfg); err != nil {
		return "", "", err
	}
	if cfg["hasHardcoverAuth"] != true {
		if strings.TrimSpace(w.Env["HARDCOVER_API_KEY"]) != "" {
			return "manual", "it started before your Hardcover key was saved: restart ChaptarrNG, then connect again", nil
		}
		return "manual", bookKeyHelp, nil
	}
	changed := false
	for k, v := range cfg {
		on, isBool := v.(bool)
		if isBool && strings.HasPrefix(k, "enable") && on != (k == "enableHardcover") {
			cfg[k], changed = !on, true
		}
	}
	if !changed {
		return "already", "", nil
	}
	return "done", "", w.call(ctx, bookArr, key, http.MethodPut, "config/metadataprovider/"+fmt.Sprint(idOr(cfg["id"], 1)), cfg, nil)
}

// chaptarrFolders gives it its two folders in downloads, each for one kind.
func (w *Wirer) chaptarrFolders(ctx context.Context) (string, string, error) {
	key, err := w.ready(ctx, bookArr)
	if err != nil {
		return "", "", err
	}
	for _, n := range []string{ChaptarrInbox, ChaptarrSpoken, ChaptarrRaw} {
		if err := w.needleFolder(n); err != nil {
			return "", "", err
		}
	}
	var have []resource
	if err := w.call(ctx, bookArr, key, http.MethodGet, "rootfolder", nil, &have); err != nil {
		return "", "", err
	}
	state := "already"
	for _, f := range bookFormats {
		path := "/downloads/" + f.dir
		if slices.ContainsFunc(have, func(r resource) bool { return strings.TrimRight(fmt.Sprint(r["path"]), "/") == path }) {
			continue
		}
		quality, _, err := w.chaptarrProfile(ctx, key, "qualityprofile", f.kind)
		if err != nil {
			return "", "", err
		}
		metadata, _, err := w.chaptarrProfile(ctx, key, "metadataprofile", f.folderType)
		if err != nil {
			return "", "", err
		}
		body := resource{"name": f.name, "path": path, "folderType": f.folderType,
			f.kind + "QualityProfileId": quality, f.kind + "MetadataProfileId": metadata,
			"defaultQualityProfileId": quality, "defaultMetadataProfileId": metadata,
			"defaultMonitorOption": "none", "defaultNewItemMonitorOption": "none", "defaultTags": []int{}}
		if err := w.call(ctx, bookArr, key, http.MethodPost, "rootfolder", body, nil); err != nil {
			return "", "", err
		}
		state = "done"
	}
	return state, "", nil
}

// chaptarrProfile is its first profile of one kind: "ebook" and "audiobook"
// for quality, 2 and 1 for metadata.
func (w *Wirer) chaptarrProfile(ctx context.Context, key, list string, kind any) (int, string, error) {
	var got []resource
	if err := w.call(ctx, bookArr, key, http.MethodGet, list, nil, &got); err != nil {
		return 0, "", err
	}
	for _, p := range got {
		if p["profileType"] == kind {
			id, _ := p["id"].(float64)
			return int(id), fmt.Sprint(p["name"]), nil
		}
	}
	return 0, "", fmt.Errorf("ChaptarrNG has no %s for this kind of book", list)
}

// bookPageSetup is Seerr's own first sign-in (seerrFirst), then books alone
// turned on, once: what the household turns on after that stays.
func (w *Wirer) bookPageSetup(ctx context.Context) (string, string, error) {
	return w.seerrFirst(ctx, bookPage, func(key string) error {
		header := map[string]string{"X-Api-Key": key, "Content-Type": "application/json"}
		var cur struct {
			Enabled map[string]bool `json:"enabledMediaCategories"`
		}
		const path = "/api/v1/settings/main"
		if err := w.send(ctx, bookPage, http.MethodGet, path, header, nil, &cur); err != nil {
			return err
		}
		on := map[string]bool{}
		for k := range maps.Keys(cur.Enabled) {
			on[k] = k == "ebook" || k == "audiobook"
		}
		if !on["ebook"] || !on["audiobook"] {
			return errors.New("SeerrNG has no books to turn on: its settings have changed")
		}
		body, _ := json.Marshal(map[string]any{"enabledMediaCategories": on, "defaultEnabledMediaCategories": on,
			"defaultPermissions": bookPermissions, "applicationTitle": "Books"})
		return w.send(ctx, bookPage, http.MethodPost, path, header, body, nil)
	})
}

// bookPageKey is the key SeerrNG saved for one of its ChaptarrNG entries, from
// its settings file; "" when it can't be read.
func (w *Wirer) bookPageKey(id any) string {
	data, err := lockedfile.ReadIn(w.Apps[bookPage].ConfigDir, "settings.json")
	if err != nil {
		return ""
	}
	var saved struct {
		Readarr []struct {
			ID     float64 `json:"id"`
			APIKey string  `json:"apiKey"`
		} `json:"readarr"`
	}
	_ = json.Unmarshal(data, &saved)
	for _, r := range saved.Readarr {
		if r.ID == id {
			return r.APIKey
		}
	}
	return ""
}

// bookPageAsks has SeerrNG hand each kind of request to ChaptarrNG.
func (w *Wirer) bookPageAsks(ctx context.Context) (string, string, error) {
	skey, initialized, err := w.seerrKeyOf(bookPage)
	if err != nil {
		return "", "", err
	}
	if !initialized || skey == "" {
		return "manual", w.signInByHand(bookPage), nil
	}
	ask := strings.TrimSpace(w.Env["CHAPTARRNG_SEERR_KEY"])
	if ask == "" {
		return "manual", "no key for it in Settings (CHAPTARRNG_SEERR_KEY): install SeerrNG again to make one", nil
	}
	akey, err := w.ready(ctx, bookArr)
	if err != nil {
		return "", "", err
	}
	header := map[string]string{"X-Api-Key": skey, "Content-Type": "application/json"}
	const path = "/api/v1/settings/readarr"
	var have []resource
	if err := w.send(ctx, bookPage, http.MethodGet, path, header, nil, &have); err != nil {
		return "", "", err
	}
	host, port := hostPort(w.Apps[bookArr].Internal)
	state := "already"
	for _, f := range bookFormats {
		quality, qname, err := w.chaptarrProfile(ctx, akey, "qualityprofile", f.kind)
		if err != nil {
			return "", "", err
		}
		metadata, _, err := w.chaptarrProfile(ctx, akey, "metadataprofile", f.folderType)
		if err != nil {
			return "", "", err
		}
		want := resource{"hostname": host, "port": port, "apiKey": ask, "activeDirectory": "/downloads/" + f.dir, "useSsl": false}
		i := slices.IndexFunc(have, func(r resource) bool { return r["serviceType"] == f.kind && r["is4k"] != true })
		if i < 0 {
			maps.Copy(want, resource{"name": f.name, "activeProfileId": quality, "activeProfileName": qname, "activeMetadataProfileId": metadata,
				"tags": []int{}, "is4k": false, "isDefault": true, "syncEnabled": true, "preventSearch": false,
				"tagRequests": false, "overrideRule": []int{}, "backend": "readarr", "serviceType": f.kind})
			body, _ := json.Marshal(want)
			if err := w.send(ctx, bookPage, http.MethodPost, path, header, body, nil); err != nil {
				return "", "", err
			}
			state = "done"
			continue
		}
		cur, wrong := have[i], false
		cur["apiKey"] = w.bookPageKey(cur["id"]) // its API only answers [REDACTED]
		for k, v := range want {
			if fmt.Sprint(cur[k]) != fmt.Sprint(v) {
				cur[k], wrong = v, true
			}
		}
		if !wrong {
			continue
		}
		id := cur["id"]
		delete(cur, "id") // refused in the body, as Seerr does
		body, _ := json.Marshal(cur)
		if err := w.send(ctx, bookPage, http.MethodPut, fmt.Sprintf("%s/%v", path, id), header, body, nil); err != nil {
			return "", "", err
		}
		state = "done"
	}
	return state, "", nil
}
