package wiring

// A release tagged as a foreign dub, with no English in it, is never
// grabbed (the owner, Dec 17: Spanish-only releases kept arriving): a
// custom format in Sonarr and Radarr, scored -10000 in every quality
// profile, as the owner set it by hand on the Mac.

import (
	"context"
	"fmt"
	"net/http"
)

// dubFormat is the custom format's name, as the owner's.
const dubFormat = "Foreign dub tag, no English"

// dubScore keeps a release that matches it out of every profile.
const dubScore = -10000

// dubSpecs are its two conditions, both required: a foreign dub or
// subtitle tag in the title, and no English, dual or multi tag.
func dubSpecs() []any {
	spec := func(name, regex string, negate bool) map[string]any {
		return map[string]any{
			"name": name, "implementation": "ReleaseTitleSpecification", "negate": negate, "required": true,
			"fields": []any{map[string]any{"name": "value", "value": regex}},
		}
	}
	return []any{
		spec("Foreign dub tag", `\b(esp|espa[nñ]ol|castellano|latino|latam|vose|subesp|truefrench|vff|vfq|vostfr|ita|dublado|legendado)\b`, false),
		spec("No English, Dual or Multi tag", `\b(eng|english|dual|multi)\b`, true),
	}
}

// noDubs makes the format in the app when it isn't there, by name (one
// there already is kept as it is: it may be tuned), and scores it -10000
// in each profile where it scores nothing yet; a score set by hand stays.
func (w *Wirer) noDubs(ctx context.Context, id string) (string, string, error) {
	key, err := w.ready(ctx, id)
	if err != nil {
		return "", "", err
	}
	var formats []resource
	if err := w.call(ctx, id, key, http.MethodGet, "customformat", nil, &formats); err != nil {
		return "", "", err
	}
	format, made := 0, false
	for _, f := range formats {
		if f["name"] == dubFormat {
			n, _ := f["id"].(float64)
			format = int(n)
		}
	}
	if format == 0 {
		body := resource{"name": dubFormat, "includeCustomFormatWhenRenaming": false, "specifications": dubSpecs()}
		var saved resource
		if err := w.call(ctx, id, key, http.MethodPost, "customformat", body, &saved); err != nil {
			return "", "", err
		}
		n, _ := saved["id"].(float64)
		format, made = int(n), true
	}
	var profiles []resource
	if err := w.call(ctx, id, key, http.MethodGet, "qualityprofile", nil, &profiles); err != nil {
		return "", "", err
	}
	scored := 0
	for _, p := range profiles {
		items, _ := p["formatItems"].([]any)
		found, change := false, false
		for _, it := range items {
			fi, ok := it.(map[string]any)
			if !ok {
				continue
			}
			if n, _ := fi["format"].(float64); int(n) == format {
				found = true
				if s, _ := fi["score"].(float64); s == 0 {
					fi["score"], change = float64(dubScore), true
				}
			}
		}
		if !found {
			p["formatItems"], change = append(items, map[string]any{"format": float64(format), "name": dubFormat, "score": float64(dubScore)}), true
		}
		if !change {
			continue
		}
		if err := w.call(ctx, id, key, http.MethodPut, fmt.Sprintf("qualityprofile/%v", p["id"]), p, nil); err != nil {
			return "", "", err
		}
		scored++
	}
	switch {
	case made || scored > 0:
		return "done", "", nil
	default:
		return "already", "", nil
	}
}
