package wiring

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// Films and TV as whole files. Sonarr and Radarr send a release to
// qBittorrent (or SABnzbd) when Decypharr doesn't answer, and Usenet always
// goes to SABnzbd: whole files, on the household's drive. They are held off
// with a tag of our own on those clients: both apps give a tagged client
// only the titles with that tag, so with none so tagged only Decypharr is
// left (DownloadClientProvider.cs), and what it can't take now is kept for
// the next RSS sync (ProcessDownloadDecisions.cs). A client turned off
// instead would also no longer be followed, and what it is downloading
// never filed.
//
// One Sonarr tries a single client for a grab, a newer one the next when
// the first fails; the tag holds for both.

// WholeFilesKey is the setting: off, films and TV come only as links.
const WholeFilesKey = "WHOLE_FILES"

// holdTag is our tag on the clients held back. Given to a title by hand, it
// lets that one come as a whole file.
const holdTag = "homelab-whole-files"

// HoldWhole holds back Sonarr's or Radarr's (id) clients that download
// whole files, or lets them be used again, and says whether it changed any.
// Only our own tag is added or taken off. With no Decypharr in the app to
// use instead, none is held.
func (w *Wirer) HoldWhole(ctx context.Context, id string, hold bool) (bool, error) {
	key, err := w.ready(ctx, id)
	if err != nil {
		return false, err
	}
	var clients []resource
	if err := w.call(ctx, id, key, http.MethodGet, "downloadclient", nil, &clients); err != nil {
		return false, err
	}
	hold = hold && slices.ContainsFunc(clients, func(r resource) bool { return isDecypharr(r) && r["enable"] == true })
	tag, err := w.holdTagID(ctx, id, key)
	if err != nil || tag == 0 && !hold {
		return false, err
	}
	if tag == 0 {
		if err := w.call(ctx, id, key, http.MethodPost, "tag", map[string]any{"label": holdTag}, nil); err != nil {
			return false, err
		}
		if tag, err = w.holdTagID(ctx, id, key); err != nil || tag == 0 {
			return false, err
		}
	}
	var ids []any
	for _, r := range clients {
		tags, _ := r["tags"].([]any)
		if (isQbit(r) || r["implementation"] == "Sabnzbd") && slices.Contains(tags, any(tag)) != hold {
			ids = append(ids, r["id"])
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	// The apps' own way to change several: it leaves the other tags and the sign-in alone, and tests nothing.
	how := "remove"
	if hold {
		how = "add"
	}
	return true, w.call(ctx, id, key, http.MethodPut, "downloadclient/bulk", map[string]any{"ids": ids, "tags": []any{tag}, "applyTags": how}, nil)
}

// holdTagID is our tag's number in the app; 0 when it has none.
func (w *Wirer) holdTagID(ctx context.Context, id, key string) (float64, error) {
	var tags []struct {
		ID    float64 `json:"id"`
		Label string  `json:"label"`
	}
	if err := w.call(ctx, id, key, http.MethodGet, "tag", nil, &tags); err != nil {
		return 0, err
	}
	for _, t := range tags {
		if strings.EqualFold(t.Label, holdTag) {
			return t.ID, nil
		}
	}
	return 0, nil
}
