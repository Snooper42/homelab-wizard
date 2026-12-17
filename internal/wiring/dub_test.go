package wiring

import (
	"context"
	"regexp"
	"testing"
	"time"
)

// The format's two conditions, as Sonarr and Radarr read them (case
// insensitive, both required, the second negated): a release with a
// foreign tag and no English, dual or multi tag is kept out; one with
// English in it, or no foreign tag, is not.
func TestForeignDubRule(t *testing.T) {
	specs := dubSpecs()
	re := func(i int) *regexp.Regexp {
		v := specs[i].(map[string]any)["fields"].([]any)[0].(map[string]any)["value"].(string)
		return regexp.MustCompile("(?i)" + v)
	}
	foreign, english := re(0), re(1)
	if specs[0].(map[string]any)["negate"] != false || specs[1].(map[string]any)["negate"] != true {
		t.Fatalf("negate: %+v", specs)
	}
	for title, out := range map[string]bool{
		"La.Casa.2021.1080p.WEB-DL.CASTELLANO.x264": true,
		"Show.S01E02.LATINO.720p.WEB":               true,
		"Film.2019.TRUEFRENCH.1080p.BluRay":         true,
		"Film.2019.Dublado.1080p":                   true,
		"Film.2019.DUAL.LATINO.1080p":               false, // two languages: English is in it
		"Show.S01E02.MULTi.VFF.1080p":               false,
		"Film.2019.ENG.ITA.1080p":                   false,
		"The.Office.US.S02E01.1080p.WEB-DL":         false, // no foreign tag
		"Desperate.Housewives.S01E01.1080p":         false, // "esp" inside a word isn't a tag
		"Film.2019.1080p.BluRay.x264-SPARKS":        false,
	} {
		if got := foreign.MatchString(title) && !english.MatchString(title); got != out {
			t.Errorf("%s: kept out %v, want %v", title, got, out)
		}
	}
}

// Connect apps makes the format once, by name, and scores it -10000 in
// every profile; a second run changes nothing. A format the owner already
// has is kept as it is, and a score set by hand in a profile stays.
func TestNoForeignDubs(t *testing.T) {
	url, saved := fakeArr(t, "skey", nil)
	saved["qualityprofile"] = []resource{
		{"id": float64(1), "name": "HD-1080p", "formatItems": []any{}},
		{"id": float64(2), "name": "Any", "formatItems": []any{}},
	}
	w := &Wirer{
		Apps: map[string]App{"sonarr": {ID: "sonarr", Name: "Sonarr", URL: url, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")}},
		Env:  map[string]string{}, Wait: time.Second,
	}
	const text = "Sonarr skips foreign dubs with no English"
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "done" {
		t.Fatalf("first run: %+v", l)
	}
	var dub resource
	for _, f := range saved["customformat"] {
		if f["name"] == dubFormat {
			dub = f
		}
	}
	specs, _ := dub["specifications"].([]any)
	if dub == nil || len(specs) != 2 || specs[0].(map[string]any)["required"] != true || specs[1].(map[string]any)["required"] != true {
		t.Fatalf("format: %+v", dub)
	}
	if len(saved["qualityprofile"]) != 3 { // HD-1080p, Any, and the Homelab profile Connect apps makes
		t.Fatalf("profiles: %d", len(saved["qualityprofile"]))
	}
	for _, p := range saved["qualityprofile"] {
		if s := formatScore(p, dub["id"].(float64)); s != float64(dubScore) {
			t.Errorf("%v scores it %v", p["name"], s)
		}
	}
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "already" {
		t.Fatalf("second run: %+v", l)
	}

	// The owner's own: the format there by name (tuned), -500 set by hand in
	// one profile, nothing yet in the other.
	url, saved = fakeArr(t, "skey", nil)
	saved["customformat"] = []resource{{"id": float64(7), "name": dubFormat, "specifications": []any{"tuned"}}}
	saved["qualityprofile"] = []resource{
		{"id": float64(1), "name": "HD-1080p", "formatItems": []any{map[string]any{"format": float64(7), "name": dubFormat, "score": float64(-500)}}},
		{"id": float64(2), "name": "Any", "formatItems": []any{map[string]any{"format": float64(7), "name": dubFormat, "score": float64(0)}}},
	}
	w.Apps["sonarr"] = App{ID: "sonarr", Name: "Sonarr", URL: url, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")}
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "done" {
		t.Fatalf("owner's: %+v", l)
	}
	if len(saved["customformat"]) < 1 || saved["customformat"][0]["specifications"].([]any)[0] != "tuned" {
		t.Fatalf("the owner's format was changed: %+v", saved["customformat"])
	}
	for _, c := range []struct {
		i    int
		want float64
	}{{0, -500}, {1, dubScore}} {
		if s := formatScore(saved["qualityprofile"][c.i], 7); s != c.want {
			t.Errorf("%v scores it %v, want %v", saved["qualityprofile"][c.i]["name"], s, c.want)
		}
	}
}

func formatScore(p resource, id float64) any {
	items, _ := p["formatItems"].([]any)
	for _, it := range items {
		if fi, ok := it.(map[string]any); ok && fi["format"] == id {
			return fi["score"]
		}
	}
	return nil
}
