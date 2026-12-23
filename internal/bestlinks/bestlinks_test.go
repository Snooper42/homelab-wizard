package bestlinks

import (
	"encoding/base32"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
)

func rel(n, title, quality string, res int, size int64, episodes ...int) Release {
	r := Release{GUID: title, Protocol: "torrent", Title: title, InfoHash: strings.Repeat(n, 40), Size: size, MappedMovieID: 7}
	r.Quality.Name, r.Quality.Resolution = quality, res
	for _, id := range episodes {
		r.MappedMovieID = 0
		r.Episodes = append(r.Episodes, struct {
			ID int `json:"id"`
		}{id})
	}
	return r
}

func TestGradeOrder(t *testing.T) {
	best := []struct {
		name string
		res  int
	}{{"Remux-2160p", 2160}, {"Bluray-1080p Remux", 1080}, {"Bluray-2160p", 2160}, {"WEBDL-2160p", 2160}, {"HDTV-2160p", 2160}, {"Bluray-1080p", 1080}, {"WEBRip-1080p", 1080}, {"HDTV-1080p", 1080}, {"Bluray-720p", 720}}
	last := 100
	for _, q := range best {
		g := Grade(q.name, q.res, 2160)
		if g <= 0 || g >= last {
			t.Errorf("%s is %d, after %d", q.name, g, last)
		}
		last = g
	}
	for name, res := range map[string]int{"BR-DISK": 1080, "Raw-HD": 1080, "CAM": 1080, "Unknown": 1080, "WEBDL-480p": 480, "DVD": 576} {
		if g := Grade(name, res, 2160); g != 0 {
			t.Errorf("%s is %d, want never", name, g)
		}
	}
	if Grade("Remux-2160p", 2160, 1080) != 0 {
		t.Error("4K was taken for a 1080p screen")
	}
}

func TestHash(t *testing.T) {
	want := strings.Repeat("ab", 20)
	raw, _ := hex.DecodeString(want)
	b32 := base32.StdEncoding.EncodeToString(raw)
	for name, r := range map[string]Release{
		"its own":        {InfoHash: strings.ToUpper(want)},
		"in the magnet":  {MagnetURL: "magnet:?xt=urn:btih:" + want + "&dn=x"},
		"base32":         {MagnetURL: "magnet:?xt=urn:btih:" + b32},
		"in the address": {GUID: "magnet:?xt=urn:btih:" + want},
	} {
		if got := r.Hash(); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, bad := range []string{"", "nothex", strings.Repeat("z", 40), strings.Repeat("1", 32)} {
		if got := (Release{InfoHash: bad}).Hash(); got != "" {
			t.Errorf("%q gave %q", bad, got)
		}
	}
}

func TestChoose(t *testing.T) {
	ready := map[string]bool{}
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8"} {
		ready[strings.Repeat(n, 40)] = true
	}
	titles := func(ps []Pick) (out []string) {
		for _, p := range ps {
			out = append(out, p.Release.Title)
		}
		return
	}
	limits := rel("1", "remux", "Remux-2160p", 2160, 60e9)
	limits.Rejections = []string{"Remux-2160p is not wanted in profile", "60 GB is larger than maximum allowed 20 GB"}
	wrong := rel("2", "blocked", "Remux-2160p", 2160, 70e9)
	wrong.Rejections = []string{"Release in blocklist"}
	usenet := rel("3", "usenet", "Remux-2160p", 2160, 90e9)
	usenet.Protocol = "usenet"
	another := rel("4", "another film", "Remux-2160p", 2160, 90e9)
	another.MappedMovieID = 8
	film := []Release{rel("5", "web", "WEBDL-2160p", 2160, 20e9), limits, wrong, usenet, another,
		rel("6", "film 3D", "Remux-1080p", 1080, 40e9), rel("9", "not ready", "Remux-2160p", 2160, 99e9)}
	if got := titles(Choose(film, ready, map[int]int{7: 0}, 2160)); !slices.Equal(got, []string{"remux"}) {
		t.Errorf("the film gets %v", got)
	}
	if got := titles(Choose([]Release{rel("1", "Film GERMAN", "Remux-2160p", 2160, 80e9), rel("2", "small", "Remux-2160p", 2160, 50e9), rel("3", "large", "Remux-2160p", 2160, 60e9)}, ready, map[int]int{7: 0}, 2160)); !slices.Equal(got, []string{"large"}) {
		t.Errorf("among equals: %v", got)
	}
	// A season: the best single episode, then the pack for the rest.
	season := []Release{rel("1", "pack", "WEBDL-1080p", 1080, 30e9, 1, 2, 3), rel("2", "one", "Bluray-1080p Remux", 1080, 9e9, 2), rel("3", "again", "WEBDL-1080p", 1080, 3e9, 1), rel("4", "had", "Remux-2160p", 2160, 9e9, 9)}
	got := Choose(season, ready, map[int]int{1: 0, 2: 0, 3: 0}, 2160)
	if !slices.Equal(titles(got), []string{"one", "pack"}) || !slices.Equal(got[1].Covers, []int{1, 3}) {
		t.Errorf("the season gets %+v", got)
	}
	// What's there already is only ever bettered.
	if got := Choose(season, ready, map[int]int{1: 42, 2: 42, 3: 42}, 2160); !slices.Equal(titles(got), []string{"one"}) {
		t.Errorf("a WEB season gets %v", titles(got))
	}
	if h := Hashes(append(film, film...)); len(h) != 6 {
		t.Errorf("asked about %d, want the 6 torrents once each", len(h))
	}
}
